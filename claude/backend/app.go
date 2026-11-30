package main

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"unicode/utf8"
)

// Frontend <-> backend message types. Keep in sync with ui/main.qml.
const (
	msgHello     = 1  // frontend: send everything known, then refresh the list
	msgOpen      = 2  // frontend: {"uuid"}
	msgSend      = 3  // frontend: {"conversation", "text", "image", "pdfs": [id]}
	msgDraft     = 4  // frontend: draft
	msgLibrary   = 5  // frontend: list the library's PDFs
	msgSaveReply = 6  // frontend: {"conversation", "message"}
	msgSaveFile  = 7  // frontend: {"conversation", "path", "name"}
	msgRestartUI = 8  // frontend: restart xochitl so new documents show
	msgCodeList  = 9  // frontend: refresh the Claude Code sessions
	msgCodeOpen  = 10 // frontend: {"uuid"} of a session
	msgCodeSend  = 11 // frontend: {"conversation", "text", "image"}
	msgCodeNew   = 12 // frontend: {"environment", "repo", "model", "text", "image"}

	msgState        = 100 // backend: list state
	msgConversation = 101 // backend: conversationView
	msgLibraryList  = 102 // backend: {"docs": [...]}
	msgNotice       = 103 // backend: {"text", "error", "restart"}
	msgDraftState   = 104 // backend: draft
	msgPart         = 105 // backend: the start of a long message, see emit
	msgOptions      = 106 // backend: optionsView
	msgCodeState    = 107 // backend: listState of Claude Code sessions
)

// partLimit keeps each AppLoad packet well under the socket buffer: a
// SOCK_SEQPACKET write larger than that fails outright.
const partLimit = 64 << 10

type listState struct {
	Status        string     `json:"status"` // no_key, syncing, ready, error, auth
	Error         string     `json:"error,omitempty"`
	Conversations []listItem `json:"conversations"`
	UpdatedAt     string     `json:"updatedAt,omitempty"`
}

type notice struct {
	Text    string `json:"text"`
	Error   bool   `json:"error,omitempty"`
	Restart bool   `json:"restart,omitempty"` // offer to restart xochitl
}

type app struct {
	store   store
	library library
	sink    func(uint32, string) error
	now     func() time.Time

	mu      sync.Mutex // the cache files and the client
	emitMu  sync.Mutex // one message's parts stay together
	client  *claudeClient
	sending atomic.Bool
	// Stops following the Claude Code session that is being followed.
	watchMu   sync.Mutex
	stopWatch context.CancelFunc
	// Restarting xochitl, swapped out by tests.
	restartUI func() error
}

// emit sends a long message as msgPart packets followed by the last piece
// under its own type; the frontend joins them.
func (a *app) emit(kind uint32, v any) {
	data, err := json.Marshal(v)
	if err != nil {
		return
	}
	a.emitMu.Lock()
	defer a.emitMu.Unlock()
	parts := splitUTF8(string(data), partLimit)
	for i, part := range parts {
		t := uint32(msgPart)
		if i == len(parts)-1 {
			t = kind
		}
		if err := a.sink(t, part); err != nil {
			fmt.Fprintf(os.Stderr, "claude-remarkable: message %d to the frontend: %v\n", kind, err)
			return
		}
	}
}

// splitUTF8 cuts s into pieces of at most limit bytes, never inside a
// character, since AppLoad turns each packet into a string on its own.
func splitUTF8(s string, limit int) []string {
	var parts []string
	for len(s) > limit {
		cut := limit
		for cut > 0 && !utf8.RuneStart(s[cut]) {
			cut--
		}
		parts = append(parts, s[:cut])
		s = s[cut:]
	}
	return append(parts, s)
}

func (a *app) say(text string, isErr bool) { a.emit(msgNotice, notice{Text: text, Error: isErr}) }

// claude returns the client, or nil when no session key is on the tablet.
func (a *app) claude() (*claudeClient, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	key, err := a.store.sessionKey()
	if err != nil || key == "" {
		return nil, err
	}
	if a.client == nil || a.client.key != key {
		a.client = newClaudeClient(a.store.baseURL(), key, a.store.deviceID())
	}
	return a.client, nil
}

// explain turns a failure into words for the screen. It never includes the
// key or message text: callError carries neither.
func explain(err error) (status, text string) {
	var le *limitError
	var ne net.Error
	var ce *callError
	switch {
	case errors.Is(err, errAuth):
		return "auth", "Lejárt a belépés. Másolj át új sessionKey-t a tabletre (README)."
	case errors.Is(err, errBlocked):
		return "error", "A claude.ai blokkolja az appot (Cloudflare)."
	case errors.As(err, &le) && le.Rate:
		return "error", "A claude.ai most lassításra kér. Próbáld újra pár perc múlva."
	case errors.As(err, &le):
		text := "Elérted a használati korlátot."
		if !le.ResetsAt.IsZero() {
			text += " Újra: " + le.ResetsAt.In(budapest).Format("01-02 15:04") + "-tól."
		}
		return "error", text
	case errors.As(err, &ne), errors.Is(err, context.DeadlineExceeded):
		return "error", "Nincs kapcsolat a claude.ai-jal. Van Wi-Fi?"
	case errors.Is(err, errNotPDF):
		return "error", "A claude.ai nem PDF-et adott erre a fájlra. Lehet, hogy már nem érhető el."
	case errors.Is(err, errFormat) && errors.As(err, &ce) && ce.Status != 0:
		return "error", "Ismeretlen válasz a claude.ai-tól (" + ce.Call + ", HTTP " + strconv.Itoa(ce.Status) + ")."
	case errors.Is(err, errFormat) && errors.As(err, &ce):
		return "error", "Ismeretlen válasz a claude.ai-tól (" + ce.Call + ")."
	case errors.As(err, &ce) && ce.Status == 0:
		return "error", "Nincs kapcsolat a claude.ai-jal. Van Wi-Fi?"
	}
	return "error", "Hiba a claude.ai-jal: " + callName(err) + "."
}

func callName(err error) string {
	var ce *callError
	if errors.As(err, &ce) {
		return ce.Call
	}
	return "ismeretlen"
}

func (a *app) cachedList() listState {
	var st listState
	if !a.store.loadJSON("list.json", &st) {
		st = listState{}
	}
	if st.Conversations == nil {
		st.Conversations = []listItem{}
	}
	return st
}

// hello hands the frontend everything on the tablet at once, then refreshes.
func (a *app) hello(ctx context.Context) {
	var d draft
	if a.store.loadJSON("draft.json", &d) {
		a.emit(msgDraftState, d)
	}
	a.emit(msgOptions, a.cachedOptions())
	a.refresh(ctx)
}

func (a *app) refresh(ctx context.Context) {
	st := a.cachedList()
	c, err := a.claude()
	if err != nil {
		st.Status, st.Error = "error", "A belépési fájl nem olvasható."
		a.emit(msgState, st)
		return
	}
	if c == nil {
		st.Status = "no_key"
		a.emit(msgState, st)
		return
	}
	st.Status, st.Error = "syncing", ""
	a.emit(msgState, st)
	raw, err := c.listConversations(ctx, 60)
	if err != nil {
		st.Status, st.Error = explain(err)
		a.emit(msgState, st)
		return
	}
	st = listState{Status: "ready", Conversations: buildList(raw), UpdatedAt: a.now().In(budapest).Format("15:04")}
	a.mu.Lock()
	saveErr := a.store.saveJSON("list.json", st)
	a.mu.Unlock()
	if saveErr != nil {
		st.Error = "Nem sikerült menteni a listát."
	}
	a.emit(msgState, st)
	a.refreshOptions(ctx, c)
}

func (a *app) cachedOptions() optionsView {
	var o optionsView
	a.store.loadJSON("options.json", &o)
	if o.Models == nil {
		o.Models = []modelOption{}
	}
	if o.Projects == nil {
		o.Projects = []projectOption{}
	}
	return o
}

// updateOptions changes the kept options under the lock, so a refresh and a
// send never undo each other, and tells the frontend.
func (a *app) updateOptions(change func(*optionsView)) {
	a.mu.Lock()
	o := a.cachedOptions()
	change(&o)
	_ = a.store.saveJSON("options.json", o)
	a.mu.Unlock()
	a.emit(msgOptions, o)
}

// refreshOptions fetches models, projects and usage. A call that fails keeps
// what the tablet had: none of it is needed to chat.
func (a *app) refreshOptions(ctx context.Context, c *claudeClient) {
	models, mErr := c.models(ctx)
	projects, pErr := c.projects(ctx)
	usage, uErr := c.usage(ctx)
	a.updateOptions(func(o *optionsView) {
		if mErr == nil {
			o.Models = models
		}
		if pErr == nil {
			o.Projects = projects
		}
		if uErr == nil {
			o.Usage = usageText(usage)
		}
		if !hasModel(o.Models, o.Model) {
			o.Model = ""
		}
		if !hasProject(o.Projects, o.Project) {
			o.Project = ""
		}
	})
}

func hasModel(models []modelOption, id string) bool {
	for _, m := range models {
		if m.ID == id {
			return true
		}
	}
	return false
}

func hasProject(projects []projectOption, id string) bool {
	for _, p := range projects {
		if p.UUID == id {
			return true
		}
	}
	return false
}

func (a *app) cachedConversation(id string) (conversationView, bool) {
	var v conversationView
	if !validID(id) && !validCodeID(id) {
		return v, false
	}
	return v, a.store.loadJSON(convFile(id), &v)
}

// fetchConversation loads the fresh tree and keeps it for offline reading.
func (a *app) fetchConversation(ctx context.Context, c *claudeClient, id string) (conversationView, error) {
	raw, err := c.conversation(ctx, id)
	if err != nil {
		return conversationView{}, err
	}
	v := buildConversation(raw)
	v.Model = modelName(raw.Model, a.cachedOptions().Models)
	if v.UUID == "" {
		v.UUID = id
	}
	a.mu.Lock()
	_ = a.store.saveJSON(convFile(id), v)
	a.mu.Unlock()
	return v, nil
}

func (a *app) open(ctx context.Context, contents string) {
	var in struct {
		UUID string `json:"uuid"`
	}
	_ = json.Unmarshal([]byte(contents), &in)
	if !validID(in.UUID) {
		return
	}
	if v, ok := a.cachedConversation(in.UUID); ok {
		a.emit(msgConversation, v)
	}
	c, err := a.claude()
	if err != nil || c == nil {
		return
	}
	v, err := a.fetchConversation(ctx, c, in.UUID)
	if err != nil {
		_, text := explain(err)
		a.say(text, true)
		return
	}
	a.emit(msgConversation, v)
}

type sendRequest struct {
	Conversation string   `json:"conversation"`
	Text         string   `json:"text"`
	Image        string   `json:"image"` // a PNG data URL of the handwriting
	PDFs         []string `json:"pdfs"`
	// Only for a new conversation; "" = claude.ai's default model, no project.
	Model   string `json:"model"`
	Project string `json:"project"`
}

func (a *app) send(ctx context.Context, contents string) {
	if !a.sending.CompareAndSwap(false, true) {
		return
	}
	defer a.sending.Store(false)
	var req sendRequest
	if err := json.Unmarshal([]byte(contents), &req); err != nil {
		return
	}
	req.Text = strings.TrimSpace(req.Text)
	png, err := decodePNG(req.Image)
	if err != nil {
		a.say("A kézírás képe hibás.", true)
		return
	}
	if req.Text == "" && png == nil && len(req.PDFs) == 0 {
		return
	}
	if req.Conversation != "" && !validID(req.Conversation) {
		return
	}
	c, err := a.claude()
	if err != nil || c == nil {
		a.say("Nincs belépés a tableten (README).", true)
		return
	}
	if err := a.sendWith(ctx, c, req, png); err != nil {
		_, text := explain(err)
		a.say(text, true)
	}
	a.refresh(ctx) // new names and order
}

func (a *app) sendWith(ctx context.Context, c *claudeClient, req sendRequest, png []byte) error {
	now := a.now()
	var files, attached []string
	if png != nil {
		id, err := c.upload(ctx, "kezIras.png", "image/png", png)
		if err != nil {
			return err
		}
		files, attached = append(files, id), append(attached, "Kézírás")
	}
	for _, docID := range req.PDFs {
		name, data, err := a.library.readPDF(docID)
		if err != nil {
			a.say("Ez a PDF nem olvasható a könyvtárból.", true)
			return nil
		}
		id, err := c.upload(ctx, safeName(name)+".pdf", "application/pdf", data)
		if err != nil {
			return err
		}
		files, attached = append(files, id), append(attached, name)
	}
	prompt := req.Text
	if prompt == "" && png != nil {
		prompt = "(kézírással írtam, a képen van)"
	}
	prompt = rm2Header + prompt

	var view conversationView
	if req.Conversation == "" {
		name := firstLine(req.Text)
		if name == "" {
			name = "Kézírás " + now.In(budapest).Format("01-02 15:04")
		}
		// Only what claude.ai offered: anything else falls back to its default.
		opts := a.cachedOptions()
		model, project := "", ""
		if hasModel(opts.Models, req.Model) {
			model = req.Model
		}
		if hasProject(opts.Projects, req.Project) {
			project = req.Project
		}
		id, err := c.createConversation(ctx, name, model, project)
		if err != nil {
			return err
		}
		a.updateOptions(func(o *optionsView) { o.Model, o.Project = model, project })
		view = conversationView{UUID: id, Name: name, Model: modelName(model, opts.Models), Messages: []messageView{}}
	} else {
		v, ok := a.cachedConversation(req.Conversation)
		if !ok {
			var err error
			if v, err = a.fetchConversation(ctx, c, req.Conversation); err != nil {
				return err
			}
		}
		view = v
	}

	// Show the question and a growing answer while it streams.
	view.Messages = append(view.Messages,
		messageView{Sender: "human", Text: req.Text, Attachments: attached, Notes: []string{}, Files: []fileView{}},
		messageView{Sender: "assistant", Notes: []string{}, Attachments: []string{}, Files: []fileView{}})
	view.Streaming = true
	a.emit(msgConversation, view)

	accepted := false
	last := time.Time{}
	sendErr := c.complete(ctx, view.UUID, view.Leaf, prompt, files, func(text string) {
		if !accepted {
			accepted = true
			// It reached claude.ai, so the draft is history now.
			a.mu.Lock()
			_ = a.store.remove("draft.json")
			a.mu.Unlock()
			a.emit(msgDraftState, draft{PDFs: []libraryDoc{}})
		}
		// E-ink: about once a second, never per token.
		if time.Since(last) < time.Second {
			return
		}
		last = time.Now()
		view.Messages[len(view.Messages)-1].Text = text
		a.emit(msgConversation, view)
	})
	if sendErr != nil && !accepted && req.Conversation == "" {
		// Nothing reached it: drop the empty conversation, keep the draft.
		_ = c.deleteConversation(context.WithoutCancel(ctx), view.UUID)
		a.emit(msgConversation, conversationView{UUID: view.UUID, Deleted: true, Messages: []messageView{}})
		return sendErr
	}
	// Whatever happened, show what claude.ai has now.
	fresh, err := a.fetchConversation(ctx, c, view.UUID)
	if err == nil {
		a.emit(msgConversation, fresh)
	} else {
		view.Streaming = false
		a.emit(msgConversation, view)
	}
	if sendErr != nil {
		return sendErr
	}
	return err
}

func decodePNG(dataURL string) ([]byte, error) {
	if dataURL == "" {
		return nil, nil
	}
	b64, ok := strings.CutPrefix(dataURL, "data:image/png;base64,")
	if !ok {
		return nil, errors.New("not a PNG data URL")
	}
	data, err := base64.StdEncoding.DecodeString(b64)
	if err != nil || len(data) < 8 || string(data[1:4]) != "PNG" {
		return nil, errors.New("not a PNG")
	}
	return data, nil
}

func firstLine(text string) string {
	line, _, _ := strings.Cut(strings.TrimSpace(text), "\n")
	line = strings.TrimSpace(line)
	if r := []rune(line); len(r) > 50 {
		line = string(r[:50]) + "…"
	}
	return line
}

func (a *app) saveDraft(contents string) {
	var d draft
	if json.Unmarshal([]byte(contents), &d) != nil {
		return
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	if d.Text == "" && len(d.Strokes) == 0 && len(d.PDFs) == 0 {
		_ = a.store.remove("draft.json")
		return
	}
	_ = a.store.saveJSON("draft.json", d)
}

func (a *app) listLibrary() {
	docs, err := a.library.pdfs()
	if err != nil {
		a.say("A könyvtár nem olvasható.", true)
		docs = []libraryDoc{}
	}
	a.emit(msgLibraryList, map[string]any{"docs": docs})
}

func (a *app) saveReply(contents string) {
	var in struct {
		Conversation string `json:"conversation"`
		Message      string `json:"message"`
	}
	_ = json.Unmarshal([]byte(contents), &in)
	v, ok := a.cachedConversation(in.Conversation)
	if !ok {
		return
	}
	for _, m := range v.Messages {
		if m.UUID != in.Message || m.UUID == "" {
			continue
		}
		pdf, err := replyPDF(v.Name, m.Text, a.now())
		if err != nil {
			a.say("Nem sikerült PDF-et készíteni.", true)
			return
		}
		a.addToLibrary(safeName(v.Name), pdf)
		return
	}
}

func (a *app) saveFile(ctx context.Context, contents string) {
	var in struct {
		Conversation string `json:"conversation"`
		Path         string `json:"path"`
	}
	_ = json.Unmarshal([]byte(contents), &in)
	v, ok := a.cachedConversation(in.Conversation)
	if !ok {
		a.say("Nyisd meg újra a beszélgetést, és próbáld ismét.", true)
		return
	}
	file, ok := deliveredPDF(v, in.Path)
	if !ok {
		a.say("Ez a fájl nincs a beszélgetésben.", true)
		return
	}
	c, err := a.claude()
	if err != nil || c == nil {
		a.say("Nincs belépés, a fájl nem tölthető le.", true)
		return
	}
	a.say("Letöltés: "+file.Name+"...", false)
	data, err := c.downloadPDF(ctx, in.Conversation, file.ID, file.Path)
	if err != nil {
		// Call name and status only, like every log line here.
		fmt.Fprintln(os.Stderr, "claude-remarkable:", err)
		_, text := explain(err)
		a.say(text, true)
		return
	}
	a.addToLibrary(safeName(strings.TrimSuffix(file.Name, path.Ext(file.Name))), data)
}

// deliveredPDF keeps saveFile to the PDFs Claude actually handed over.
func deliveredPDF(v conversationView, path string) (fileView, bool) {
	for _, m := range v.Messages {
		for _, f := range m.Files {
			if f.Path == path && f.PDF {
				return f, true
			}
		}
	}
	return fileView{}, false
}

func (a *app) addToLibrary(name string, pdf []byte) {
	_, err := a.library.addPDF(name, pdf, a.now())
	switch {
	case errors.Is(err, errNoSpace):
		a.say("Nincs elég hely a tableten.", true)
	case err != nil:
		a.say("Nem sikerült a könyvtárba menteni.", true)
	default:
		a.emit(msgNotice, notice{Text: "Elmentve a könyvtárba: " + name, Restart: true})
	}
}

func restartXochitl() error {
	return exec.Command("systemctl", "restart", "--no-block", "xochitl").Run()
}

func (a *app) handle(ctx context.Context, msg message) {
	switch msg.Type {
	case msgSystemNewFrontend, msgHello:
		go a.hello(ctx)
	case msgOpen:
		go a.open(ctx, msg.Contents)
	case msgSend:
		go a.send(ctx, msg.Contents)
	case msgDraft:
		a.saveDraft(msg.Contents)
	case msgLibrary:
		go a.listLibrary()
	case msgSaveReply:
		go a.saveReply(msg.Contents)
	case msgSaveFile:
		go a.saveFile(ctx, msg.Contents)
	case msgCodeList:
		go a.codeRefresh(ctx)
	case msgCodeOpen:
		go a.codeOpen(ctx, msg.Contents)
	case msgCodeSend:
		go a.codeSend(ctx, msg.Contents)
	case msgCodeNew:
		go a.codeCreate(ctx, msg.Contents)
	case msgRestartUI:
		if a.restartUI != nil {
			_ = a.restartUI()
		}
	}
}
