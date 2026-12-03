package main

import (
	"context"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	qrcode "github.com/skip2/go-qrcode"
)

// rm-discord: a Discord feed for the reMarkable Discord app. It runs on the VM, keeps one
// gateway connection like a browser tab, and serves JSON + grey pictures to the tablet at
// /<DISCORD_SECRET>/... (Caddy: handle_path /discord/*). All Discord traffic goes through the
// SOCKS5 proxy in DISCORD_PROXY, which is the tablet's tunnel.

type server struct {
	secret string
	dir    string
	net    *netClient
	st     *state
	img    *images
	login  loginState
	wake   chan struct{}
	seen   atomic.Int64 // when the tablet last asked for anything, unix nanoseconds

	mu     sync.Mutex
	token  string
	gw     *gateway
	cancel context.CancelFunc
}

func (s *server) logf(format string, args ...any) { log.Printf(format, args...) }

func (s *server) tokenPath() string { return filepath.Join(s.dir, "token") }

func (s *server) saveToken(tok string) error {
	s.mu.Lock()
	s.token = tok
	s.mu.Unlock()
	return os.WriteFile(s.tokenPath(), []byte(tok), 0o600)
}

func (s *server) setToken(tok string) error {
	if err := s.saveToken(tok); err != nil {
		return err
	}
	s.connect()
	return nil
}

// connect (re)starts the gateway with the saved token.
func (s *server) connect() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.cancel != nil {
		s.cancel()
	}
	if s.token == "" {
		s.gw, s.cancel = nil, nil
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	gw := &gateway{s: s, status: "connecting"}
	s.gw, s.cancel = gw, cancel
	go gw.run(ctx, s.token)
}

// tokenRejected: Discord says the token is no longer valid (logged out elsewhere, password
// change). Forget it; the tablet shows the QR login again.
func (s *server) tokenRejected() {
	s.logf("token rejected by Discord, logging out locally")
	s.mu.Lock()
	s.token = ""
	s.gw = nil
	s.mu.Unlock()
	_ = os.Remove(s.tokenPath())
	s.st.mu.Lock()
	s.st.reset()
	s.st.mu.Unlock()
}

func (s *server) currentToken() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.token
}

// ---- HTTP ----

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

func fail(w http.ResponseWriter, code int, msg string) {
	writeJSON(w, code, map[string]any{"error": msg})
}

func (s *server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	parts := strings.Split(strings.Trim(r.URL.Path, "/"), "/")
	if len(parts) < 2 || len(s.secret) < 24 || subtle.ConstantTimeCompare([]byte(parts[0]), []byte(s.secret)) != 1 {
		http.NotFound(w, r)
		return
	}
	parts = parts[1:]
	route := r.Method + " " + parts[0]
	if len(parts) > 1 {
		route += "/*"
	}
	// The first request after a quiet minute means the tablet just woke up: a waiting
	// gateway can try now. Steady polling doesn't count, or it would undo the backoff.
	now := time.Now().UnixNano()
	if now-s.seen.Swap(now) > int64(time.Minute) {
		select {
		case s.wake <- struct{}{}:
		default:
		}
	}
	if len(parts) > 1 && (parts[0] == "guild" || parts[0] == "channel") && !isID(parts[1]) {
		http.NotFound(w, r)
		return
	}
	switch route {
	case "GET status":
		s.handleStatus(w)
	case "POST login/*":
		if len(parts) == 2 && parts[1] == "start" {
			if err := s.startLogin(); err != nil {
				fail(w, 429, err.Error())
				return
			}
			s.handleStatus(w)
		} else if len(parts) == 2 && parts[1] == "cancel" {
			s.cancelLogin()
			s.handleStatus(w)
		} else {
			http.NotFound(w, r)
		}
	case "GET login/*":
		s.handleQR(w)
	case "POST logout":
		s.handleLogout(w, r)
	case "GET home":
		if _, ok := s.requireToken(w); !ok {
			return
		}
		s.st.mu.Lock()
		v := s.st.homeView()
		s.st.mu.Unlock()
		writeJSON(w, 200, v)
	case "GET guild/*":
		if _, ok := s.requireToken(w); !ok {
			return
		}
		s.st.mu.Lock()
		v, ok := s.st.guildView(parts[1])
		s.st.mu.Unlock()
		if !ok {
			fail(w, 404, "nincs ilyen szerver")
			return
		}
		writeJSON(w, 200, v)
	case "GET channel/*":
		s.handleChannel(w, r, parts[1])
	case "POST channel/*":
		if len(parts) == 3 && parts[2] == "send" {
			s.handleSend(w, r, parts[1])
		} else if len(parts) == 3 && parts[2] == "ack" {
			s.handleAck(w, r, parts[1])
		} else {
			http.NotFound(w, r)
		}
	case "GET img/*":
		key := strings.TrimSuffix(parts[1], ".jpg")
		ctx, cancel := context.WithTimeout(r.Context(), 60*time.Second)
		defer cancel()
		data, err := s.img.get(ctx, key)
		if err != nil {
			if errors.Is(err, os.ErrNotExist) {
				http.NotFound(w, r)
			} else {
				http.Error(w, err.Error(), 502)
			}
			return
		}
		w.Header().Set("Content-Type", "image/jpeg")
		w.Header().Set("Cache-Control", "private, max-age=2592000")
		_, _ = w.Write(data)
	default:
		http.NotFound(w, r)
	}
}

func (s *server) handleStatus(w http.ResponseWriter) {
	out := map[string]any{"login": s.login.snapshot()}
	s.mu.Lock()
	gw, tok := s.gw, s.token
	s.mu.Unlock()
	switch {
	case tok == "":
		out["state"] = "logged_out"
	case gw == nil:
		out["state"] = "connecting"
	default:
		status, err := gw.snapshot()
		out["state"], out["error"] = status, err
	}
	s.st.mu.Lock()
	out["me"] = s.st.me.name()
	out["rev"] = s.st.rev
	s.st.mu.Unlock()
	writeJSON(w, 200, out)
}

func (s *server) handleQR(w http.ResponseWriter) {
	s.login.mu.Lock()
	u := s.login.QRURL
	s.login.mu.Unlock()
	if u == "" {
		fail(w, 404, "nincs QR-kód")
		return
	}
	png, err := qrcode.Encode(u, qrcode.Medium, 720)
	if err != nil {
		fail(w, 500, err.Error())
		return
	}
	w.Header().Set("Content-Type", "image/png")
	w.Header().Set("Cache-Control", "no-store")
	_, _ = w.Write(png)
}

func (s *server) handleLogout(w http.ResponseWriter, r *http.Request) {
	tok := s.currentToken()
	if tok != "" {
		ctx, cancel := context.WithTimeout(r.Context(), 20*time.Second)
		// Like the web client's "Log out": the token stops working at Discord too.
		err := s.net.api(ctx, "POST", "/auth/logout", tok, map[string]any{"provider": nil, "voip_provider": nil}, nil)
		cancel()
		if err != nil {
			s.logf("logout at Discord: %v (forgetting the token anyway)", err)
		}
	}
	s.mu.Lock()
	if s.cancel != nil {
		s.cancel()
	}
	s.token, s.gw, s.cancel = "", nil, nil
	s.mu.Unlock()
	_ = os.Remove(s.tokenPath())
	s.img.clear()
	s.st.mu.Lock()
	s.st.reset()
	s.st.mu.Unlock()
	s.handleStatus(w)
}

func (s *server) requireToken(w http.ResponseWriter) (string, bool) {
	tok := s.currentToken()
	if tok == "" {
		fail(w, 401, "nem vagy bejelentkezve")
		return "", false
	}
	return tok, true
}

// isID: Discord ids are numbers; anything else must not reach an API path.
func isID(s string) bool {
	if s == "" || len(s) > 24 {
		return false
	}
	for _, c := range s {
		if c < '0' || c > '9' {
			return false
		}
	}
	return true
}

// handleChannel returns the last messages of a channel, oldest first. The first open (or
// ?reload=1) loads 50 from the REST API; after that the gateway keeps them current.
// ?before=<id> loads older ones.
func (s *server) handleChannel(w http.ResponseWriter, r *http.Request, id string) {
	tok, ok := s.requireToken(w)
	if !ok {
		return
	}
	q := r.URL.Query()
	before := q.Get("before")
	if before != "" && !isID(before) {
		fail(w, 400, "hibás kérés")
		return
	}
	s.st.mu.Lock()
	c := s.st.channels[id]
	cm := s.st.messages[id]
	s.st.mu.Unlock()
	if c == nil {
		fail(w, 404, "nincs ilyen csatorna")
		return
	}
	need := cm == nil || q.Get("reload") == "1" || before != ""
	if need {
		path := fmt.Sprintf("/channels/%s/messages?limit=50", id)
		if before != "" {
			path += "&before=" + before
		}
		var msgs []message
		ctx, cancel := context.WithTimeout(r.Context(), 40*time.Second)
		err := s.net.api(ctx, "GET", path, tok, nil, &msgs)
		cancel()
		if err != nil {
			fail(w, 502, err.Error())
			return
		}
		// API order is newest first.
		for i, j := 0, len(msgs)-1; i < j; i, j = i+1, j-1 {
			msgs[i], msgs[j] = msgs[j], msgs[i]
		}
		s.st.mu.Lock()
		cm = s.st.messages[id]
		if cm == nil || before == "" {
			cm = &chanMessages{msgs: msgs, hasMore: len(msgs) == 50}
		} else {
			cm.msgs = append(msgs, cm.msgs...)
			// Past 400 the older ones are no longer offered; the newest always stay.
			cm.hasMore = len(msgs) == 50 && len(cm.msgs) < 400
		}
		cm.loaded = time.Now()
		s.st.messages[id] = cm
		for _, m := range msgs {
			s.st.users[m.Author.ID] = m.Author
		}
		s.st.bump(id)
		s.st.mu.Unlock()
	}

	s.st.mu.Lock()
	defer s.st.mu.Unlock()
	out := []map[string]any{}
	for i := range cm.msgs {
		out = append(out, s.messageView(&cm.msgs[i]))
	}
	canSend := true
	if c.GuildID != "" {
		canSend = s.st.perms(c)&permSend != 0
	}
	writeJSON(w, 200, map[string]any{
		"id": c.ID, "title": s.st.channelTitle(c), "messages": out, "hasMore": cm.hasMore,
		"rev": s.st.chanRev[id], "canSend": canSend, "dm": s.st.dms[id],
	})
}

var (
	reUser    = regexp.MustCompile(`<@!?(\d+)>`)
	reRole    = regexp.MustCompile(`<@&(\d+)>`)
	reChannel = regexp.MustCompile(`<#(\d+)>`)
	reEmoji   = regexp.MustCompile(`<a?(:\w+:)\d+>`)
	reTime    = regexp.MustCompile(`<t:(-?\d+)(?::\w)?>`)
)

// plainContent turns Discord's markup for mentions, emoji and times into readable text.
func (s *server) plainContent(m *message) string {
	t := m.Content
	names := map[string]string{}
	for _, u := range m.Mentions {
		names[u.ID] = u.name()
	}
	t = reUser.ReplaceAllStringFunc(t, func(x string) string {
		id := reUser.FindStringSubmatch(x)[1]
		if n, ok := names[id]; ok {
			return "@" + n
		}
		if u, ok := s.st.users[id]; ok {
			return "@" + u.name()
		}
		return "@valaki"
	})
	t = reRole.ReplaceAllString(t, "@szerep")
	t = reChannel.ReplaceAllStringFunc(t, func(x string) string {
		id := reChannel.FindStringSubmatch(x)[1]
		if c, ok := s.st.channels[id]; ok && c.Name != "" {
			return "#" + c.Name
		}
		return "#csatorna"
	})
	t = reEmoji.ReplaceAllString(t, "$1")
	t = reTime.ReplaceAllStringFunc(t, func(x string) string {
		n, _ := strconv.ParseInt(reTime.FindStringSubmatch(x)[1], 10, 64)
		return time.Unix(n, 0).In(budapest).Format("2006.01.02. 15:04")
	})
	return t
}

var budapest = func() *time.Location {
	if l, err := time.LoadLocation("Europe/Budapest"); err == nil {
		return l
	}
	return time.FixedZone("CET", 3600)
}()

// System messages (joins, pins, calls) as one short Hungarian line.
var systemText = map[int]string{
	1: "hozzáadott valakit", 2: "eltávolított valakit", 3: "hívást indított",
	4: "átnevezte a csatornát", 5: "megváltoztatta a csoport képét", 6: "kitűzött egy üzenetet",
	7: "csatlakozott a szerverhez", 8: "boostolta a szervert",
}

func (s *server) messageView(m *message) map[string]any {
	ts, _ := time.Parse(time.RFC3339Nano, m.Timestamp)
	v := map[string]any{
		"id":     m.ID,
		"author": m.Author.name(),
		"me":     m.Author.ID == s.st.me.ID,
		"time":   ts.Unix(),
		"text":   s.plainContent(m),
		"edited": m.Edited != nil,
	}
	if txt, ok := systemText[m.Type]; ok {
		v["system"] = m.Author.name() + " " + txt
	}
	if m.Referenced != nil {
		v["reply"] = map[string]any{"author": m.Referenced.Author.name(), "text": truncate(s.plainContent(m.Referenced), 140)}
	}
	imgs := []map[string]any{}
	files := []string{}
	for _, a := range m.Attachments {
		isImg := strings.HasPrefix(a.ContentType, "image/") || (a.Width > 0 && !strings.HasPrefix(a.ContentType, "video/"))
		if isImg {
			src := a.ProxyURL
			if src == "" {
				src = a.URL
			}
			w, h := fitted(a.Width, a.Height)
			key := s.img.register("a"+a.ID, imgSrc{URL: src, W: a.Width, H: a.Height})
			imgs = append(imgs, map[string]any{"key": key, "w": w, "h": h})
		} else {
			files = append(files, a.Filename)
		}
	}
	for i, e := range m.Embeds {
		var src string
		var w, h int
		if e.Image != nil {
			src, w, h = firstNonEmpty(e.Image.ProxyURL, e.Image.URL), e.Image.Width, e.Image.Height
		} else if e.Thumbnail != nil && (e.Type == "image" || e.Type == "gifv") {
			src, w, h = firstNonEmpty(e.Thumbnail.ProxyURL, e.Thumbnail.URL), e.Thumbnail.Width, e.Thumbnail.Height
		}
		if src != "" {
			fw, fh := fitted(w, h)
			key := s.img.register(fmt.Sprintf("e%s_%d", m.ID, i), imgSrc{URL: src, W: w, H: h})
			imgs = append(imgs, map[string]any{"key": key, "w": fw, "h": fh})
			if e.Type == "image" || e.Type == "gifv" {
				continue // the link is already in the text
			}
		}
		if e.Title != "" || e.Description != "" {
			if _, ok := v["embeds"]; !ok {
				v["embeds"] = []map[string]any{}
			}
			v["embeds"] = append(v["embeds"].([]map[string]any), map[string]any{
				"title": e.Title, "text": truncate(e.Description, 400)})
		}
	}
	for _, st := range m.Stickers {
		if st.FormatType == 3 { // Lottie animation: no picture to show
			files = append(files, "matrica: "+st.Name)
			continue
		}
		ext := "png"
		if st.FormatType == 4 {
			ext = "gif"
		}
		key := s.img.register("s"+st.ID, imgSrc{URL: fmt.Sprintf("https://media.discordapp.net/stickers/%s.%s?size=320", st.ID, ext), Sticker: true})
		imgs = append(imgs, map[string]any{"key": key, "w": 320, "h": 320, "sticker": true})
	}
	v["images"] = imgs
	v["files"] = files
	return v
}

func firstNonEmpty(a ...string) string {
	for _, x := range a {
		if x != "" {
			return x
		}
	}
	return ""
}

func nonce() string {
	return strconv.FormatUint(uint64(time.Now().UnixMilli()-1420070400000)<<22, 10)
}

func (s *server) handleSend(w http.ResponseWriter, r *http.Request, id string) {
	tok, ok := s.requireToken(w)
	if !ok {
		return
	}
	var body struct {
		Text string `json:"text"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 16<<10)).Decode(&body); err != nil || strings.TrimSpace(body.Text) == "" {
		fail(w, 400, "üres üzenet")
		return
	}
	if len([]rune(body.Text)) > 2000 {
		fail(w, 400, "túl hosszú üzenet (max. 2000 karakter)")
		return
	}
	var m message
	ctx, cancel := context.WithTimeout(r.Context(), 40*time.Second)
	defer cancel()
	err := s.net.api(ctx, "POST", "/channels/"+id+"/messages", tok,
		map[string]any{"content": body.Text, "nonce": nonce(), "tts": false, "flags": 0}, &m)
	if err != nil {
		fail(w, 502, err.Error())
		return
	}
	s.st.mu.Lock()
	if cm := s.st.messages[id]; cm != nil {
		found := false
		for _, old := range cm.msgs {
			if old.ID == m.ID {
				found = true
			}
		}
		if !found {
			cm.msgs = append(cm.msgs, m)
		}
	}
	if c := s.st.channels[id]; c != nil && snow(m.ID) > snow(c.LastMessageID) {
		c.LastMessageID = m.ID
	}
	s.st.read[id] = readEntry{ID: id, LastMessageID: m.ID}
	s.st.bump(id)
	s.st.mu.Unlock()
	writeJSON(w, 200, map[string]any{"ok": true})
}

// handleAck marks the channel read up to its last message, like looking at it in the app.
func (s *server) handleAck(w http.ResponseWriter, r *http.Request, id string) {
	tok, ok := s.requireToken(w)
	if !ok {
		return
	}
	s.st.mu.Lock()
	c := s.st.channels[id]
	var last string
	if c != nil {
		last = c.LastMessageID
	}
	already := c == nil || last == "" || (s.st.read[id].last() == last && s.st.read[id].MentionCount == 0)
	s.st.mu.Unlock()
	if already {
		writeJSON(w, 200, map[string]any{"ok": true})
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
	defer cancel()
	err := s.net.api(ctx, "POST", "/channels/"+id+"/messages/"+last+"/ack", tok, map[string]any{"token": nil}, nil)
	if err != nil {
		fail(w, 502, err.Error())
		return
	}
	s.st.mu.Lock()
	s.st.read[id] = readEntry{ID: id, LastMessageID: last}
	s.st.bump("")
	s.st.mu.Unlock()
	writeJSON(w, 200, map[string]any{"ok": true})
}

func main() {
	secret := os.Getenv("DISCORD_SECRET")
	if len(secret) < 24 {
		log.Fatal("DISCORD_SECRET must be at least 24 characters")
	}
	addr := envOr("DISCORD_LISTEN", "127.0.0.1:8791")
	dir := envOr("STATE_DIRECTORY", "/var/lib/rm-discord")
	build, _ := strconv.Atoi(envOr("DISCORD_BUILD", "355624"))
	n, err := newNetClient(envOr("DISCORD_PROXY", "127.0.0.1:1080"), build)
	if err != nil {
		log.Fatal(err)
	}
	im, err := newImages(filepath.Join(dir, "img"), n)
	if err != nil {
		log.Fatal(err)
	}
	s := &server{secret: secret, dir: dir, net: n, st: newState(), img: im, wake: make(chan struct{}, 1)}
	if tok, err := os.ReadFile(s.tokenPath()); err == nil && len(tok) > 0 {
		s.token = strings.TrimSpace(string(tok))
		s.connect()
	}
	log.Printf("rm-discord on %s, proxy %s", addr, envOr("DISCORD_PROXY", "127.0.0.1:1080"))
	srv := &http.Server{Addr: addr, Handler: s, ReadHeaderTimeout: 10 * time.Second}
	log.Fatal(srv.ListenAndServe())
}

func envOr(k, def string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return def
}
