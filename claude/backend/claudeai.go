package main

import (
	"bufio"
	"bytes"
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/textproto"
	"net/url"
	"strings"
	"sync"
	"time"
)

// claude.ai has no public API: these are the web app's own calls, as seen on
// 2026-11-08. Everything that knows their shape lives in this file.

const officialBase = "https://claude.ai"

var (
	errAuth    = errors.New("claude.ai: session key rejected")
	errBlocked = errors.New("claude.ai: blocked by Cloudflare")
	errFormat  = errors.New("claude.ai: unexpected response")
	errNotPDF  = errors.New("claude.ai: not a PDF")
)

// limitError is the account's usage limit, or with Rate a short "slow down"
// that passes in minutes. ResetsAt is zero when unknown.
type limitError struct {
	Rate     bool
	ResetsAt time.Time
}

func (e *limitError) Error() string { return "claude.ai: usage limit" }

// callError names the call that failed, never the key or the message text.
type callError struct {
	Call   string
	Status int
	Err    error
}

func (e *callError) Error() string {
	if e.Status != 0 {
		return fmt.Sprintf("%s: HTTP %d: %v", e.Call, e.Status, e.Err)
	}
	return fmt.Sprintf("%s: %v", e.Call, e.Err)
}
func (e *callError) Unwrap() error { return e.Err }

type claudeClient struct {
	base   string
	key    string
	device string // anthropic-device-id, steady per tablet like a browser's
	http   *http.Client

	orgMu sync.Mutex
	org   string
}

func newClaudeClient(base, key, device string) *claudeClient {
	if base == "" {
		base = officialBase
	}
	return &claudeClient{base: strings.TrimRight(base, "/"), key: key, device: device, http: &http.Client{Timeout: 10 * time.Minute}}
}

func (c *claudeClient) do(ctx context.Context, call, method, path string, body io.Reader, ctype string) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, method, c.base+path, body)
	if err != nil {
		return nil, &callError{Call: call, Err: err}
	}
	cookie := "sessionKey=" + c.key
	if c.device != "" {
		// claude.ai's rate limiter reads the device id from this cookie, as
		// the browser sends it; with only the header, sends got HTTP 429
		// "Rate limited" after one message, for minutes (2026-11-25).
		cookie += "; anthropic-device-id=" + c.device
	}
	req.Header.Set("Cookie", cookie)
	req.Header.Set("User-Agent", "Mozilla/5.0 (X11; Linux armv7l) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/130.0 Safari/537.36")
	if call == "download" {
		req.Header.Set("Accept", "*/*") // a file, as the browser asks for it
	} else {
		req.Header.Set("Accept", "application/json, text/event-stream")
	}
	req.Header.Set("anthropic-client-platform", "web_claude_ai")
	if strings.HasPrefix(path, "/v1/") {
		// The Claude Code sessions API: callers ran orgID first.
		c.orgMu.Lock()
		req.Header.Set("x-organization-uuid", c.org)
		c.orgMu.Unlock()
		req.Header.Set("anthropic-version", "2023-06-01")
		req.Header.Set("anthropic-beta", "ccr-byoc-2025-07-29")
	}
	if c.device != "" {
		req.Header.Set("anthropic-device-id", c.device)
	}
	if ctype != "" {
		req.Header.Set("Content-Type", ctype)
	}
	resp, err := c.http.Do(req)
	if err != nil {
		// The URL holds no secret, but keep errors short and uniform.
		var uerr *url.Error
		if errors.As(err, &uerr) {
			err = uerr.Err
		}
		return nil, &callError{Call: call, Err: err}
	}
	if resp.StatusCode/100 == 2 {
		return resp, nil
	}
	defer resp.Body.Close()
	data, _ := io.ReadAll(io.LimitReader(resp.Body, 64<<10))
	return nil, &callError{Call: call, Status: resp.StatusCode, Err: classify(resp, data)}
}

func classify(resp *http.Response, body []byte) error {
	if resp.Header.Get("cf-mitigated") != "" || bytes.Contains(body, []byte("challenge-platform")) {
		return errBlocked
	}
	if resp.StatusCode == http.StatusTooManyRequests || bytes.Contains(body, []byte("exceeded_limit")) {
		return parseLimit(body)
	}
	if resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden {
		return errAuth
	}
	return errFormat
}

// parseLimit reads {"error":{"message":"..."}}, where the message itself may
// be JSON with a resetsAt in Unix seconds.
func parseLimit(body []byte) error {
	var outer struct {
		Error struct {
			Type    string `json:"type"`
			Message string `json:"message"`
		} `json:"error"`
	}
	_ = json.Unmarshal(body, &outer)
	var inner struct {
		Type     string `json:"type"`
		ResetsAt int64  `json:"resetsAt"`
	}
	if json.Unmarshal([]byte(outer.Error.Message), &inner) != nil {
		// Plain text: "Rate limited. Please try again later."
		return &limitError{Rate: outer.Error.Type == "rate_limit_error"}
	}
	le := &limitError{}
	if inner.ResetsAt > 0 {
		le.ResetsAt = time.Unix(inner.ResetsAt, 0)
	}
	return le
}

func (c *claudeClient) getJSON(ctx context.Context, call, path string, out any) error {
	resp, err := c.do(ctx, call, http.MethodGet, path, nil, "")
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if err := json.NewDecoder(resp.Body).Decode(out); err != nil {
		return &callError{Call: call, Err: errFormat}
	}
	return nil
}

func (c *claudeClient) sendJSON(ctx context.Context, call, method, path string, in, out any) error {
	data, err := json.Marshal(in)
	if err != nil {
		return err
	}
	resp, err := c.do(ctx, call, method, path, bytes.NewReader(data), "application/json")
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if out == nil {
		return nil
	}
	if err := json.NewDecoder(resp.Body).Decode(out); err != nil {
		return &callError{Call: call, Err: errFormat}
	}
	return nil
}

// orgID is the organization that can chat; accounts often have two.
func (c *claudeClient) orgID(ctx context.Context) (string, error) {
	c.orgMu.Lock()
	defer c.orgMu.Unlock()
	if c.org != "" {
		return c.org, nil
	}
	var orgs []struct {
		UUID         string   `json:"uuid"`
		Capabilities []string `json:"capabilities"`
	}
	if err := c.getJSON(ctx, "organizations", "/api/organizations", &orgs); err != nil {
		return "", err
	}
	for _, o := range orgs {
		for _, cap := range o.Capabilities {
			if cap == "chat" {
				c.org = o.UUID
				return c.org, nil
			}
		}
	}
	if len(orgs) == 0 || orgs[0].UUID == "" {
		return "", &callError{Call: "organizations", Err: errFormat}
	}
	c.org = orgs[0].UUID
	return c.org, nil
}

type conversationSummary struct {
	UUID      string `json:"uuid"`
	Name      string `json:"name"`
	UpdatedAt string `json:"updated_at"`
}

func (c *claudeClient) listConversations(ctx context.Context, limit int) ([]conversationSummary, error) {
	org, err := c.orgID(ctx)
	if err != nil {
		return nil, err
	}
	var out []conversationSummary
	err = c.getJSON(ctx, "conversations", fmt.Sprintf("/api/organizations/%s/chat_conversations?limit=%d", org, limit), &out)
	return out, err
}

// rawConversation is the whole message tree, branches and all.
type rawConversation struct {
	UUID         string       `json:"uuid"`
	Name         string       `json:"name"`
	UpdatedAt    string       `json:"updated_at"`
	Model        string       `json:"model"`
	CurrentLeaf  string       `json:"current_leaf_message_uuid"`
	ChatMessages []rawMessage `json:"chat_messages"`
}

type rawMessage struct {
	UUID        string            `json:"uuid"`
	Parent      string            `json:"parent_message_uuid"`
	Sender      string            `json:"sender"`
	Index       int               `json:"index"`
	CreatedAt   string            `json:"created_at"`
	Text        string            `json:"text"`
	Content     []rawBlock        `json:"content"`
	Files       []rawFile         `json:"files_v2"`
	Attachments []json.RawMessage `json:"attachments"`
}

type rawBlock struct {
	Type           string          `json:"type"`
	Text           string          `json:"text"`
	Thinking       string          `json:"thinking"`
	Name           string          `json:"name"`
	Message        string          `json:"message"`
	FileDeliveries []rawDelivery   `json:"file_deliveries"`
	Input          json.RawMessage `json:"input"`
}

type rawDelivery struct {
	FileUUID string `json:"file_uuid"`
	Path     string `json:"path"`
}

type rawFile struct {
	FileName string `json:"file_name"`
	FileKind string `json:"file_kind"`
}

func (c *claudeClient) conversation(ctx context.Context, conv string) (*rawConversation, error) {
	org, err := c.orgID(ctx)
	if err != nil {
		return nil, err
	}
	out := &rawConversation{}
	err = c.getJSON(ctx, "conversation", "/api/organizations/"+org+"/chat_conversations/"+url.PathEscape(conv)+
		"?tree=True&rendering_mode=messages&render_all_tools=true", out)
	return out, err
}

// createConversation starts one. model and project may be "": claude.ai then
// uses its default model and no project. The model can't change later
// ("Cannot update model for existing conversation", 2026-11-25).
func (c *claudeClient) createConversation(ctx context.Context, name, model, project string) (string, error) {
	org, err := c.orgID(ctx)
	if err != nil {
		return "", err
	}
	id := newUUID()
	body := map[string]any{"uuid": id, "name": name}
	if model != "" {
		body["model"] = model
	}
	if project != "" {
		body["project_uuid"] = project
	}
	err = c.sendJSON(ctx, "new conversation", http.MethodPost, "/api/organizations/"+org+"/chat_conversations", body, nil)
	return id, err
}

type modelOption struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// models are the ones the web app's picker shows first: no retired ones and
// none from under "More models" (overflow).
func (c *claudeClient) models(ctx context.Context) ([]modelOption, error) {
	org, err := c.orgID(ctx)
	if err != nil {
		return nil, err
	}
	var boot struct {
		Account struct {
			Memberships []struct {
				Organization struct {
					UUID   string `json:"uuid"`
					Models []struct {
						Model    string `json:"model"`
						Name     string `json:"name"`
						Inactive bool   `json:"inactive"`
						Overflow bool   `json:"overflow"`
					} `json:"claude_ai_bootstrap_models_config"`
				} `json:"organization"`
			} `json:"memberships"`
		} `json:"account"`
	}
	if err := c.getJSON(ctx, "models", "/api/bootstrap", &boot); err != nil {
		return nil, err
	}
	out := []modelOption{}
	for _, m := range boot.Account.Memberships {
		if m.Organization.UUID != org {
			continue
		}
		for _, x := range m.Organization.Models {
			if !x.Inactive && !x.Overflow && x.Model != "" {
				out = append(out, modelOption{ID: x.Model, Name: x.Name})
			}
		}
	}
	return out, nil
}

type projectOption struct {
	UUID string `json:"uuid"`
	Name string `json:"name"`
}

func (c *claudeClient) projects(ctx context.Context) ([]projectOption, error) {
	org, err := c.orgID(ctx)
	if err != nil {
		return nil, err
	}
	var page struct {
		Data []projectOption `json:"data"`
	}
	err = c.getJSON(ctx, "projects", "/api/organizations/"+org+"/projects_v2?limit=50&offset=0&is_archived=false&order_by=latest_activity", &page)
	if page.Data == nil {
		page.Data = []projectOption{}
	}
	return page.Data, err
}

// usageWindow is one limit: Utilization in percent, ResetsAt RFC 3339.
type usageWindow struct {
	Utilization float64 `json:"utilization"`
	ResetsAt    string  `json:"resets_at"`
}

type rawUsage struct {
	FiveHour *usageWindow `json:"five_hour"`
	SevenDay *usageWindow `json:"seven_day"`
}

func (c *claudeClient) usage(ctx context.Context) (rawUsage, error) {
	var out rawUsage
	org, err := c.orgID(ctx)
	if err != nil {
		return out, err
	}
	err = c.getJSON(ctx, "usage", "/api/organizations/"+org+"/usage", &out)
	return out, err
}

func (c *claudeClient) deleteConversation(ctx context.Context, conv string) error {
	org, err := c.orgID(ctx)
	if err != nil {
		return err
	}
	resp, err := c.do(ctx, "delete conversation", http.MethodDelete, "/api/organizations/"+org+"/chat_conversations/"+url.PathEscape(conv), nil, "")
	if err != nil {
		return err
	}
	return resp.Body.Close()
}

func (c *claudeClient) upload(ctx context.Context, name, mime string, data []byte) (string, error) {
	org, err := c.orgID(ctx)
	if err != nil {
		return "", err
	}
	var buf bytes.Buffer
	w := multipart.NewWriter(&buf)
	h := textproto.MIMEHeader{}
	h.Set("Content-Disposition", fmt.Sprintf(`form-data; name="file"; filename=%q`, name))
	h.Set("Content-Type", mime)
	part, err := w.CreatePart(h)
	if err != nil {
		return "", err
	}
	part.Write(data)
	w.Close()
	resp, err := c.do(ctx, "upload", http.MethodPost, "/api/"+org+"/upload", &buf, w.FormDataContentType())
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	var out struct {
		FileUUID string `json:"file_uuid"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil || out.FileUUID == "" {
		return "", &callError{Call: "upload", Err: errFormat}
	}
	return out.FileUUID, nil
}

// complete sends one message and streams the reply's text to onText as it
// grows. parent is the message it answers; "" starts the conversation.
func (c *claudeClient) complete(ctx context.Context, conv, parent, prompt string, files []string, onText func(string)) error {
	org, err := c.orgID(ctx)
	if err != nil {
		return err
	}
	if parent == "" {
		parent = rootParent
	}
	if files == nil {
		files = []string{}
	}
	body, _ := json.Marshal(map[string]any{
		"prompt":              prompt,
		"parent_message_uuid": parent,
		"timezone":            "Europe/Budapest",
		"attachments":         []any{},
		"files":               files,
		"rendering_mode":      "messages",
	})
	resp, err := c.do(ctx, "send", http.MethodPost, "/api/organizations/"+org+"/chat_conversations/"+url.PathEscape(conv)+"/completion",
		bytes.NewReader(body), "application/json")
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	return readStream(resp.Body, onText)
}

// rootParent is what the web app answers when a conversation is empty.
const rootParent = "00000000-0000-4000-8000-000000000000"

func readStream(r io.Reader, onText func(string)) error {
	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 64<<10), 4<<20)
	var text strings.Builder
	stopped := false
	for sc.Scan() {
		line, ok := strings.CutPrefix(sc.Text(), "data: ")
		if !ok {
			continue
		}
		var ev struct {
			Type  string `json:"type"`
			Delta struct {
				Type string `json:"type"`
				Text string `json:"text"`
			} `json:"delta"`
			Error struct {
				Type    string `json:"type"`
				Message string `json:"message"`
			} `json:"error"`
		}
		if json.Unmarshal([]byte(line), &ev) != nil {
			continue
		}
		switch ev.Type {
		case "content_block_delta":
			if ev.Delta.Type == "" || ev.Delta.Type == "text_delta" {
				text.WriteString(ev.Delta.Text)
				if onText != nil {
					onText(text.String())
				}
			}
		case "message_stop":
			stopped = true
		case "error":
			if strings.Contains(ev.Error.Type, "rate_limit") || strings.Contains(ev.Error.Message, "exceeded_limit") {
				b, _ := json.Marshal(map[string]any{"error": ev.Error})
				return &callError{Call: "send", Err: parseLimit(b)}
			}
			return &callError{Call: "send", Err: errFormat}
		}
	}
	if err := sc.Err(); err != nil {
		return &callError{Call: "send", Err: err}
	}
	if !stopped {
		return &callError{Call: "send", Err: io.ErrUnexpectedEOF}
	}
	return nil
}

// downloadPDF fetches a PDF Claude handed over: by its file id, which works
// after the sandbox is gone, else by its path in the sandbox. A source that
// fails or answers with something else than a PDF gives way to the next one.
func (c *claudeClient) downloadPDF(ctx context.Context, conv, fileID, path string) ([]byte, error) {
	org, err := c.orgID(ctx)
	if err != nil {
		return nil, err
	}
	var sources []string
	if fileID != "" {
		sources = append(sources, "/api/organizations/"+org+"/files/"+url.PathEscape(fileID)+"/contents")
	}
	if path != "" {
		sources = append(sources, "/api/organizations/"+org+"/conversations/"+url.PathEscape(conv)+
			"/wiggle/download-file?path="+url.QueryEscape(path))
	}
	err = &callError{Call: "download", Err: errNotPDF}
	for _, source := range sources {
		var data []byte
		if data, err = c.fetchPDF(ctx, source); err == nil {
			return data, nil
		}
		var ce *callError
		var le *limitError
		answered := errors.As(err, &ce) && (ce.Status != 0 || errors.Is(err, errNotPDF))
		if !answered || errors.Is(err, errBlocked) || errors.As(err, &le) {
			return nil, err // no use asking again
		}
	}
	return nil, err
}

func (c *claudeClient) fetchPDF(ctx context.Context, path string) ([]byte, error) {
	resp, err := c.do(ctx, "download", http.MethodGet, path, nil, "")
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(io.LimitReader(resp.Body, 200<<20))
	if err != nil {
		return nil, &callError{Call: "download", Err: err}
	}
	if !isPDF(data) {
		return nil, &callError{Call: "download", Err: errNotPDF}
	}
	return data, nil
}

func isPDF(data []byte) bool { return bytes.HasPrefix(data, []byte("%PDF-")) }

func newUUID() string {
	b := make([]byte, 16)
	rand.Read(b)
	b[6] = b[6]&0x0f | 0x40
	b[8] = b[8]&0x3f | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:])
}
