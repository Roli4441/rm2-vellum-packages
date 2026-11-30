package main

import (
	"context"
	"encoding/json"
	"reflect"
	"strings"
	"time"
)

// The Claude Code side of the app: the sessions list, one session, a reply.

func (a *app) cachedCodeList() codeListState {
	var st codeListState
	a.store.loadJSON("code-list.json", &st)
	if st.Conversations == nil {
		st.Conversations = []listItem{}
	}
	if st.Environments == nil {
		st.Environments = []choice{}
	}
	if st.Repos == nil {
		st.Repos = []choice{}
	}
	return st
}

// updateCodeList changes the kept list under the lock and shows it.
func (a *app) updateCodeList(change func(*codeListState)) {
	a.mu.Lock()
	st := a.cachedCodeList()
	change(&st)
	if st.Status == "ready" {
		_ = a.store.saveJSON("code-list.json", st)
	}
	a.mu.Unlock()
	a.emit(msgCodeState, st)
}

func (a *app) codeRefresh(ctx context.Context) {
	c, err := a.claude()
	if err != nil || c == nil {
		a.updateCodeList(func(st *codeListState) { st.Status = "no_key" })
		return
	}
	a.updateCodeList(func(st *codeListState) { st.Status, st.Error = "syncing", "" })
	raw, err := c.codeSessions(ctx)
	if err != nil {
		status, text := explain(err)
		a.updateCodeList(func(st *codeListState) { st.Status, st.Error = status, text })
		return
	}
	envs, envErr := c.codeEnvironments(ctx)
	a.updateCodeList(func(st *codeListState) {
		st.Status, st.Error = "ready", ""
		st.Conversations = buildCodeList(raw)
		st.UpdatedAt = a.now().In(budapest).Format("15:04")
		st.Repos = buildRepos(codeRepos(raw))
		if envErr == nil {
			st.Environments = buildEnvironments(envs)
		}
		if !hasChoice(st.Environments, st.Environment) {
			st.Environment = ""
		}
		if !hasChoice(st.Repos, st.Repo) {
			st.Repo = ""
		}
	})
}

// codeCreate starts a new session from the compose screen. On failure the
// frontend goes back to the draft, as with a chat whose first send failed.
func (a *app) codeCreate(ctx context.Context, contents string) {
	var req struct {
		Environment string `json:"environment"`
		Repo        string `json:"repo"`
		Model       string `json:"model"`
		Text        string `json:"text"`
		Image       string `json:"image"`
	}
	back := func(text string) {
		a.say(text, true)
		a.emit(msgConversation, conversationView{Deleted: true, Messages: []messageView{}})
	}
	if json.Unmarshal([]byte(contents), &req) != nil {
		return
	}
	req.Text = strings.TrimSpace(req.Text)
	png, err := decodePNG(req.Image)
	if err != nil {
		back("A kézírás képe hibás.")
		return
	}
	if req.Text == "" && png == nil {
		return
	}
	// Only what claude.ai offered.
	st := a.cachedCodeList()
	if !hasChoice(st.Environments, req.Environment) {
		back("Válassz környezetet (Frissítés a Code listán).")
		return
	}
	if !hasChoice(st.Repos, req.Repo) {
		req.Repo = ""
	}
	if !hasModel(a.cachedOptions().Models, req.Model) {
		req.Model = ""
	}
	c, err := a.claude()
	if err != nil || c == nil {
		back("Nincs belépés a tableten (README).")
		return
	}
	title := firstLine(req.Text)
	if title == "" {
		title = "Kézírás " + a.now().In(budapest).Format("01-02 15:04")
	}
	id, err := c.codeCreate(ctx, newCode{Environment: req.Environment, Repo: req.Repo, Model: req.Model,
		Title: title, Text: codeHeader + req.Text, Image: png})
	if id == "" {
		_, text := explain(err)
		back(text)
		return
	}
	if err != nil {
		_, text := explain(err)
		a.say("A munkamenet elindult, de az üzenet nem ment el: "+text, true)
	} else {
		a.mu.Lock()
		_ = a.store.remove("draft.json")
		a.mu.Unlock()
		a.emit(msgDraftState, draft{PDFs: []libraryDoc{}})
	}
	a.updateCodeList(func(st *codeListState) { st.Environment, st.Repo, st.Model = req.Environment, req.Repo, req.Model })
	if v, ferr := a.fetchCode(ctx, c, id); ferr == nil {
		a.emit(msgConversation, v)
	}
	a.watch(ctx, c, id, true)
}

func (a *app) fetchCode(ctx context.Context, c *claudeClient, id string) (conversationView, error) {
	s, err := c.codeSession(ctx, id)
	if err != nil {
		return conversationView{}, err
	}
	events, err := c.codeEvents(ctx, id)
	if err != nil {
		return conversationView{}, err
	}
	if s.ID == "" {
		s.ID = id
	}
	v := buildCodeSession(s, events, a.cachedOptions().Models)
	a.mu.Lock()
	_ = a.store.saveJSON(convFile(id), v)
	a.mu.Unlock()
	return v, nil
}

func (a *app) codeOpen(ctx context.Context, contents string) {
	var in struct {
		UUID string `json:"uuid"`
	}
	_ = json.Unmarshal([]byte(contents), &in)
	if !validCodeID(in.UUID) {
		return
	}
	a.stopWatching()
	if v, ok := a.cachedConversation(in.UUID); ok {
		a.emit(msgConversation, v)
	}
	c, err := a.claude()
	if err != nil || c == nil {
		return
	}
	v, err := a.fetchCode(ctx, c, in.UUID)
	if err != nil {
		_, text := explain(err)
		a.say(text, true)
		return
	}
	a.emit(msgConversation, v)
	if v.Streaming {
		a.watch(ctx, c, in.UUID, false)
	}
}

func (a *app) codeSend(ctx context.Context, contents string) {
	var req sendRequest
	if json.Unmarshal([]byte(contents), &req) != nil || !validCodeID(req.Conversation) {
		return
	}
	req.Text = strings.TrimSpace(req.Text)
	png, err := decodePNG(req.Image)
	if err != nil {
		a.say("A kézírás képe hibás.", true)
		return
	}
	if req.Text == "" && png == nil {
		return
	}
	c, err := a.claude()
	if err != nil || c == nil {
		a.say("Nincs belépés a tableten (README).", true)
		return
	}
	if err := c.codeSend(ctx, req.Conversation, codeHeader+req.Text, png); err != nil {
		_, text := explain(err)
		a.say(text, true)
		return
	}
	a.mu.Lock()
	_ = a.store.remove("draft.json")
	a.mu.Unlock()
	a.emit(msgDraftState, draft{PDFs: []libraryDoc{}})
	a.watch(ctx, c, req.Conversation, true)
}

func (a *app) stopWatching() {
	a.watchMu.Lock()
	defer a.watchMu.Unlock()
	if a.stopWatch != nil {
		a.stopWatch()
		a.stopWatch = nil
	}
}

// watchEvery and watchFor are how often and how long a working session is
// followed: e-ink redraws, so not more often.
var (
	watchEvery = 5 * time.Second
	watchFor   = 20 * time.Minute
)

// watch follows one session in the background until Claude Code stops
// working on it. justSent: it may not have started yet, so give it a moment.
func (a *app) watch(ctx context.Context, c *claudeClient, id string, justSent bool) {
	a.stopWatching()
	ctx, cancel := context.WithTimeout(ctx, watchFor)
	a.watchMu.Lock()
	a.stopWatch = cancel
	a.watchMu.Unlock()
	go func() {
		defer cancel()
		var last conversationView
		sawWork := !justSent
		for polls := 0; ; polls++ {
			v, err := a.fetchCode(ctx, c, id)
			if ctx.Err() != nil {
				return
			}
			if err == nil {
				if !reflect.DeepEqual(v, last) {
					a.emit(msgConversation, v)
					last = v
				}
				sawWork = sawWork || v.Streaming
				if !v.Streaming && (sawWork || polls >= 6) {
					return
				}
			}
			select {
			case <-ctx.Done():
				return
			case <-time.After(watchEvery):
			}
		}
	}()
}
