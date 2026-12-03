package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math/rand"
	"sync"
	"time"

	"github.com/gorilla/websocket"
)

// One gateway connection, like an open Discord tab: READY gives the account's guilds,
// channels and read state, and events keep it current. It reconnects (resuming when it
// can) with a growing pause, so a sleeping tablet (no tunnel) doesn't cause a flood of tries.

type gwPayload struct {
	Op int             `json:"op"`
	D  json.RawMessage `json:"d"`
	S  *int64          `json:"s"`
	T  string          `json:"t"`
}

type gateway struct {
	s         *server
	mu        sync.Mutex
	sessionID string
	resumeURL string
	seq       int64
	status    string // "connecting", "ready", "waiting", "error"
	lastErr   string
	cancel    context.CancelFunc
}

func (g *gateway) setStatus(status, err string) {
	g.mu.Lock()
	g.status, g.lastErr = status, err
	g.mu.Unlock()
}

func (g *gateway) snapshot() (string, string) {
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.status, g.lastErr
}

// run keeps the connection up until ctx ends or the token turns out to be invalid.
func (g *gateway) run(ctx context.Context, token string) {
	backoff := 5 * time.Second
	for ctx.Err() == nil {
		g.setStatus("connecting", "")
		started := time.Now()
		err := g.session(ctx, token)
		if ctx.Err() != nil {
			return
		}
		var fatal *fatalClose
		if errors.As(err, &fatal) {
			g.s.logf("gateway: fatal %d %s", fatal.code, fatal.text)
			if fatal.code == 4004 {
				g.s.tokenRejected()
				return
			}
			g.setStatus("error", fmt.Sprintf("Discord bontotta a kapcsolatot (%d)", fatal.code))
			backoff = 10 * time.Minute
		} else {
			g.s.logf("gateway: %v", err)
			g.setStatus("waiting", errText(err))
		}
		g.s.st.mu.Lock()
		g.s.st.connected = false
		g.s.st.bump("")
		g.s.st.mu.Unlock()
		if fatal == nil && time.Since(started) > 5*time.Minute {
			backoff = 5 * time.Second
		}
		wait := backoff + time.Duration(rand.Int63n(int64(backoff/2)+1))
		// Only a tablet that comes back during the wait cuts it short, and never the
		// pause after a fatal close.
		wake := g.s.wake
		select {
		case <-wake:
		default:
		}
		if fatal != nil {
			wake = nil
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(wait):
		case <-wake:
		}
		if fatal == nil {
			backoff *= 2
			if backoff > 5*time.Minute {
				backoff = 5 * time.Minute
			}
		}
	}
}

func errText(err error) string {
	if err == nil {
		return ""
	}
	return "nincs kapcsolat a Discorddal (alszik a tablet?)"
}

type fatalClose struct {
	code int
	text string
}

func (f *fatalClose) Error() string { return fmt.Sprintf("close %d: %s", f.code, f.text) }

func (g *gateway) session(ctx context.Context, token string) error {
	g.mu.Lock()
	url := gatewayURL
	resuming := g.sessionID != "" && g.resumeURL != ""
	if resuming {
		url = g.resumeURL + "/?encoding=json&v=9"
	}
	g.mu.Unlock()

	ws, err := g.s.net.websocket(ctx, url)
	if err != nil {
		return err
	}
	ws.SetReadLimit(96 << 20)
	sctx, cancel := context.WithCancel(ctx)
	defer cancel()
	defer ws.Close()
	go func() { <-sctx.Done(); ws.Close() }()

	var wmu sync.Mutex
	send := func(op int, d any) error {
		wmu.Lock()
		defer wmu.Unlock()
		ws.SetWriteDeadline(time.Now().Add(20 * time.Second))
		return ws.WriteJSON(map[string]any{"op": op, "d": d})
	}

	acked := true
	var ackMu sync.Mutex
	heartbeat := func() error {
		g.mu.Lock()
		seq := g.seq
		g.mu.Unlock()
		var d any
		if seq > 0 {
			d = seq
		}
		return send(1, d)
	}

	for {
		ws.SetReadDeadline(time.Now().Add(3 * time.Minute))
		_, data, err := ws.ReadMessage()
		if err != nil {
			var ce *websocket.CloseError
			if errors.As(err, &ce) {
				switch ce.Code {
				case 4004, 4010, 4011, 4012, 4013, 4014:
					return &fatalClose{ce.Code, ce.Text}
				case 4007, 4009: // bad seq / session timed out: start fresh next time
					g.forgetSession()
				}
			}
			return err
		}
		var p gwPayload
		if err := json.Unmarshal(data, &p); err != nil {
			return err
		}
		if p.S != nil {
			g.mu.Lock()
			g.seq = *p.S
			g.mu.Unlock()
		}
		switch p.Op {
		case 10: // hello
			var h struct {
				Interval float64 `json:"heartbeat_interval"`
			}
			_ = json.Unmarshal(p.D, &h)
			if h.Interval < 1000 {
				h.Interval = 41250
			}
			go func() {
				first := time.Duration(rand.Float64() * h.Interval * float64(time.Millisecond))
				t := time.NewTimer(first)
				defer t.Stop()
				for {
					select {
					case <-sctx.Done():
						return
					case <-t.C:
					}
					ackMu.Lock()
					ok := acked
					acked = false
					ackMu.Unlock()
					if !ok { // zombie connection
						ws.Close()
						return
					}
					if heartbeat() != nil {
						return
					}
					t.Reset(time.Duration(h.Interval) * time.Millisecond)
				}
			}()
			if resuming {
				g.mu.Lock()
				sid, seq := g.sessionID, g.seq
				g.mu.Unlock()
				err = send(6, map[string]any{"token": token, "session_id": sid, "seq": seq})
			} else {
				err = send(2, g.identify(token))
			}
			if err != nil {
				return err
			}
		case 11:
			ackMu.Lock()
			acked = true
			ackMu.Unlock()
		case 1:
			if err := heartbeat(); err != nil {
				return err
			}
		case 7: // reconnect, resume
			return errors.New("reconnect requested")
		case 9: // invalid session
			var resumable bool
			_ = json.Unmarshal(p.D, &resumable)
			if !resumable {
				g.forgetSession()
			}
			time.Sleep(time.Duration(1+rand.Intn(4)) * time.Second)
			return errors.New("invalid session")
		case 0:
			g.dispatch(p.T, p.D)
		}
	}
}

func (g *gateway) forgetSession() {
	g.mu.Lock()
	g.sessionID, g.resumeURL, g.seq = "", "", 0
	g.mu.Unlock()
}

// Capabilities of the web client we use: deduped users (16), versioned read states (4),
// non-channel read states (128). Every format they enable is parsed in state.go.
const capabilities = 16 | 4 | 128

func (g *gateway) identify(token string) map[string]any {
	return map[string]any{
		"token":        token,
		"capabilities": capabilities,
		"properties":   g.s.net.props,
		"presence": map[string]any{
			"status": "unknown", "since": 0, "activities": []any{}, "afk": false,
		},
		"compress":     false,
		"client_state": map[string]any{"guild_versions": map[string]any{}},
	}
}

func (g *gateway) dispatch(t string, d json.RawMessage) {
	st := g.s.st
	switch t {
	case "READY":
		var r readyPayload
		if err := json.Unmarshal(d, &r); err != nil {
			g.s.logf("READY: %v", err)
			return
		}
		g.mu.Lock()
		g.sessionID, g.resumeURL = r.SessionID, r.ResumeGatewayURL
		g.mu.Unlock()
		if r.AuthToken != "" {
			_ = g.s.saveToken(r.AuthToken)
		}
		st.loadReady(&r)
		g.setStatus("ready", "")
		g.s.logf("READY: %d guilds, %d private channels", len(r.Guilds), len(r.PrivateChannels))
	case "RESUMED":
		st.mu.Lock()
		st.connected = true
		st.bump("")
		st.mu.Unlock()
		g.setStatus("ready", "")
	case "MESSAGE_CREATE":
		var m message
		if json.Unmarshal(d, &m) != nil {
			return
		}
		st.mu.Lock()
		st.users[m.Author.ID] = m.Author
		c := st.channels[m.ChannelID]
		if c == nil && m.GuildID == "" {
			c = &channel{ID: m.ChannelID, Type: 1, RecipientIDs: []string{m.Author.ID}}
			st.channels[c.ID] = c
			st.dms[c.ID] = true
		}
		if c != nil && snow(m.ID) > snow(c.LastMessageID) {
			c.LastMessageID = m.ID
		}
		if m.Author.ID == st.me.ID {
			e := st.read[m.ChannelID]
			e.ID, e.LastMessageID, e.MentionCount = m.ChannelID, m.ID, 0
			st.read[m.ChannelID] = e
		} else if c != nil && (st.dms[c.ID] || mentionsMe(&m, st.me.ID)) {
			e := st.read[m.ChannelID]
			e.ID = m.ChannelID
			e.MentionCount++
			st.read[m.ChannelID] = e
		}
		if cm := st.messages[m.ChannelID]; cm != nil {
			found := false
			for _, old := range cm.msgs {
				if old.ID == m.ID {
					found = true
				}
			}
			if !found {
				cm.msgs = append(cm.msgs, m)
				if len(cm.msgs) > 150 {
					cm.msgs = cm.msgs[len(cm.msgs)-150:]
					cm.hasMore = true
				}
			}
		}
		st.bump(m.ChannelID)
		st.mu.Unlock()
	case "MESSAGE_UPDATE":
		var m message
		if json.Unmarshal(d, &m) != nil {
			return
		}
		st.mu.Lock()
		if cm := st.messages[m.ChannelID]; cm != nil {
			for i := range cm.msgs {
				if cm.msgs[i].ID == m.ID && m.Author.ID != "" {
					cm.msgs[i] = m
					st.bump(m.ChannelID)
				}
			}
		}
		st.mu.Unlock()
	case "MESSAGE_DELETE":
		var m struct {
			ID        string `json:"id"`
			ChannelID string `json:"channel_id"`
		}
		if json.Unmarshal(d, &m) != nil {
			return
		}
		st.mu.Lock()
		if cm := st.messages[m.ChannelID]; cm != nil {
			for i := range cm.msgs {
				if cm.msgs[i].ID == m.ID {
					cm.msgs = append(cm.msgs[:i], cm.msgs[i+1:]...)
					st.bump(m.ChannelID)
					break
				}
			}
		}
		st.mu.Unlock()
	case "MESSAGE_ACK":
		var a struct {
			ChannelID    string `json:"channel_id"`
			MessageID    string `json:"message_id"`
			MentionCount int    `json:"mention_count"`
		}
		if json.Unmarshal(d, &a) != nil {
			return
		}
		st.mu.Lock()
		st.read[a.ChannelID] = readEntry{ID: a.ChannelID, LastMessageID: a.MessageID, MentionCount: a.MentionCount}
		st.bump("") // the lists change, the open channel's own view doesn't
		st.mu.Unlock()
	case "CHANNEL_CREATE", "CHANNEL_UPDATE":
		var c channel
		if json.Unmarshal(d, &c) != nil {
			return
		}
		st.mu.Lock()
		if c.GuildID == "" {
			st.addDM(&c)
		} else {
			st.channels[c.ID] = &c
			if g := st.guilds[c.GuildID]; g != nil {
				replaced := false
				for i := range g.Channels {
					if g.Channels[i].ID == c.ID {
						g.Channels[i] = c
						replaced = true
					}
				}
				if !replaced {
					g.Channels = append(g.Channels, c)
				}
			}
		}
		st.bump("")
		st.mu.Unlock()
	case "CHANNEL_DELETE":
		var c channel
		if json.Unmarshal(d, &c) != nil {
			return
		}
		st.mu.Lock()
		delete(st.channels, c.ID)
		delete(st.dms, c.ID)
		st.bump("")
		st.mu.Unlock()
	case "GUILD_CREATE":
		var gd guild
		if json.Unmarshal(d, &gd) != nil {
			return
		}
		st.mu.Lock()
		if gd.Name == "" && gd.Properties != nil {
			gd.Name = gd.Properties.Name
			gd.OwnerID = gd.Properties.OwnerID
		}
		if old := st.guilds[gd.ID]; old != nil {
			gd.myRoles = old.myRoles
		}
		for _, m := range gd.Members {
			if m.User != nil && m.User.ID == st.me.ID {
				gd.myRoles = m.Roles
			}
		}
		gd.Members = nil
		st.addGuild(&gd)
		st.bump("")
		st.mu.Unlock()
	case "GUILD_DELETE":
		var gd struct {
			ID          string `json:"id"`
			Unavailable bool   `json:"unavailable"`
		}
		if json.Unmarshal(d, &gd) != nil || gd.Unavailable {
			return
		}
		st.mu.Lock()
		delete(st.guilds, gd.ID)
		for i, id := range st.order {
			if id == gd.ID {
				st.order = append(st.order[:i], st.order[i+1:]...)
				break
			}
		}
		st.bump("")
		st.mu.Unlock()
	case "GUILD_MEMBER_UPDATE":
		var m struct {
			GuildID string   `json:"guild_id"`
			User    user     `json:"user"`
			Roles   []string `json:"roles"`
		}
		if json.Unmarshal(d, &m) != nil {
			return
		}
		st.mu.Lock()
		if g := st.guilds[m.GuildID]; g != nil && m.User.ID == st.me.ID {
			g.myRoles = m.Roles
			st.bump("")
		}
		st.mu.Unlock()
	}
}

func mentionsMe(m *message, me string) bool {
	for _, u := range m.Mentions {
		if u.ID == me {
			return true
		}
	}
	return false
}
