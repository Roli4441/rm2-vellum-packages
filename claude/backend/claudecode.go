package main

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/url"
	"strings"
)

// Claude Code sessions (claude.ai/code): the web app's /v1/code calls, as seen
// on 2026-11-25 and described by github.com/ThatCrispyToast/claude-rc-api.
// The sessionKey cookie is enough for them. Everything that knows their
// shape lives in this file.

type rawCodeSession struct {
	ID               string `json:"id"` // cse_…
	Title            string `json:"title"`
	Status           string `json:"status"`            // active, archived
	WorkerStatus     string `json:"worker_status"`     // idle, running, requires_action
	ConnectionStatus string `json:"connection_status"` // connected, connecting, disconnected
	EnvironmentKind  string `json:"environment_kind"`  // anthropic_cloud, bridge
	UpdatedAt        string `json:"updated_at"`
	Config           struct {
		Model   string `json:"model"`
		Sources []struct {
			Type string `json:"type"`
			URL  string `json:"url"`
		} `json:"sources"`
	} `json:"config"`
}

// codeEvent is one stored event; Payload is a Claude Code stream-json message.
type codeEvent struct {
	Source  string `json:"source"` // client (a person) or worker (Claude Code)
	Payload struct {
		Type    string          `json:"type"` // user, assistant, result, system, …
		UUID    string          `json:"uuid"`
		Message json.RawMessage `json:"message"`
	} `json:"payload"`
}

// validCodeID is "cse_" and the id's letters: it goes in URLs and file names.
func validCodeID(id string) bool {
	rest, ok := strings.CutPrefix(id, "cse_")
	if !ok || rest == "" || len(rest) > 64 {
		return false
	}
	for _, r := range rest {
		if !(r >= '0' && r <= '9' || r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z') {
			return false
		}
	}
	return true
}

func (c *claudeClient) codeSessions(ctx context.Context) ([]rawCodeSession, error) {
	if _, err := c.orgID(ctx); err != nil {
		return nil, err
	}
	var page struct {
		Data []rawCodeSession `json:"data"`
	}
	err := c.getJSON(ctx, "code sessions", "/v1/code/sessions?limit=40", &page)
	return page.Data, err
}

func (c *claudeClient) codeSession(ctx context.Context, id string) (rawCodeSession, error) {
	var out struct {
		Shape *rawCodeSession `json:"response_shape"`
		rawCodeSession
	}
	if _, err := c.orgID(ctx); err != nil {
		return out.rawCodeSession, err
	}
	err := c.getJSON(ctx, "code session", "/v1/code/sessions/"+url.PathEscape(id), &out)
	if out.Shape != nil { // wrapped since 2026-10 (claude-rc-api issue #3)
		return *out.Shape, err
	}
	return out.rawCodeSession, err
}

// codeEvents is the newest part of the session, oldest first.
func (c *claudeClient) codeEvents(ctx context.Context, id string) ([]codeEvent, error) {
	if _, err := c.orgID(ctx); err != nil {
		return nil, err
	}
	var page struct {
		Data []codeEvent `json:"data"`
	}
	err := c.getJSON(ctx, "code events", "/v1/code/sessions/"+url.PathEscape(id)+"/events?limit=200&sort_order=desc", &page)
	ev := page.Data
	for i, j := 0, len(ev)-1; i < j; i, j = i+1, j-1 {
		ev[i], ev[j] = ev[j], ev[i]
	}
	return ev, err
}

// userEvent is the owner's message as the web app posts it (2026-11-25):
// a bare payload, the text as a plain string unless there is a picture.
func userEvent(id, text string, image []byte) map[string]any {
	var content any = text
	if image != nil {
		blocks := []any{map[string]any{"type": "image", "source": map[string]any{
			"type": "base64", "media_type": "image/png", "data": base64.StdEncoding.EncodeToString(image)}}}
		if text != "" {
			blocks = append(blocks, map[string]any{"type": "text", "text": text})
		}
		content = blocks
	}
	return map[string]any{"payload": map[string]any{
		"type":               "user",
		"uuid":               newUUID(),
		"session_id":         "session_" + strings.TrimPrefix(id, "cse_"),
		"parent_tool_use_id": nil,
		"message":            map[string]any{"role": "user", "content": content},
	}}
}

func (c *claudeClient) postCodeEvents(ctx context.Context, id string, events ...any) error {
	if _, err := c.orgID(ctx); err != nil {
		return err
	}
	return c.sendJSON(ctx, "code send", http.MethodPost, "/v1/code/sessions/"+url.PathEscape(id)+"/events",
		map[string]any{"events": events}, nil)
}

// codeSend posts one message from the owner. image is a PNG, or nil.
func (c *claudeClient) codeSend(ctx context.Context, id, text string, image []byte) error {
	return c.postCodeEvents(ctx, id, userEvent(id, text, image))
}

type codeEnvironment struct {
	ID    string `json:"environment_id"`
	Name  string `json:"name"`
	Kind  string `json:"kind"`  // anthropic_cloud, bridge
	State string `json:"state"` // active, …
}

func (c *claudeClient) codeEnvironments(ctx context.Context) ([]codeEnvironment, error) {
	org, err := c.orgID(ctx)
	if err != nil {
		return nil, err
	}
	var page struct {
		Environments []codeEnvironment `json:"environments"`
	}
	err = c.getJSON(ctx, "code environments", "/v1/environment_providers/private/organizations/"+org+"/environments", &page)
	return page.Environments, err
}

// newCode is what a new session starts with. Repo is a GitHub URL or "".
type newCode struct {
	Environment, Repo, Model, Title, Text string
	Image                                 []byte
}

// codeCreate starts a session the way the web app does: create it, set the
// permission mode it uses (auto), send the first message, then name it.
// The work goes to a new claude/ branch, as on the web.
func (c *claudeClient) codeCreate(ctx context.Context, n newCode) (string, error) {
	if _, err := c.orgID(ctx); err != nil {
		return "", err
	}
	config := map[string]any{"sources": []any{}, "outcomes": []any{}}
	if n.Model != "" {
		config["model"] = n.Model
	}
	if repo, ok := strings.CutPrefix(n.Repo, "https://github.com/"); ok && repo != "" {
		config["sources"] = []any{map[string]any{"type": "git_repository", "url": n.Repo}}
		config["outcomes"] = []any{map[string]any{"type": "git_repository", "git_info": map[string]any{
			"type": "github", "repo": repo, "branches": []string{"claude/rm2-" + newUUID()[:6]}}}}
	}
	var out struct {
		Session *rawCodeSession `json:"session"`
		Shape   *rawCodeSession `json:"response_shape"`
		rawCodeSession
	}
	err := c.sendJSON(ctx, "code create", http.MethodPost, "/v1/code/sessions", map[string]any{
		"title": n.Title, "environment_id": n.Environment, "config": config, "events": []any{}}, &out)
	if err != nil {
		return "", err
	}
	id := out.ID
	for _, s := range []*rawCodeSession{out.Session, out.Shape} {
		if s != nil && s.ID != "" {
			id = s.ID
		}
	}
	if !validCodeID(id) {
		return "", &callError{Call: "code create", Err: errFormat}
	}
	mode := map[string]any{"payload": map[string]any{"type": "control_request", "uuid": newUUID(),
		"request_id": "set-perm-mode-" + newUUID()[:8],
		"request":    map[string]any{"subtype": "set_permission_mode", "mode": "auto"}}}
	if err := c.postCodeEvents(ctx, id, mode, userEvent(id, n.Text, n.Image)); err != nil {
		return id, err
	}
	_ = c.sendJSON(ctx, "code title", http.MethodPut, "/v1/code/sessions/"+url.PathEscape(id), map[string]any{"title": n.Title}, nil)
	return id, nil
}

// codeRepos are the GitHub repos the recent sessions worked in, newest first.
func codeRepos(sessions []rawCodeSession) []string {
	seen := map[string]bool{}
	out := []string{}
	for _, s := range sessions {
		for _, src := range s.Config.Sources {
			if src.Type == "git_repository" && strings.HasPrefix(src.URL, "https://github.com/") && !seen[src.URL] {
				seen[src.URL] = true
				out = append(out, src.URL)
			}
		}
	}
	return out
}
