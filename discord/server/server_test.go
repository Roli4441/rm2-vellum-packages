package main

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"image"
	"image/color"
	"image/png"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gorilla/websocket"
)

// A fake Discord: remote-auth gateway, gateway and the few REST calls we make.
type fakeDiscord struct {
	t       *testing.T
	srv     *httptest.Server
	mu      sync.Mutex
	sent    []string
	acks    []string
	gwConns int
	push    chan string // dispatches to send on the open gateway
}

const fakeToken = "tok.en.123"

func newFake(t *testing.T) *fakeDiscord {
	f := &fakeDiscord{t: t, push: make(chan string, 10)}
	up := websocket.Upgrader{CheckOrigin: func(*http.Request) bool { return true }}
	mux := http.NewServeMux()
	mux.HandleFunc("/ra", func(w http.ResponseWriter, r *http.Request) {
		c, err := up.Upgrade(w, r, nil)
		if err != nil {
			return
		}
		defer c.Close()
		c.WriteJSON(map[string]any{"op": "hello", "heartbeat_interval": 41250, "timeout_ms": 120000})
		var init struct {
			Op  string `json:"op"`
			Key string `json:"encoded_public_key"`
		}
		c.ReadJSON(&init)
		der, _ := base64.StdEncoding.DecodeString(init.Key)
		pk, err := x509.ParsePKIXPublicKey(der)
		if err != nil {
			t.Errorf("bad public key: %v", err)
			return
		}
		pub := pk.(*rsa.PublicKey)
		enc := func(b []byte) string {
			out, _ := rsa.EncryptOAEP(sha256.New(), rand.Reader, pub, b, nil)
			return base64.StdEncoding.EncodeToString(out)
		}
		nonce := []byte("the-nonce")
		c.WriteJSON(map[string]any{"op": "nonce_proof", "encrypted_nonce": enc(nonce)})
		var proof map[string]string
		c.ReadJSON(&proof)
		sum := sha256.Sum256(nonce)
		if proof["proof"] != base64.RawURLEncoding.EncodeToString(sum[:]) {
			t.Errorf("bad proof %v", proof)
		}
		c.WriteJSON(map[string]any{"op": "pending_remote_init", "fingerprint": "FP123"})
		time.Sleep(100 * time.Millisecond)
		c.WriteJSON(map[string]any{"op": "pending_ticket", "encrypted_user_payload": enc([]byte("1:0:abc:roli"))})
		time.Sleep(100 * time.Millisecond)
		// The ticket's encrypted token is served by /api/users/@me/remote-auth/login.
		f.mu.Lock()
		raPub = pub
		f.mu.Unlock()
		c.WriteJSON(map[string]any{"op": "pending_login", "ticket": "TICKET"})
		time.Sleep(200 * time.Millisecond)
	})
	mux.HandleFunc("/api/users/@me/remote-auth/login", func(w http.ResponseWriter, r *http.Request) {
		f.mu.Lock()
		pub := raPub
		f.mu.Unlock()
		out, _ := rsa.EncryptOAEP(sha256.New(), rand.Reader, pub, []byte(fakeToken), nil)
		json.NewEncoder(w).Encode(map[string]any{"encrypted_token": base64.StdEncoding.EncodeToString(out)})
	})
	mux.HandleFunc("/gw/", func(w http.ResponseWriter, r *http.Request) {
		c, err := up.Upgrade(w, r, nil)
		if err != nil {
			return
		}
		defer c.Close()
		f.mu.Lock()
		f.gwConns++
		f.mu.Unlock()
		c.WriteJSON(map[string]any{"op": 10, "d": map[string]any{"heartbeat_interval": 41250}})
		var id struct {
			Op int `json:"op"`
			D  struct {
				Token string `json:"token"`
			} `json:"d"`
		}
		c.ReadJSON(&id)
		if id.Op != 2 || id.D.Token != fakeToken {
			c.WriteMessage(websocket.CloseMessage, websocket.FormatCloseMessage(4004, "Authentication failed."))
			return
		}
		c.WriteMessage(websocket.TextMessage, []byte(`{"op":0,"s":1,"t":"READY","d":`+readyJSON+`}`))
		go func() {
			for {
				if _, _, err := c.ReadMessage(); err != nil {
					return
				}
			}
		}()
		for d := range f.push {
			c.WriteMessage(websocket.TextMessage, []byte(d))
		}
	})
	mux.HandleFunc("/api/channels/", func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != fakeToken {
			w.WriteHeader(401)
			return
		}
		switch {
		case r.Method == "GET" && strings.HasSuffix(r.URL.Path, "/messages"):
			w.Write([]byte(`[
				{"id":"1100000000000000003","channel_id":"300","author":{"id":"2","username":"anna"},"content":"szia <@1>, nézd <#401>","timestamp":"2026-11-30T10:00:02Z",
				 "attachments":[{"id":"77","filename":"a.png","proxy_url":"https://media.discordapp.net/attachments/a.png?ex=1","content_type":"image/png","width":2000,"height":1000}]},
				{"id":"1100000000000000002","channel_id":"300","author":{"id":"1","username":"roli","global_name":"Roli"},"content":"helló","timestamp":"2026-11-30T10:00:01Z","attachments":[]}
			]`))
		case r.Method == "POST" && strings.HasSuffix(r.URL.Path, "/messages"):
			var b map[string]any
			json.NewDecoder(r.Body).Decode(&b)
			f.mu.Lock()
			f.sent = append(f.sent, b["content"].(string))
			f.mu.Unlock()
			w.Write([]byte(`{"id":"1100000000000000009","channel_id":"300","author":{"id":"1","username":"roli"},"content":"` + b["content"].(string) + `","timestamp":"2026-11-30T10:01:00Z"}`))
		case r.Method == "POST" && strings.HasSuffix(r.URL.Path, "/ack"):
			f.mu.Lock()
			f.acks = append(f.acks, r.URL.Path)
			f.mu.Unlock()
			w.Write([]byte(`{"token":null}`))
		default:
			w.WriteHeader(404)
		}
	})
	f.srv = httptest.NewServer(mux)
	host := strings.TrimPrefix(f.srv.URL, "http://")
	remoteAuth = "ws://" + host + "/ra"
	gatewayURL = "ws://" + host + "/gw/"
	apiBase = "http://" + host + "/api"
	return f
}

var raPub *rsa.PublicKey

// Modern READY shape: deduped users, guild properties, versioned read states, merged members.
const readyJSON = `{
 "session_id":"sess","resume_gateway_url":"",
 "user":{"id":"1","username":"roli","global_name":"Roli"},
 "users":[{"id":"2","username":"anna","global_name":"Anna"},{"id":"3","username":"bela"}],
 "private_channels":[
   {"id":"300","type":1,"recipient_ids":["2"],"last_message_id":"1100000000000000003"},
   {"id":"301","type":3,"name":"","recipient_ids":["2","3"],"last_message_id":"1000000000000000001"}
 ],
 "guilds":[{"id":"400","properties":{"name":"Suli","owner_id":"9"},
   "roles":[{"id":"400","permissions":"68608"},{"id":"500","permissions":"0"}],
   "channels":[
     {"id":"399","type":4,"name":"Szöveges","position":0},
     {"id":"401","type":0,"name":"altalanos","position":1,"parent_id":"399","last_message_id":"1200000000000000000"},
     {"id":"402","type":0,"name":"titkos","position":2,"parent_id":"399","permission_overwrites":[{"id":"400","type":0,"allow":"0","deny":"1024"}]},
     {"id":"403","type":2,"name":"hang","position":3}
   ]}],
 "merged_members":[[{"user_id":"1","roles":["500"]}]],
 "read_state":{"version":1,"partial":false,"entries":[
   {"id":"300","last_message_id":"1100000000000000002","mention_count":1},
   {"id":"401","last_message_id":"1100000000000000000","mention_count":0},
   {"id":"999","read_state_type":2,"last_message_id":0}
 ]}
}`

func testServer(t *testing.T) *server {
	dir := t.TempDir()
	n, err := newNetClient("127.0.0.1:1", 1)
	if err != nil {
		t.Fatal(err)
	}
	// Direct dialing for the fake; production always goes through SOCKS.
	d := &net.Dialer{}
	n.dial = d.DialContext
	n.http = &http.Client{Timeout: 10 * time.Second}
	im, _ := newImages(dir+"/img", n)
	return &server{secret: strings.Repeat("s", 24), dir: dir, net: n, st: newState(), img: im, wake: make(chan struct{}, 1)}
}

func call(t *testing.T, s *server, method, path, body string) map[string]any {
	t.Helper()
	req := httptest.NewRequest(method, "/"+s.secret+path, strings.NewReader(body))
	rec := httptest.NewRecorder()
	s.ServeHTTP(rec, req)
	var out map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatalf("%s %s: %d %q", method, path, rec.Code, rec.Body.String())
	}
	if rec.Code != 200 {
		t.Fatalf("%s %s: %d %v", method, path, rec.Code, out)
	}
	return out
}

func waitFor(t *testing.T, what string, cond func() bool) {
	t.Helper()
	for i := 0; i < 100; i++ {
		if cond() {
			return
		}
		time.Sleep(50 * time.Millisecond)
	}
	t.Fatalf("timeout waiting for %s", what)
}

func TestEndToEnd(t *testing.T) {
	f := newFake(t)
	defer f.srv.Close()
	defer close(f.push)
	s := testServer(t)

	// Wrong secret: nothing.
	rec := httptest.NewRecorder()
	s.ServeHTTP(rec, httptest.NewRequest("GET", "/wrong/status", nil))
	if rec.Code != 404 {
		t.Fatalf("wrong secret answered %d", rec.Code)
	}

	if st := call(t, s, "GET", "/status", ""); st["state"] != "logged_out" {
		t.Fatalf("state %v", st)
	}
	call(t, s, "POST", "/login/start", "")
	waitFor(t, "QR", func() bool { return s.login.snapshot()["hasQR"] == true || s.login.snapshot()["stage"] == "confirm" })
	rec = httptest.NewRecorder()
	s.ServeHTTP(rec, httptest.NewRequest("GET", "/"+s.secret+"/login/qr.png", nil))
	if rec.Code == 200 && !bytes.HasPrefix(rec.Body.Bytes(), []byte("\x89PNG")) {
		t.Fatal("qr is not a png")
	}
	waitFor(t, "ready", func() bool {
		st := call(t, s, "GET", "/status", "")
		return st["state"] == "ready"
	})
	if s.login.snapshot()["user"] != "roli" {
		t.Errorf("login user %v", s.login.snapshot())
	}

	home := call(t, s, "GET", "/home", "")
	dms := home["dms"].([]any)
	if len(dms) != 2 || dms[0].(map[string]any)["name"] != "Anna" || dms[0].(map[string]any)["unread"] != true {
		t.Fatalf("dms %v", dms)
	}
	if dms[1].(map[string]any)["name"] != "Anna, bela" || dms[1].(map[string]any)["unread"] != true {
		t.Fatalf("group dm %v", dms[1])
	}
	g := home["guilds"].([]any)[0].(map[string]any)
	if g["name"] != "Suli" || g["unread"] != true {
		t.Fatalf("guild %v", g)
	}
	gv := call(t, s, "GET", "/guild/400", "")
	chans := gv["channels"].([]any)
	if len(chans) != 1 || chans[0].(map[string]any)["name"] != "altalanos" || chans[0].(map[string]any)["category"] != "Szöveges" {
		t.Fatalf("channels (titkos hidden, voice skipped) %v", chans)
	}

	ch := call(t, s, "GET", "/channel/300", "")
	msgs := ch["messages"].([]any)
	if len(msgs) != 2 || msgs[0].(map[string]any)["text"] != "helló" || msgs[0].(map[string]any)["me"] != true {
		t.Fatalf("messages %v", msgs)
	}
	m1 := msgs[1].(map[string]any)
	if m1["text"] != "szia @Roli, nézd #altalanos" {
		t.Errorf("text %q", m1["text"])
	}
	img := m1["images"].([]any)[0].(map[string]any)
	if img["key"] != "a77" || img["w"].(float64) != 1000 || img["h"].(float64) != 500 {
		t.Errorf("image %v", img)
	}
	if got := sourceURL(s.img.srcs["a77"]); got != "https://media.discordapp.net/attachments/a.png?ex=1&width=1000&height=500" {
		t.Errorf("source url %s", got)
	}

	call(t, s, "POST", "/channel/300/ack", "")
	call(t, s, "POST", "/channel/300/send", `{"text":"szia Anna"}`)
	f.mu.Lock()
	if len(f.sent) != 1 || f.sent[0] != "szia Anna" || len(f.acks) != 1 || !strings.Contains(f.acks[0], "/1100000000000000003/ack") {
		t.Errorf("sent %v acks %v", f.sent, f.acks)
	}
	f.mu.Unlock()

	// A new message over the gateway lands in the open channel and in the list.
	rev := call(t, s, "GET", "/channel/300", "")["rev"].(float64)
	f.push <- `{"op":0,"s":2,"t":"MESSAGE_CREATE","d":{"id":"1100000000000000010","channel_id":"300","author":{"id":"2","username":"anna","global_name":"Anna"},"content":"<:pog:123> <t:1796040000:R>","timestamp":"2026-11-30T10:02:00Z","sticker_items":[{"id":"55","name":"cica","format_type":1}]}}`
	waitFor(t, "new message", func() bool {
		return call(t, s, "GET", "/channel/300", "")["rev"].(float64) > rev
	})
	ch = call(t, s, "GET", "/channel/300", "")
	msgs = ch["messages"].([]any)
	last := msgs[len(msgs)-1].(map[string]any)
	if !strings.HasPrefix(last["text"].(string), ":pog: 2026.") || last["images"].([]any)[0].(map[string]any)["key"] != "s55" {
		t.Errorf("last %v", last)
	}
	if call(t, s, "GET", "/home", "")["dms"].([]any)[0].(map[string]any)["unread"] != true {
		t.Error("new message should be unread")
	}

	call(t, s, "POST", "/logout", "")
	if st := call(t, s, "GET", "/status", ""); st["state"] != "logged_out" {
		t.Fatalf("after logout %v", st)
	}
}

func TestShrinkGrey(t *testing.T) {
	src := image.NewNRGBA(image.Rect(0, 0, 3000, 1500))
	for y := 0; y < 1500; y++ {
		for x := 0; x < 3000; x++ {
			src.Set(x, y, color.NRGBA{255, 0, 0, uint8(x % 256)})
		}
	}
	var buf bytes.Buffer
	png.Encode(&buf, src)
	out, err := shrinkGrey(buf.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	img, _, err := image.Decode(bytes.NewReader(out))
	if err != nil {
		t.Fatal(err)
	}
	if b := img.Bounds(); b.Dx() != 1000 || b.Dy() != 500 {
		t.Fatalf("size %v", b)
	}
	if _, ok := img.(*image.Gray); !ok {
		t.Fatalf("not grey: %T", img)
	}
	// Fully transparent pixels become white, not black.
	if c := color.GrayModel.Convert(img.At(0, 0)).(color.Gray); c.Y < 240 {
		t.Errorf("transparent corner is %d", c.Y)
	}
}

func TestTokenRejected(t *testing.T) {
	f := newFake(t)
	defer f.srv.Close()
	defer close(f.push)
	s := testServer(t)
	s.setToken("wrong")
	waitFor(t, "logout", func() bool { return s.currentToken() == "" })
	_ = context.Background()
}

func TestGuards(t *testing.T) {
	for in, want := range map[string]bool{"123": true, "": false, "1&limit=100": false, "12?x": false} {
		if isID(in) != want {
			t.Errorf("isID(%q) = %v", in, !want)
		}
	}
	for in, want := range map[string]bool{
		"https://media.discordapp.net/a.png":         true,
		"https://cdn.discordapp.com/a.png":           true,
		"http://media.discordapp.net/a.png":          false,
		"https://192.168.1.1/a.png":                  false,
		"https://evildiscordapp.net/a.png":           false,
		"https://media.discordapp.net.evil.hu/a.png": false,
	} {
		if discordHost(in) != want {
			t.Errorf("discordHost(%q) = %v", in, !want)
		}
	}
	if got := truncate("árvíztűrő", 4); got != "árví…" {
		t.Errorf("truncate = %q", got)
	}
	// A header that claims a huge picture is refused before decoding.
	huge := append([]byte("GIF89a"), 0x30, 0x75, 0x30, 0x75, 0, 0, 0)
	if _, err := shrinkGrey(huge); err == nil || err.Error() != "túl nagy kép" {
		t.Errorf("huge picture: %v", err)
	}
}
