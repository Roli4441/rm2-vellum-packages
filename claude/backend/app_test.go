package main

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"
	"unicode/utf8"
)

const testKey = "sk-ant-sid01-TESTKEY-must-never-leak"

// fakeClaude answers like claude.ai did on 2026-11-08, for one account.
type fakeClaude struct {
	mu          sync.Mutex
	convs       map[string]*rawConversation
	uploads     []string
	prompts     []string
	parents     []string
	failSend    int // HTTP status for completion, 0 = ok
	cutStream   bool
	projectOf   map[string]string // conversation -> project_uuid it was made in
	codeSent    []string          // bodies posted to a Claude Code session
	codeHdr     http.Header       // headers of the last /v1/code call
	codeCreated []string          // what starting a session posted, in order
}

func newFake() *fakeClaude {
	return &fakeClaude{convs: map[string]*rawConversation{}, projectOf: map[string]string{}}
}

func (f *fakeClaude) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if c, err := r.Cookie("sessionKey"); err != nil || c.Value != testKey {
		w.WriteHeader(http.StatusUnauthorized)
		fmt.Fprint(w, `{"type":"error","error":{"type":"permission_error","message":"Invalid authorization"}}`)
		return
	}
	p := r.URL.Path
	switch {
	case p == "/api/organizations":
		fmt.Fprint(w, `[{"uuid":"org-api","capabilities":["api"]},{"uuid":"org-chat","capabilities":["chat","claude_pro"]}]`)
	case p == "/api/organizations/org-chat/chat_conversations" && r.Method == http.MethodGet:
		out := []conversationSummary{}
		for _, c := range f.convs {
			out = append(out, conversationSummary{UUID: c.UUID, Name: c.Name, UpdatedAt: "2026-11-08T10:00:00.000000Z"})
		}
		json.NewEncoder(w).Encode(out)
	case p == "/api/organizations/org-chat/chat_conversations" && r.Method == http.MethodPost:
		var in struct {
			UUID, Name, Model string
			Project           string `json:"project_uuid"`
		}
		json.NewDecoder(r.Body).Decode(&in)
		if in.Model == "" {
			in.Model = "claude-opus-5-5" // the account's default
		}
		f.convs[in.UUID] = &rawConversation{UUID: in.UUID, Name: in.Name, Model: in.Model, UpdatedAt: "2026-11-08T10:00:00Z"}
		f.projectOf[in.UUID] = in.Project
		fmt.Fprintf(w, `{"uuid":%q}`, in.UUID)
	case p == "/v1/code/sessions" && r.Method == http.MethodPost:
		body, _ := io.ReadAll(r.Body)
		f.codeCreated = append(f.codeCreated, string(body))
		fmt.Fprint(w, `{"deduplicated":false,"session":{"id":"cse_01New","title":"x","status":"active","worker_status":"idle","environment_kind":"anthropic_cloud"}}`)
	case p == "/v1/code/sessions/cse_01New" && r.Method == http.MethodPut:
		body, _ := io.ReadAll(r.Body)
		f.codeCreated = append(f.codeCreated, "PUT "+string(body))
		fmt.Fprint(w, `{}`)
	case p == "/v1/code/sessions/cse_01New":
		fmt.Fprint(w, `{"response_shape":{"id":"cse_01New","title":"Új","status":"active","worker_status":"running","environment_kind":"anthropic_cloud"}}`)
	case p == "/v1/code/sessions/cse_01New/events" && r.Method == http.MethodPost:
		body, _ := io.ReadAll(r.Body)
		f.codeCreated = append(f.codeCreated, "EVENTS "+string(body))
		fmt.Fprint(w, `{"results":[]}`)
	case p == "/v1/code/sessions/cse_01New/events":
		fmt.Fprint(w, `{"data":[]}`)
	case p == "/v1/environment_providers/private/organizations/org-chat/environments":
		fmt.Fprint(w, `{"environments":[
			{"environment_id":"env_full","name":"Full Network","kind":"anthropic_cloud","state":"active"},
			{"environment_id":"env_old","name":"Régi","kind":"anthropic_cloud","state":"archived"},
			{"environment_id":"env_pc","name":"laptop","kind":"bridge","state":"active"}],"has_more":false}`)
	case p == "/v1/code/sessions":
		f.codeHdr = r.Header.Clone()
		fmt.Fprint(w, `{"data":[
			{"id":"cse_01Run","title":"Hibajavítás","status":"active","worker_status":"running","environment_kind":"anthropic_cloud","updated_at":"2026-11-25T18:00:00Z",
				"config":{"sources":[{"type":"git_repository","url":"https://github.com/Roli4441/szbi-installer"}]}},
			{"id":"cse_01Old","title":"Régi","status":"archived","worker_status":"idle","environment_kind":"bridge","updated_at":"2026-11-20T18:00:00Z"},
			{"id":"cse_01Pc","title":"","status":"active","worker_status":"requires_action","environment_kind":"bridge","connection_status":"connected","updated_at":"2026-11-25T17:00:00Z"}],
			"next_cursor":"x"}`)
	case p == "/v1/code/sessions/cse_01Done":
		f.codeHdr = r.Header.Clone()
		fmt.Fprint(w, `{"response_shape":{"id":"cse_01Done","title":"Kész munka","status":"active","worker_status":"idle",
			"environment_kind":"anthropic_cloud","updated_at":"2026-11-25T18:00:00Z","config":{"model":"claude-opus-5-5"}}}`)
	case p == "/v1/code/sessions/cse_01Done/events" && r.Method == http.MethodGet:
		// Newest first, as asked with sort_order=desc.
		fmt.Fprint(w, `{"data":[
			{"source":"worker","payload":{"type":"result","uuid":"r1"}},
			{"source":"worker","payload":{"type":"assistant","uuid":"a3","message":{"role":"assistant","content":[{"type":"text","text":"Kész, átírtam."}]}}},
			{"source":"worker","payload":{"type":"user","uuid":"t2","message":{"role":"user","content":[{"type":"tool_result","content":"ok"}]}}},
			{"source":"worker","payload":{"type":"assistant","uuid":"a2","message":{"role":"assistant","content":[{"type":"tool_use","name":"Edit"}]}}},
			{"source":"worker","payload":{"type":"assistant","uuid":"a1","message":{"role":"assistant","content":[{"type":"thinking","thinking":"..."},{"type":"text","text":"Megnézem."},{"type":"tool_use","name":"Read"},{"type":"tool_use","name":"Read"}]}}},
			{"source":"worker","payload":{"type":"system","uuid":"s1"}},
			{"source":"client","payload":{"type":"user","uuid":"u1","message":{"role":"user","content":"Javítsd ki a hibát"}}}],
			"next_cursor":null}`)
	case p == "/v1/code/sessions/cse_01Done/events" && r.Method == http.MethodPost:
		body, _ := io.ReadAll(r.Body)
		f.codeSent = append(f.codeSent, string(body))
		fmt.Fprint(w, `{"results":[{"event_id":"e","sequence_num":"9","duplicate":false}]}`)
	case p == "/api/bootstrap":
		fmt.Fprint(w, `{"account":{"memberships":[
			{"organization":{"uuid":"org-api","claude_ai_bootstrap_models_config":[{"model":"wrong-org","name":"Rossz"}]}},
			{"organization":{"uuid":"org-chat","claude_ai_bootstrap_models_config":[
				{"model":"claude-fable-5-2","name":"Claude Fable 5.2"},
				{"model":"claude-opus-5-5","name":"Claude Opus 5.5"},
				{"model":"claude-opus-4-5-20251101","name":"Claude Opus 4.5","inactive":true},
				{"model":"claude-opus-4-8","name":"Claude Opus 4.8","overflow":true}]}}]}}`)
	case p == "/api/organizations/org-chat/projects_v2":
		fmt.Fprint(w, `{"data":[{"uuid":"019ff038-a006-764c-8f17-aa75a048de59","name":"Homelab"}],"pagination":{"total":1}}`)
	case p == "/api/organizations/org-chat/usage":
		fmt.Fprint(w, `{"five_hour":{"utilization":3.6,"resets_at":"2026-11-25T23:49:59.911470+00:00"},
			"seven_day":{"utilization":25,"resets_at":"2026-11-28T03:59:59.911493+00:00"},"seven_day_opus":null}`)
	case p == "/api/org-chat/upload":
		file, hdr, err := r.FormFile("file")
		if err != nil {
			w.WriteHeader(400)
			return
		}
		io.Copy(io.Discard, file)
		f.uploads = append(f.uploads, hdr.Filename+" "+hdr.Header.Get("Content-Type"))
		fmt.Fprintf(w, `{"file_uuid":"file-%d","file_name":%q}`, len(f.uploads), hdr.Filename)
	case strings.HasSuffix(p, "/completion"):
		// Like claude.ai: without the device cookie, a send is rate limited.
		if c, err := r.Cookie("anthropic-device-id"); err != nil || c.Value == "" {
			w.WriteHeader(http.StatusTooManyRequests)
			fmt.Fprint(w, ` {"error":{"message":"Rate limited. Please try again later.","type":"rate_limit_error"}}`)
			return
		}
		f.completion(w, r)
	case p == "/api/organizations/org-chat/files/f2/contents":
		fmt.Fprint(w, "%PDF-1.4 by id")
	case p == "/api/organizations/org-chat/files/f3/contents": // answers, but not with the file
		fmt.Fprint(w, `{"url":"https://example.invalid/terv.pdf"}`)
	case p == "/api/organizations/org-chat/files/f4/contents":
		w.WriteHeader(500)
	case strings.Contains(p, "/files/"):
		w.WriteHeader(404)
		fmt.Fprint(w, `{"type":"error","error":{"type":"not_found_error","message":"Not found"}}`)
	case strings.Contains(p, "/wiggle/download-file"):
		if q := r.URL.Query().Get("path"); q == "/mnt/user-data/outputs/lap.pdf" {
			fmt.Fprint(w, "<html>gone</html>")
			return
		} else if !strings.HasPrefix(q, "/mnt/user-data/outputs/jegyzet") {
			w.WriteHeader(404)
			fmt.Fprint(w, `{"type":"error","error":{"type":"not_found_error","message":"File not found"}}`)
			return
		}
		fmt.Fprint(w, "%PDF-1.4 fake")
	case strings.HasPrefix(p, "/api/organizations/org-chat/chat_conversations/"):
		id := strings.TrimPrefix(p, "/api/organizations/org-chat/chat_conversations/")
		if r.Method == http.MethodDelete {
			delete(f.convs, id)
			w.WriteHeader(http.StatusNoContent)
			return
		}
		c, ok := f.convs[id]
		if !ok {
			w.WriteHeader(404)
			return
		}
		json.NewEncoder(w).Encode(c)
	default:
		w.WriteHeader(404)
	}
}

func (f *fakeClaude) completion(w http.ResponseWriter, r *http.Request) {
	id := strings.TrimSuffix(strings.TrimPrefix(r.URL.Path, "/api/organizations/org-chat/chat_conversations/"), "/completion")
	c := f.convs[id]
	var in struct {
		Prompt string   `json:"prompt"`
		Parent string   `json:"parent_message_uuid"`
		Files  []string `json:"files"`
	}
	json.NewDecoder(r.Body).Decode(&in)
	f.prompts = append(f.prompts, in.Prompt)
	f.parents = append(f.parents, in.Parent)
	if f.failSend != 0 {
		w.WriteHeader(f.failSend)
		fmt.Fprint(w, `{"error":{"message":"Rate limited. Please try again later.","type":"rate_limit_error"}}`)
		return
	}
	n := len(c.ChatMessages)
	human := rawMessage{UUID: fmt.Sprintf("%s-m%d", id, n), Parent: in.Parent, Sender: "human", Index: n,
		Content: []rawBlock{{Type: "text", Text: in.Prompt}}}
	reply := rawMessage{UUID: fmt.Sprintf("%s-m%d", id, n+1), Parent: human.UUID, Sender: "assistant", Index: n + 1,
		Content: []rawBlock{{Type: "text", Text: "Szia, ez a válasz."}}}
	w.Header().Set("Content-Type", "text/event-stream")
	fmt.Fprint(w, "event: message_start\ndata: {\"type\":\"message_start\"}\n\n")
	fmt.Fprint(w, "data: {\"type\":\"content_block_delta\",\"delta\":{\"type\":\"text_delta\",\"text\":\"Szia, \"}}\n\n")
	if f.cutStream {
		// The server has the question, the answer is lost on the way.
		c.ChatMessages = append(c.ChatMessages, human)
		c.CurrentLeaf = human.UUID
		return
	}
	fmt.Fprint(w, "data: {\"type\":\"content_block_delta\",\"delta\":{\"type\":\"text_delta\",\"text\":\"ez a válasz.\"}}\n\n")
	fmt.Fprint(w, "data: {\"type\":\"message_stop\"}\n\n")
	c.ChatMessages = append(c.ChatMessages, human, reply)
	c.CurrentLeaf = reply.UUID
}

type recorder struct {
	mu   sync.Mutex
	msgs []message
}

func (r *recorder) sink(t uint32, contents string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.msgs = append(r.msgs, message{Type: t, Contents: contents})
	return nil
}

func (r *recorder) of(t uint32) []string {
	r.mu.Lock()
	defer r.mu.Unlock()
	var out []string
	for _, m := range r.msgs {
		if m.Type == t {
			out = append(out, m.Contents)
		}
	}
	return out
}

func (r *recorder) all() string {
	r.mu.Lock()
	defer r.mu.Unlock()
	var b strings.Builder
	for _, m := range r.msgs {
		b.WriteString(m.Contents)
	}
	return b.String()
}

func testApp(t *testing.T, fake http.Handler) (*app, *recorder) {
	t.Helper()
	srv := httptest.NewServer(fake)
	t.Cleanup(srv.Close)
	st := store{dir: t.TempDir()}
	if err := st.setSessionKey(testKey); err != nil {
		t.Fatal(err)
	}
	if err := st.setBaseURL(srv.URL); err != nil {
		t.Fatal(err)
	}
	rec := &recorder{}
	now := func() time.Time { return time.Date(2026, 11, 8, 12, 0, 0, 0, time.UTC) }
	return &app{store: st, library: library{dir: t.TempDir()}, sink: rec.sink, now: now}, rec
}

var tinyPNGURL = "data:image/png;base64," + base64.StdEncoding.EncodeToString([]byte("\x89PNG\r\n\x1a\nrest"))

func TestSendNewConversation(t *testing.T) {
	fake := newFake()
	a, rec := testApp(t, fake)
	a.saveDraft(`{"text":"Mi a fotoszintézis?"}`)
	a.send(context.Background(), `{"text":"Mi a fotoszintézis?\nRöviden.","image":"`+tinyPNGURL+`"}`)

	if len(fake.uploads) != 1 || fake.uploads[0] != "kezIras.png image/png" {
		t.Fatalf("uploads = %v", fake.uploads)
	}
	if fake.parents[0] != rootParent {
		t.Errorf("first message parent = %q", fake.parents[0])
	}
	convs := rec.of(msgConversation)
	if len(convs) < 2 {
		t.Fatalf("conversation messages = %d", len(convs))
	}
	var first, last conversationView
	json.Unmarshal([]byte(convs[0]), &first)
	json.Unmarshal([]byte(convs[len(convs)-1]), &last)
	if !first.Streaming || first.Name != "Mi a fotoszintézis?" {
		t.Errorf("first view = %+v", first)
	}
	if last.Streaming || len(last.Messages) != 2 || last.Messages[1].Text != "Szia, ez a válasz." {
		t.Errorf("last view = %+v", last)
	}
	if _, err := os.Stat(filepath.Join(a.store.dir, "draft.json")); !os.IsNotExist(err) {
		t.Error("draft kept after the message reached claude.ai")
	}
}

func TestSendContinuesCurrentBranch(t *testing.T) {
	fake := newFake()
	a, _ := testApp(t, fake)
	a.send(context.Background(), `{"text":"egy"}`)
	var id string
	for k := range fake.convs {
		id = k
	}
	a.send(context.Background(), `{"conversation":"`+id+`","text":"kettő"}`)
	if len(fake.parents) != 2 || fake.parents[1] != fake.convs[id].ChatMessages[1].UUID {
		t.Fatalf("parents = %v", fake.parents)
	}
	v, _ := a.cachedConversation(id)
	if len(v.Messages) != 4 {
		t.Errorf("cached branch has %d messages", len(v.Messages))
	}
}

func TestSendAddsHiddenRM2Header(t *testing.T) {
	fake := newFake()
	a, rec := testApp(t, fake)
	a.send(context.Background(), `{"text":"kérdés"}`)
	if len(fake.prompts) != 1 || fake.prompts[0] != rm2Header+"kérdés" {
		t.Fatalf("prompts = %q", fake.prompts)
	}
	convs := rec.of(msgConversation)
	var last conversationView
	json.Unmarshal([]byte(convs[len(convs)-1]), &last)
	if len(last.Messages) == 0 || last.Messages[0].Text != "kérdés" {
		t.Errorf("tablet shows %+v", last.Messages)
	}
}

func TestRefreshSendsOptions(t *testing.T) {
	a, rec := testApp(t, newFake())
	a.refresh(context.Background())
	all := rec.of(msgOptions)
	if len(all) == 0 {
		t.Fatal("no options")
	}
	var o optionsView
	json.Unmarshal([]byte(all[len(all)-1]), &o)
	if len(o.Models) != 2 || o.Models[0].ID != "claude-fable-5-2" || o.Models[1].Name != "Claude Opus 5.5" {
		t.Errorf("models = %+v", o.Models)
	}
	if len(o.Projects) != 1 || o.Projects[0].Name != "Homelab" {
		t.Errorf("projects = %+v", o.Projects)
	}
	if o.Usage != "5 óra: 4% (00:49-ig) · Hét: 25% (11-28 04:59-ig)" {
		t.Errorf("usage = %q", o.Usage)
	}
}

func TestNewConversationWithModelAndProject(t *testing.T) {
	fake := newFake()
	a, rec := testApp(t, fake)
	a.refresh(context.Background())
	proj := "019ff038-a006-764c-8f17-aa75a048de59"
	a.send(context.Background(), `{"text":"kérdés","model":"claude-fable-5-2","project":"`+proj+`"}`)
	var id string
	for k := range fake.convs {
		id = k
	}
	if fake.convs[id].Model != "claude-fable-5-2" || fake.projectOf[id] != proj {
		t.Errorf("made with model %q, project %q", fake.convs[id].Model, fake.projectOf[id])
	}
	convs := rec.of(msgConversation)
	var last conversationView
	json.Unmarshal([]byte(convs[len(convs)-1]), &last)
	if last.Model != "Claude Fable 5.2" {
		t.Errorf("screen shows model %q", last.Model)
	}
	if o := a.cachedOptions(); o.Model != "claude-fable-5-2" || o.Project != proj {
		t.Errorf("choice not kept: %+v", o)
	}
}

func TestNewConversationIgnoresUnknownChoice(t *testing.T) {
	fake := newFake()
	a, _ := testApp(t, fake)
	a.refresh(context.Background())
	a.send(context.Background(), `{"text":"kérdés","model":"claude-opus-4-5-20251101","project":"abc"}`)
	for id, c := range fake.convs {
		if c.Model != "claude-opus-5-5" || fake.projectOf[id] != "" {
			t.Errorf("made with model %q, project %q", c.Model, fake.projectOf[id])
		}
	}
}

func TestSendKeepsDraftWhenRejected(t *testing.T) {
	fake := newFake()
	fake.failSend = http.StatusTooManyRequests
	a, rec := testApp(t, fake)
	a.saveDraft(`{"text":"fontos"}`)
	a.send(context.Background(), `{"text":"fontos"}`)
	if _, err := os.Stat(filepath.Join(a.store.dir, "draft.json")); err != nil {
		t.Error("draft lost although nothing was sent")
	}
	if len(fake.convs) != 0 {
		t.Error("the empty new conversation stayed on claude.ai")
	}
	notices := rec.of(msgNotice)
	if len(notices) == 0 || !strings.Contains(notices[len(notices)-1], "lassításra") {
		t.Errorf("notices = %v", notices)
	}
}

func TestCutStreamShowsServerState(t *testing.T) {
	fake := newFake()
	fake.cutStream = true
	a, rec := testApp(t, fake)
	a.send(context.Background(), `{"text":"kérdés"}`)
	convs := rec.of(msgConversation)
	var last conversationView
	json.Unmarshal([]byte(convs[len(convs)-1]), &last)
	if last.Streaming || len(last.Messages) != 1 || last.Messages[0].Sender != "human" {
		t.Errorf("after a cut stream = %+v", last)
	}
	if n := rec.of(msgNotice); len(n) == 0 {
		t.Error("no notice about the lost answer")
	}
}

func TestBadKeyAsksForNewOne(t *testing.T) {
	a, rec := testApp(t, newFake())
	a.store.setSessionKey("sk-ant-sid01-wrong")
	a.refresh(context.Background())
	states := rec.of(msgState)
	var st listState
	json.Unmarshal([]byte(states[len(states)-1]), &st)
	if st.Status != "auth" {
		t.Errorf("status = %q", st.Status)
	}
}

func TestNoKey(t *testing.T) {
	a, rec := testApp(t, newFake())
	a.store.remove("session")
	a.refresh(context.Background())
	var st listState
	json.Unmarshal([]byte(rec.of(msgState)[0]), &st)
	if st.Status != "no_key" {
		t.Errorf("status = %q", st.Status)
	}
}

func TestOfflineKeepsCachedList(t *testing.T) {
	fake := newFake()
	a, rec := testApp(t, fake)
	a.send(context.Background(), `{"text":"egy"}`)
	a.refresh(context.Background())
	a.store.setBaseURL("http://127.0.0.1:1") // nothing listens there
	a.client = nil
	a.refresh(context.Background())
	states := rec.of(msgState)
	var st listState
	json.Unmarshal([]byte(states[len(states)-1]), &st)
	if st.Status != "error" || len(st.Conversations) != 1 || !strings.Contains(st.Error, "Wi-Fi") {
		t.Errorf("offline state = %+v", st)
	}
}

func TestKeyNeverReachesFrontend(t *testing.T) {
	fake := newFake()
	fake.failSend = http.StatusInternalServerError
	a, rec := testApp(t, fake)
	a.refresh(context.Background())
	a.send(context.Background(), `{"text":"x"}`)
	a.store.setSessionKey("sk-ant-sid01-other-secret")
	a.refresh(context.Background())
	all := rec.all()
	if strings.Contains(all, "TESTKEY") || strings.Contains(all, "other-secret") || strings.Contains(all, "sk-ant") {
		t.Fatal("a session key reached the frontend")
	}
}

func TestErrorsNeverCarryKey(t *testing.T) {
	c := newClaudeClient("http://127.0.0.1:1", testKey, "")
	_, err := c.listConversations(context.Background(), 1)
	if err == nil || strings.Contains(err.Error(), "TESTKEY") {
		t.Fatalf("err = %v", err)
	}
}

func TestSaveClaudeFileToLibrary(t *testing.T) {
	fake := newFake()
	a, rec := testApp(t, fake)
	a.send(context.Background(), `{"text":"Készíts PDF-et"}`)
	var id string
	for k := range fake.convs {
		id = k
	}
	// Claude handed over a file, as SendUserFile does.
	fake.mu.Lock()
	reply := &fake.convs[id].ChatMessages[1]
	// f1 is only in the sandbox any more, f2 only by its id.
	reply.Content = append(reply.Content, rawBlock{Type: "tool_result", Name: "SendUserFile",
		FileDeliveries: []rawDelivery{{FileUUID: "f1", Path: "/mnt/user-data/outputs/jegyzet.pdf"},
			{FileUUID: "f2", Path: "/home/claude/work/terv.pdf"}}})
	fake.mu.Unlock()
	a.open(context.Background(), `{"uuid":"`+id+`"}`)

	a.saveFile(context.Background(), `{"conversation":"`+id+`","path":"/etc/passwd"}`)
	a.saveFile(context.Background(), `{"conversation":"`+id+`","path":"/mnt/user-data/outputs/jegyzet.pdf"}`)
	a.saveFile(context.Background(), `{"conversation":"`+id+`","path":"/home/claude/work/terv.pdf"}`)
	docs, err := a.library.pdfs()
	if err != nil || len(docs) != 2 {
		t.Fatalf("library = %+v, %v", docs, err)
	}
	notices := rec.of(msgNotice)
	if !strings.Contains(notices[len(notices)-1], "Elmentve") {
		t.Errorf("notices = %v", notices)
	}
}

// The file id may answer with an error or with something that is no PDF;
// the sandbox path is still worth a try, and junk never reaches the library.
func TestSaveFileFallsBackAndRejectsJunk(t *testing.T) {
	fake := newFake()
	a, rec := testApp(t, fake)
	a.send(context.Background(), `{"text":"Készíts PDF-et"}`)
	var id string
	for k := range fake.convs {
		id = k
	}
	fake.mu.Lock()
	reply := &fake.convs[id].ChatMessages[1]
	reply.Content = append(reply.Content, rawBlock{Type: "tool_result", Name: "SendUserFile",
		FileDeliveries: []rawDelivery{
			{FileUUID: "f3", Path: "/mnt/user-data/outputs/jegyzet-a.pdf"},
			{FileUUID: "f4", Path: "/mnt/user-data/outputs/jegyzet-b.pdf"},
			{FileUUID: "f3", Path: "/mnt/user-data/outputs/lap.pdf"}}})
	fake.mu.Unlock()
	a.open(context.Background(), `{"uuid":"`+id+`"}`)

	for _, name := range []string{"jegyzet-a", "jegyzet-b"} {
		a.saveFile(context.Background(), `{"conversation":"`+id+`","path":"/mnt/user-data/outputs/`+name+`.pdf"}`)
		notices := rec.of(msgNotice)
		if last := notices[len(notices)-1]; !strings.Contains(last, "Elmentve a könyvtárba: "+name) {
			t.Errorf("%s: last notice = %s", name, last)
		}
	}
	a.saveFile(context.Background(), `{"conversation":"`+id+`","path":"/mnt/user-data/outputs/lap.pdf"}`)
	notices := rec.of(msgNotice)
	if last := notices[len(notices)-1]; !strings.Contains(last, "nem PDF-et adott") {
		t.Errorf("junk: last notice = %s", last)
	}
	if docs, _ := a.library.pdfs(); len(docs) != 2 {
		t.Errorf("library = %+v", docs)
	}
	if !strings.Contains(strings.Join(notices, " "), "Letöltés: jegyzet-a.pdf") {
		t.Errorf("no progress notice in %v", notices)
	}
}

func TestSaveReplyAsPDF(t *testing.T) {
	fake := newFake()
	a, _ := testApp(t, fake)
	a.send(context.Background(), `{"text":"Összefoglaló"}`)
	var id string
	for k := range fake.convs {
		id = k
	}
	v, _ := a.cachedConversation(id)
	a.saveReply(`{"conversation":"` + id + `","message":"` + v.Messages[1].UUID + `"}`)
	docs, _ := a.library.pdfs()
	if len(docs) != 1 || docs[0].Name != "Összefoglaló" {
		t.Fatalf("library = %+v", docs)
	}
}

func TestSendLibraryPDF(t *testing.T) {
	fake := newFake()
	a, _ := testApp(t, fake)
	docID, err := a.library.addPDF("Fizika jegyzet", []byte("%PDF-1.4 x"), a.now())
	if err != nil {
		t.Fatal(err)
	}
	a.send(context.Background(), `{"text":"Mi ez?","pdfs":["`+docID+`"]}`)
	if len(fake.uploads) != 1 || fake.uploads[0] != "Fizika jegyzet.pdf application/pdf" {
		t.Fatalf("uploads = %v", fake.uploads)
	}
}

func TestSessionFileIsPrivate(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("no Unix permissions")
	}
	st := store{dir: t.TempDir()}
	st.setSessionKey(testKey)
	info, err := os.Stat(filepath.Join(st.dir, "session"))
	if err != nil || info.Mode().Perm() != 0o600 {
		t.Fatalf("session file mode = %v, %v", info.Mode(), err)
	}
}

func TestSetKey(t *testing.T) {
	st := store{dir: t.TempDir()}
	if err := setKey(st, strings.NewReader("hello\n")); err == nil {
		t.Error("accepted something that is not a session key")
	}
	if err := setKey(st, strings.NewReader("sessionKey="+testKey+"\r\n")); err != nil {
		t.Fatal(err)
	}
	if key, _ := st.sessionKey(); key != testKey {
		t.Errorf("key = %q", key)
	}
}

func TestClassify(t *testing.T) {
	cases := []struct {
		status int
		header string
		body   string
		check  func(error) bool
	}{
		{401, "", `{}`, func(e error) bool { return errors.Is(e, errAuth) }},
		{403, "challenge", `<html>`, func(e error) bool { return errors.Is(e, errBlocked) }},
		{429, "", `{"error":{"message":"Rate limited. Please try again later.","type":"rate_limit_error"}}`,
			func(e error) bool { var le *limitError; return errors.As(e, &le) && le.Rate }},
		{429, "", `{"error":{"message":"{\"type\":\"exceeded_limit\",\"resetsAt\":1762606800}","type":"rate_limit_error"}}`,
			func(e error) bool {
				var le *limitError
				return errors.As(e, &le) && !le.Rate && le.ResetsAt.Unix() == 1762606800
			}},
		{500, "", `{}`, func(e error) bool { return errors.Is(e, errFormat) }},
	}
	for _, c := range cases {
		resp := &http.Response{StatusCode: c.status, Header: http.Header{}}
		if c.header != "" {
			resp.Header.Set("cf-mitigated", c.header)
		}
		if err := classify(resp, []byte(c.body)); !c.check(err) {
			t.Errorf("%d %s: got %v", c.status, c.body, err)
		}
	}
}

func TestStreamErrorEvent(t *testing.T) {
	stream := "data: {\"type\":\"error\",\"error\":{\"type\":\"overloaded_error\",\"message\":\"Overloaded\"}}\n\n"
	if err := readStream(strings.NewReader(stream), nil); !errors.Is(err, errFormat) {
		t.Errorf("err = %v", err)
	}
}

func TestLongMessagesArriveInParts(t *testing.T) {
	a, rec := testApp(t, newFake())
	long := conversationView{UUID: "c", Name: strings.Repeat("ő", 100_000), Messages: []messageView{}}
	a.emit(msgConversation, long)
	var joined strings.Builder
	for i, m := range rec.msgs {
		if len(m.Contents) > partLimit || !utf8.ValidString(m.Contents) {
			t.Fatalf("part %d: %d bytes, valid UTF-8: %v", i, len(m.Contents), utf8.ValidString(m.Contents))
		}
		last := i == len(rec.msgs)-1
		if (m.Type == msgPart) == last {
			t.Fatalf("part %d has type %d", i, m.Type)
		}
		joined.WriteString(m.Contents)
	}
	var got conversationView
	if err := json.Unmarshal([]byte(joined.String()), &got); err != nil || got.Name != long.Name {
		t.Fatalf("joined message differs: %v", err)
	}
	if len(rec.msgs) < 4 || rec.msgs[len(rec.msgs)-1].Type != msgConversation {
		t.Errorf("%d packets", len(rec.msgs))
	}
}

func TestWaitClosedReturnsWhenAppLoadCloses(t *testing.T) {
	ours, theirs := net.Pipe()
	f := &frontendConn{conn: ours}
	go func() {
		time.Sleep(50 * time.Millisecond)
		theirs.Close()
	}()
	start := time.Now()
	f.waitClosed(5 * time.Second)
	if d := time.Since(start); d < 40*time.Millisecond || d > 2*time.Second {
		t.Errorf("returned after %v", d)
	}
}

func TestWaitClosedGivesUp(t *testing.T) {
	ours, theirs := net.Pipe()
	defer theirs.Close()
	f := &frontendConn{conn: ours}
	start := time.Now()
	f.waitClosed(100 * time.Millisecond)
	if d := time.Since(start); d > 2*time.Second {
		t.Errorf("returned after %v", d)
	}
}

func TestCodeListSkipsArchived(t *testing.T) {
	fake := newFake()
	a, rec := testApp(t, fake)
	a.codeRefresh(context.Background())
	all := rec.of(msgCodeState)
	var st listState
	json.Unmarshal([]byte(all[len(all)-1]), &st)
	if st.Status != "ready" || len(st.Conversations) != 2 {
		t.Fatalf("state = %+v", st)
	}
	if got := st.Conversations[0].UpdatedAt; !strings.HasPrefix(got, "Dolgozik · Felhő · ") {
		t.Errorf("line = %q", got)
	}
	if got := st.Conversations[1]; got.Name != "Névtelen munkamenet" || !strings.HasPrefix(got.UpdatedAt, "Rád vár · Gép · ") {
		t.Errorf("second = %+v", got)
	}
	if fake.codeHdr.Get("anthropic-version") == "" || fake.codeHdr.Get("x-organization-uuid") != "org-chat" {
		t.Errorf("headers = %v", fake.codeHdr)
	}
}

func TestCodeOpenShowsTurns(t *testing.T) {
	a, rec := testApp(t, newFake())
	a.refresh(context.Background()) // model names
	a.codeOpen(context.Background(), `{"uuid":"cse_01Done"}`)
	all := rec.of(msgConversation)
	var v conversationView
	json.Unmarshal([]byte(all[len(all)-1]), &v)
	if !v.Code || v.Streaming || v.Model != "Code · Felhő · Opus 5.5 · Kész" {
		t.Errorf("view = %+v", v)
	}
	if len(v.Messages) != 2 {
		t.Fatalf("messages = %+v", v.Messages)
	}
	if m := v.Messages[0]; m.Sender != "human" || m.Text != "Javítsd ki a hibát" {
		t.Errorf("human = %+v", m)
	}
	m := v.Messages[1]
	if m.Text != "Megnézem.\n\nKész, átírtam." || strings.Join(m.Notes, ",") != "Gondolkodás,Fájl olvasása ×2,Fájl szerkesztése" {
		t.Errorf("claude = %q %v", m.Text, m.Notes)
	}
}

func TestCodeSendPostsUserEvent(t *testing.T) {
	fake := newFake()
	a, rec := testApp(t, fake)
	old := watchEvery
	watchEvery = time.Millisecond
	defer func() { watchEvery = old }()
	a.codeSend(context.Background(), `{"conversation":"cse_01Done","text":" futtasd a teszteket ","image":"`+tinyPNGURL+`"}`)
	if len(fake.codeSent) != 1 {
		t.Fatalf("sent = %v", fake.codeSent)
	}
	var body struct {
		Events []struct {
			Payload struct {
				Type    string `json:"type"`
				Message struct {
					Role    string `json:"role"`
					Content []struct {
						Type string `json:"type"`
						Text string `json:"text"`
					} `json:"content"`
				} `json:"message"`
			} `json:"payload"`
		} `json:"events"`
	}
	json.Unmarshal([]byte(fake.codeSent[0]), &body)
	e := body.Events[0]
	if e.Payload.Type != "user" || e.Payload.Message.Role != "user" || len(e.Payload.Message.Content) != 2 ||
		e.Payload.Message.Content[0].Type != "image" || e.Payload.Message.Content[1].Text != codeHeader+"futtasd a teszteket" {
		t.Errorf("event = %+v", e)
	}
	if d := rec.of(msgDraftState); len(d) == 0 {
		t.Error("draft not cleared")
	}
	a.stopWatching()
}

func TestCodeHeaderHiddenOnTablet(t *testing.T) {
	v := buildCodeSession(rawCodeSession{ID: "cse_1"}, []codeEvent{
		{Source: "client", Payload: struct {
			Type    string          `json:"type"`
			UUID    string          `json:"uuid"`
			Message json.RawMessage `json:"message"`
		}{Type: "user", Message: json.RawMessage(`{"content":[{"type":"text","text":` + strconvQuote(codeHeader+"szia") + `}]}`)}},
	}, nil)
	if len(v.Messages) != 1 || v.Messages[0].Text != "szia" {
		t.Errorf("messages = %+v", v.Messages)
	}
}

func strconvQuote(s string) string { b, _ := json.Marshal(s); return string(b) }

func TestValidCodeID(t *testing.T) {
	for id, want := range map[string]bool{"cse_016W9ALB4AYsnNojcY3w22ES": true, "cse_": false, "cse_a/b": false, "session_1": false, "cse_../x": false} {
		if validCodeID(id) != want {
			t.Errorf("%q", id)
		}
	}
}

func TestCodeCreateStartsSession(t *testing.T) {
	fake := newFake()
	a, rec := testApp(t, fake)
	old := watchEvery
	watchEvery = time.Millisecond
	defer func() { watchEvery = old }()
	a.refresh(context.Background())
	a.codeRefresh(context.Background())
	st := a.cachedCodeList()
	if len(st.Environments) != 2 || st.Environments[1].Name != "Gép: laptop" || len(st.Repos) != 1 || st.Repos[0].Name != "szbi-installer" {
		t.Fatalf("choices = %+v %+v", st.Environments, st.Repos)
	}
	a.codeCreate(context.Background(), `{"environment":"env_full","repo":"https://github.com/Roli4441/szbi-installer","model":"claude-opus-5-5","text":"Javítsd a telepítőt"}`)
	a.stopWatching()
	if len(fake.codeCreated) != 3 {
		t.Fatalf("calls = %v", fake.codeCreated)
	}
	var create struct {
		Title       string `json:"title"`
		Environment string `json:"environment_id"`
		Config      struct {
			Model    string                 `json:"model"`
			Sources  []struct{ URL string } `json:"sources"`
			Outcomes []struct {
				GitInfo struct {
					Repo     string   `json:"repo"`
					Branches []string `json:"branches"`
				} `json:"git_info"`
			} `json:"outcomes"`
		} `json:"config"`
	}
	json.Unmarshal([]byte(fake.codeCreated[0]), &create)
	if create.Title != "Javítsd a telepítőt" || create.Environment != "env_full" || create.Config.Model != "claude-opus-5-5" ||
		len(create.Config.Sources) != 1 || create.Config.Outcomes[0].GitInfo.Repo != "Roli4441/szbi-installer" ||
		!strings.HasPrefix(create.Config.Outcomes[0].GitInfo.Branches[0], "claude/rm2-") {
		t.Errorf("create = %+v", create)
	}
	if ev := fake.codeCreated[1]; !strings.Contains(ev, `"set_permission_mode"`) || !strings.Contains(ev, `"session_id":"session_01New"`) || !strings.Contains(ev, "Javítsd a telepítőt") {
		t.Errorf("events = %s", ev)
	}
	if !strings.HasPrefix(fake.codeCreated[2], "PUT ") {
		t.Errorf("title = %s", fake.codeCreated[2])
	}
	convs := rec.of(msgConversation)
	var v conversationView
	json.Unmarshal([]byte(convs[len(convs)-1]), &v)
	if v.UUID != "cse_01New" || !v.Code {
		t.Errorf("shown = %+v", v)
	}
	if st := a.cachedCodeList(); st.Environment != "env_full" || st.Model != "claude-opus-5-5" {
		t.Errorf("choice not kept: %+v", st)
	}
}

func TestCodeCreateRefusesUnknownEnvironment(t *testing.T) {
	fake := newFake()
	a, rec := testApp(t, fake)
	a.codeRefresh(context.Background())
	a.codeCreate(context.Background(), `{"environment":"env_other","text":"szia"}`)
	if len(fake.codeCreated) != 0 {
		t.Errorf("calls = %v", fake.codeCreated)
	}
	convs := rec.of(msgConversation)
	if len(convs) == 0 || !strings.Contains(convs[len(convs)-1], `"deleted":true`) {
		t.Errorf("frontend not sent back to the draft: %v", convs)
	}
}
