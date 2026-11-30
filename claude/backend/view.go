package main

import (
	"encoding/json"
	"path"
	"sort"
	"strconv"
	"strings"
	"time"
)

// What the QML side gets: plain, already decided, no claude.ai shapes.

type conversationView struct {
	UUID      string        `json:"uuid"`
	Name      string        `json:"name"`
	UpdatedAt string        `json:"updatedAt"`
	Model     string        `json:"model"` // its name for the screen, fixed per conversation
	Leaf      string        `json:"leaf"`  // the message a new one answers
	Messages  []messageView `json:"messages"`
	Streaming bool          `json:"streaming,omitempty"`
	Code      bool          `json:"code,omitempty"`    // a Claude Code session, not a chat
	Deleted   bool          `json:"deleted,omitempty"` // a new one whose first message failed
}

type messageView struct {
	UUID        string     `json:"uuid"`
	Sender      string     `json:"sender"` // human, assistant
	Text        string     `json:"text"`   // markdown
	Notes       []string   `json:"notes"`  // thinking and tool use, folded on screen
	Attachments []string   `json:"attachments"`
	Files       []fileView `json:"files"` // made by Claude, can go to the library
}

type fileView struct {
	Name string `json:"name"`
	Path string `json:"path"`
	ID   string `json:"id"` // file_uuid
	PDF  bool   `json:"pdf"`
}

type listItem struct {
	UUID      string `json:"uuid"`
	Name      string `json:"name"`
	UpdatedAt string `json:"updatedAt"`
}

// optionsView is what a new conversation can be started with, the choice
// made last time, and the usage line under the list's title.
type optionsView struct {
	Models   []modelOption   `json:"models"`
	Projects []projectOption `json:"projects"`
	Model    string          `json:"model"`   // last used, "" = claude.ai's default
	Project  string          `json:"project"` // last used, "" = none
	Usage    string          `json:"usage"`
}

// modelName is what the screen calls a model: the picker's name when known.
func modelName(id string, models []modelOption) string {
	for _, m := range models {
		if m.ID == id {
			return m.Name
		}
	}
	return id
}

// usageText is "5 óra: 4% (00:50-ig) · Hét: 25% (11-28 05:00-ig)".
func usageText(u rawUsage) string {
	var parts []string
	add := func(label string, w *usageWindow, layout string) {
		if w == nil {
			return
		}
		s := label + ": " + strconv.Itoa(int(w.Utilization+0.5)) + "%"
		if t, err := time.Parse(time.RFC3339Nano, w.ResetsAt); err == nil {
			s += " (" + t.In(budapest).Format(layout) + "-ig)"
		}
		parts = append(parts, s)
	}
	add("5 óra", u.FiveHour, "15:04")
	add("Hét", u.SevenDay, "01-02 15:04")
	return strings.Join(parts, " · ")
}

var budapest = mustLocation("Europe/Budapest")

func mustLocation(name string) *time.Location {
	loc, err := time.LoadLocation(name)
	if err != nil {
		return time.FixedZone("CET", 3600)
	}
	return loc
}

// shortTime turns an RFC 3339 stamp into Budapest time for the screen.
func shortTime(stamp string) string {
	t, err := time.Parse(time.RFC3339Nano, stamp)
	if err != nil {
		return ""
	}
	return t.In(budapest).Format("2006-01-02 15:04")
}

func buildList(raw []conversationSummary) []listItem {
	out := make([]listItem, 0, len(raw))
	for _, c := range raw {
		name := strings.TrimSpace(c.Name)
		if name == "" {
			name = "Névtelen beszélgetés"
		}
		out = append(out, listItem{UUID: c.UUID, Name: name, UpdatedAt: shortTime(c.UpdatedAt)})
	}
	return out
}

// currentBranch is the path the web app shows: from the current leaf up to
// the root. Without a known leaf, the newest message stands in for it.
func currentBranch(conv *rawConversation) []rawMessage {
	byID := make(map[string]rawMessage, len(conv.ChatMessages))
	for _, m := range conv.ChatMessages {
		byID[m.UUID] = m
	}
	leaf, ok := byID[conv.CurrentLeaf]
	if !ok {
		for _, m := range conv.ChatMessages {
			if !ok || m.Index > leaf.Index || (m.Index == leaf.Index && m.CreatedAt > leaf.CreatedAt) {
				leaf, ok = m, true
			}
		}
	}
	if !ok {
		return nil
	}
	var branch []rawMessage
	seen := map[string]bool{}
	for m, found := leaf, true; found && !seen[m.UUID]; m, found = byID[m.Parent] {
		seen[m.UUID] = true
		branch = append(branch, m)
	}
	sort.SliceStable(branch, func(i, j int) bool { return branch[i].Index < branch[j].Index })
	return branch
}

func buildConversation(conv *rawConversation) conversationView {
	v := conversationView{UUID: conv.UUID, Name: strings.TrimSpace(conv.Name), UpdatedAt: shortTime(conv.UpdatedAt)}
	if v.Name == "" {
		v.Name = "Névtelen beszélgetés"
	}
	for _, m := range currentBranch(conv) {
		v.Messages = append(v.Messages, buildMessage(m))
		v.Leaf = m.UUID
	}
	if v.Messages == nil {
		v.Messages = []messageView{}
	}
	return v
}

// rm2Header goes before every message the tablet sends, so Claude knows
// where it is and saves files to the reMarkable cloud instead of relying
// on the tablet's download. buildMessage hides it again.
const rm2Header = "[Ezt a reMarkable 2 tabletemről írom. Ha fájlt, dokumentumot vagy bármi letölthetőt kérek, " +
	"töltsd fel a reMarkable Cloud connectorral a felhőmbe (szöveghez upload_markdown_as_pdf, " +
	"kész fájlhoz upload_document vagy upload_from_url), mert a tableten a letöltés és feltöltés néha akadozik. " +
	"Utána írd meg, milyen néven és melyik mappába került.]\n\n"

// codeHeader does the same for Claude Code sessions, which have the repo
// instead of the reMarkable connector; the screen is e-ink and slow to page.
const codeHeader = "[Ezt a reMarkable 2 tabletemről írom, e-ink kijelzőn olvasom. " +
	"Válaszolj tömören; hosszú kódot és diffet csak akkor írj ki, ha kérem.]\n\n"

func buildMessage(m rawMessage) messageView {
	mv := messageView{UUID: m.UUID, Sender: m.Sender, Notes: []string{}, Attachments: []string{}, Files: []fileView{}}
	var text []string
	for _, b := range m.Content {
		switch b.Type {
		case "text":
			if strings.TrimSpace(b.Text) != "" {
				text = append(text, b.Text)
			}
		case "thinking":
			mv.Notes = append(mv.Notes, "Gondolkodás")
		case "tool_use":
			mv.Notes = append(mv.Notes, toolNote(b))
		case "tool_result":
			for _, d := range b.FileDeliveries {
				if d.Path == "" {
					continue
				}
				name := path.Base(d.Path)
				mv.Files = append(mv.Files, fileView{Name: name, Path: d.Path, ID: d.FileUUID, PDF: strings.EqualFold(path.Ext(name), ".pdf")})
			}
		}
	}
	if len(text) == 0 && m.Text != "" {
		text = append(text, m.Text)
	}
	mv.Text = strings.Join(text, "\n\n")
	if m.Sender == "human" {
		mv.Text = strings.TrimPrefix(mv.Text, rm2Header)
	}
	for _, f := range m.Files {
		if f.FileName != "" {
			mv.Attachments = append(mv.Attachments, f.FileName)
		}
	}
	for _, raw := range m.Attachments {
		var a struct {
			FileName string `json:"file_name"`
		}
		if json.Unmarshal(raw, &a) == nil && a.FileName != "" {
			mv.Attachments = append(mv.Attachments, a.FileName)
		}
	}
	mv.Notes = foldNotes(mv.Notes)
	return mv
}

func toolNote(b rawBlock) string {
	switch b.Name {
	case "web_search", "WebSearch":
		return "Keresés a weben"
	case "web_fetch", "WebFetch":
		return "Weboldal olvasása"
	case "SendUserFile", "present_files":
		return "Fájl átadása"
	case "":
		return "Eszköz"
	}
	return "Eszköz: " + b.Name
}

// foldNotes keeps a long tool run short: "Keresés a weben ×4".
func foldNotes(notes []string) []string {
	out := []string{}
	count := map[string]int{}
	for _, n := range notes {
		if count[n] == 0 {
			out = append(out, n)
		}
		count[n]++
	}
	for i, n := range out {
		if count[n] > 1 {
			out[i] = n + " ×" + strconv.Itoa(count[n])
		}
	}
	return out
}

// Claude Code sessions, shaped like the chat views so the same screens show
// them.

func codeState(s rawCodeSession) string {
	switch {
	case s.Status == "archived":
		return "Archivált"
	case s.WorkerStatus == "requires_action":
		return "Rád vár"
	case s.WorkerStatus == "running":
		return "Dolgozik"
	}
	return "Kész"
}

func codeWhere(s rawCodeSession) string {
	switch {
	case s.EnvironmentKind == "anthropic_cloud":
		return "Felhő"
	case s.ConnectionStatus == "connected":
		return "Gép"
	}
	return "Gép, offline"
}

// buildCodeList keeps the sessions not archived; the date line says what
// each is doing and where: "Dolgozik · Felhő · 2026-11-25 19:00".
func buildCodeList(raw []rawCodeSession) []listItem {
	out := []listItem{}
	for _, s := range raw {
		if s.Status == "archived" || !validCodeID(s.ID) {
			continue
		}
		name := strings.TrimSpace(s.Title)
		if name == "" {
			name = "Névtelen munkamenet"
		}
		out = append(out, listItem{UUID: s.ID, Name: name,
			UpdatedAt: codeState(s) + " · " + codeWhere(s) + " · " + shortTime(s.UpdatedAt)})
	}
	return out
}

// buildCodeSession turns the events into turns: the owner's messages, and
// between them one Claude message holding its text, with tool use as notes.
// Tool results and Claude Code's own bookkeeping are left out.
func buildCodeSession(s rawCodeSession, events []codeEvent, models []modelOption) conversationView {
	v := conversationView{UUID: s.ID, Name: strings.TrimSpace(s.Title), UpdatedAt: shortTime(s.UpdatedAt), Code: true,
		Streaming: s.WorkerStatus == "running", Messages: []messageView{}}
	if v.Name == "" {
		v.Name = "Névtelen munkamenet"
	}
	v.Model = "Code · " + codeWhere(s) + " · " + strings.TrimPrefix(modelName(s.Config.Model, models), "Claude ") + " · " + codeState(s)
	var claude *messageView
	for _, e := range events {
		var msg struct {
			Content json.RawMessage `json:"content"`
		}
		_ = json.Unmarshal(e.Payload.Message, &msg)
		var blocks []rawBlock
		var plain string
		if json.Unmarshal(msg.Content, &plain) != nil {
			_ = json.Unmarshal(msg.Content, &blocks)
		}
		switch {
		case e.Payload.Type == "user" && e.Source == "client":
			m := messageView{UUID: e.Payload.UUID, Sender: "human", Text: plain, Notes: []string{}, Attachments: []string{}, Files: []fileView{}}
			var text []string
			for _, b := range blocks {
				switch b.Type {
				case "text":
					text = append(text, b.Text)
				case "image":
					m.Attachments = append(m.Attachments, "Kép")
				}
			}
			if plain == "" {
				m.Text = strings.Join(text, "\n\n")
			}
			m.Text = strings.TrimPrefix(m.Text, codeHeader)
			v.Messages = append(v.Messages, m)
			claude = nil
		case e.Payload.Type == "assistant":
			if claude == nil {
				v.Messages = append(v.Messages, messageView{UUID: e.Payload.UUID, Sender: "assistant", Notes: []string{}, Attachments: []string{}, Files: []fileView{}})
				claude = &v.Messages[len(v.Messages)-1]
			}
			for _, b := range blocks {
				switch b.Type {
				case "text":
					if strings.TrimSpace(b.Text) == "" {
						continue
					}
					if claude.Text != "" {
						claude.Text += "\n\n"
					}
					claude.Text += b.Text
				case "thinking":
					claude.Notes = append(claude.Notes, "Gondolkodás")
				case "tool_use":
					claude.Notes = append(claude.Notes, codeToolNote(b.Name))
				}
			}
		}
	}
	for i := range v.Messages {
		v.Messages[i].Notes = foldNotes(v.Messages[i].Notes)
	}
	return v
}

func codeToolNote(name string) string {
	switch name {
	case "Bash", "PowerShell":
		return "Parancs"
	case "Read":
		return "Fájl olvasása"
	case "Edit", "Write", "NotebookEdit":
		return "Fájl szerkesztése"
	case "Grep", "Glob":
		return "Keresés a kódban"
	case "WebSearch", "WebFetch":
		return "Keresés a weben"
	case "Agent", "Task":
		return "Segédágens"
	case "TodoWrite":
		return "Teendőlista"
	}
	return toolNote(rawBlock{Name: name})
}

type choice struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// codeListState is the sessions list plus what a new session can start
// with, and the choice made last time.
type codeListState struct {
	listState
	Environments []choice `json:"environments"`
	Repos        []choice `json:"repos"` // GitHub URLs
	Environment  string   `json:"environment"`
	Repo         string   `json:"repo"`
	Model        string   `json:"model"`
}

func buildEnvironments(envs []codeEnvironment) []choice {
	out := []choice{}
	for _, e := range envs {
		if e.State != "active" || e.ID == "" {
			continue
		}
		name := e.Name
		if e.Kind == "bridge" {
			name = "Gép: " + name
		}
		out = append(out, choice{ID: e.ID, Name: name})
	}
	return out
}

func buildRepos(urls []string) []choice {
	out := []choice{}
	for _, u := range urls {
		out = append(out, choice{ID: u, Name: path.Base(u)})
	}
	return out
}

func hasChoice(list []choice, id string) bool {
	for _, c := range list {
		if c.ID == id {
			return true
		}
	}
	return false
}
