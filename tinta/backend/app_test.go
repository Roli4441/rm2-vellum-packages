package main

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"html"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

type recorder struct {
	mu     sync.Mutex
	states []stateMessage
}

func (r *recorder) sink(_ uint32, contents string) error {
	var state stateMessage
	if err := json.Unmarshal([]byte(contents), &state); err != nil {
		return err
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	r.states = append(r.states, state)
	return nil
}

func (r *recorder) last(t *testing.T) stateMessage {
	t.Helper()
	if len(r.states) == 0 {
		t.Fatal("no state published")
	}
	return r.states[len(r.states)-1]
}

var revoked atomic.Value

func fakeJWT(role string) string {
	claims, _ := json.Marshal(map[string]string{"role": role, "kreta:institute_code": "teszt"})
	return "e30." + base64.RawURLEncoding.EncodeToString(claims) + ".kamu"
}

var studentAccess = fakeJWT("Tanulo")

// fakeKreta is the IdentityServer login (form, cookies, PKCE) and the API. The
// refresh token rotates on every use, like IdentityServer may.
func fakeKreta(t *testing.T, failing *bool) *httptest.Server {
	t.Helper()
	loginPage := func(w http.ResponseWriter, returnURL string) {
		http.SetCookie(w, &http.Cookie{Name: "af", Value: "af-1", Path: "/"})
		fmt.Fprintf(w, `<form method="post"><input type="hidden" value="%s" name="ReturnUrl">`+
			`<input name="__RequestVerificationToken" type="hidden" value="af-1"></form>`, html.EscapeString(returnURL))
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/connect/authorize":
			back := "/connect/authorize/callback?" + r.URL.RawQuery
			http.Redirect(w, r, "/Account/Login?ReturnUrl="+url.QueryEscape(back), http.StatusFound)
		case r.URL.Path == "/Account/Login" && r.Method == http.MethodGet:
			loginPage(w, r.URL.Query().Get("ReturnUrl"))
		case r.URL.Path == "/Account/Login":
			_ = r.ParseForm()
			form := r.PostForm
			af, _ := r.Cookie("af")
			if af == nil || af.Value != form.Get("__RequestVerificationToken") || form.Get("InstituteCode") != "teszt" ||
				form.Get("Password") != "jelszo" {
				loginPage(w, form.Get("ReturnUrl"))
				return
			}
			http.SetCookie(w, &http.Cookie{Name: "user", Value: form.Get("UserName"), Path: "/"})
			http.Redirect(w, r, form.Get("ReturnUrl"), http.StatusFound)
		case r.URL.Path == "/connect/authorize/callback":
			user, _ := r.Cookie("user")
			if user == nil {
				http.Redirect(w, r, "/Account/Login", http.StatusFound)
				return
			}
			query := r.URL.Query()
			// The code carries the user and the challenge, so /connect/token can check both.
			code := user.Value + "." + query.Get("code_challenge")
			http.Redirect(w, r, query.Get("redirect_uri")+"?code="+url.QueryEscape(code)+"&state="+url.QueryEscape(query.Get("state")), http.StatusFound)
		case r.URL.Path == "/connect/revocation":
			_ = r.ParseForm()
			revoked.Store(r.PostForm.Get("token"))
		case r.URL.Path == "/connect/token":
			_ = r.ParseForm()
			form := r.PostForm
			role := "Tanulo"
			if form.Get("grant_type") == "authorization_code" {
				user, challenge, _ := strings.Cut(form.Get("code"), ".")
				sum := sha256.Sum256([]byte(form.Get("code_verifier")))
				if base64.RawURLEncoding.EncodeToString(sum[:]) != challenge || form.Get("redirect_uri") != redirectURI {
					w.WriteHeader(http.StatusBadRequest)
					return
				}
				if user == "tanar" {
					role = "Tanar"
				}
			} else if form.Get("refresh_token") == "dead" {
				w.WriteHeader(http.StatusBadRequest)
				return
			}
			fmt.Fprintf(w, `{"access_token":%q,"refresh_token":"rotated","expires_in":1800}`, fakeJWT(role))
		case *failing:
			w.WriteHeader(http.StatusInternalServerError)
		case r.Header.Get("Authorization") != "Bearer "+studentAccess:
			w.WriteHeader(http.StatusUnauthorized)
		case strings.HasSuffix(r.URL.Path, "TanuloAdatlap"):
			_, _ = w.Write([]byte(`{"Nev":"Kamu Diák","IntezmenyNev":"Kamu Gimi"}`))
		case strings.HasSuffix(r.URL.Path, "OrarendElemek"):
			// One lesson on the first day of whichever week is asked for.
			fmt.Fprintf(w, `[{"KezdetIdopont":"%sT09:00:00Z","Oraszam":1,"Tantargy":{"Nev":"Kamu óra"}}]`, r.URL.Query().Get("datumTol"))
		default:
			_, _ = w.Write([]byte(`[]`))
		}
	}))
	t.Cleanup(server.Close)
	return server
}

func newApp(t *testing.T, server *httptest.Server, refresh string) (*app, *recorder) {
	t.Helper()
	rec := &recorder{}
	st := store{dir: filepath.Join(t.TempDir(), "data")}
	a := &app{store: st, sink: rec.sink, now: func() time.Time { return at(t, "2026-11-04T10:00:00Z") }}
	if server != nil {
		if err := st.setFakeHost(server.URL); err != nil {
			t.Fatal(err)
		}
	}
	if refresh != "" {
		acc := &account{InstituteCode: "teszt", BaseURL: server.URL, TokenURL: server.URL + "/connect/token", RefreshToken: refresh}
		if err := st.saveAccount(acc); err != nil {
			t.Fatal(err)
		}
	}
	return a, rec
}

func TestSyncWithoutAccountAsksForLogin(t *testing.T) {
	a, rec := newApp(t, nil, "")
	a.sync(context.Background())
	if got := rec.last(t).Status; got != "logged_out" {
		t.Errorf("status %s", got)
	}
}

func TestSyncSavesRotatedTokenAndCache(t *testing.T) {
	failing := false
	a, rec := newApp(t, fakeKreta(t, &failing), "old")
	a.sync(context.Background())
	last := rec.last(t)
	if last.Status != "ready" || !strings.Contains(string(last.View), "Kamu Diák") {
		t.Fatalf("state: %+v", last)
	}
	var shown struct {
		Days     []dayView `json:"days"`
		NextWeek weekView  `json:"nextWeek"`
	}
	if err := json.Unmarshal(last.View, &shown); err != nil || len(shown.Days) != 5 || len(shown.NextWeek.Days) != 5 {
		t.Fatalf("weeks: %v %+v", err, shown)
	}
	this, next := shown.Days[0], shown.NextWeek.Days[0]
	if len(this.Lessons) != 1 || len(next.Lessons) != 1 || next.Date <= this.Date || next.Label != "Hétfő" {
		t.Errorf("this week %+v, next week %+v", this, next)
	}
	acc, _ := a.store.loadAccount()
	if acc.RefreshToken != "rotated" {
		t.Errorf("token not rotated: %s", acc.RefreshToken)
	}
	for _, name := range []string{"account.json", "cache.json"} {
		info, err := os.Stat(filepath.Join(a.store.dir, name))
		if err != nil || runtime.GOOS != "windows" && info.Mode().Perm() != 0o600 {
			t.Errorf("%s: %v %v", name, err, info)
		}
	}
}

func TestFailedSyncKeepsCacheOnScreen(t *testing.T) {
	failing := false
	a, rec := newApp(t, fakeKreta(t, &failing), "old")
	a.sync(context.Background())
	failing = true
	a.sync(context.Background())
	last := rec.last(t)
	if last.Status != "error" || !strings.Contains(string(last.View), "Kamu Diák") {
		t.Errorf("state: %+v", last)
	}
}

func TestDeadLoginIsReported(t *testing.T) {
	failing := false
	a, rec := newApp(t, fakeKreta(t, &failing), "dead")
	a.sync(context.Background())
	if got := rec.last(t).Status; got != "login_expired" {
		t.Errorf("status %s", got)
	}
}

// The frame format must match AppLoad: header and contents are separate packets.
func TestAppLoadFraming(t *testing.T) {
	path := filepath.Join(t.TempDir(), "s")
	listener, err := net.Listen("unixpacket", path)
	if err != nil && runtime.GOOS == "windows" {
		t.Skip("no SOCK_SEQPACKET on Windows")
	}
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	accepted := make(chan net.Conn, 1)
	go func() {
		conn, _ := listener.Accept()
		accepted <- conn
	}()
	frontend, err := dialFrontend(path)
	if err != nil {
		t.Fatal(err)
	}
	host := <-accepted
	defer host.Close()

	if _, err := host.Write([]byte{1, 0, 0, 0, 2, 0, 0, 0}); err != nil {
		t.Fatal(err)
	}
	if _, err := host.Write([]byte("hi")); err != nil {
		t.Fatal(err)
	}
	if msg, err := frontend.read(); err != nil || msg.Type != 1 || msg.Contents != "hi" {
		t.Fatalf("read: %+v %v", msg, err)
	}
	if err := frontend.send(100, "ok"); err != nil {
		t.Fatal(err)
	}
	packet := make([]byte, 32)
	if n, _ := host.Read(packet); n != 8 || packet[0] != 100 || packet[4] != 2 {
		t.Errorf("header packet: %v", packet[:n])
	}
	if n, _ := host.Read(packet); string(packet[:n]) != "ok" {
		t.Errorf("contents packet: %q", packet[:n])
	}
}

// sendMessage(type, "") from QML arrives as a header plus an empty packet;
// reading it must not end the connection.
func TestAppLoadEmptyMessage(t *testing.T) {
	path := filepath.Join(t.TempDir(), "s")
	listener, err := net.Listen("unixpacket", path)
	if err != nil && runtime.GOOS == "windows" {
		t.Skip("no SOCK_SEQPACKET on Windows")
	}
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	accepted := make(chan net.Conn, 1)
	go func() {
		conn, _ := listener.Accept()
		accepted <- conn
	}()
	frontend, err := dialFrontend(path)
	if err != nil {
		t.Fatal(err)
	}
	host := <-accepted
	defer host.Close()

	for _, packet := range [][]byte{{2, 0, 0, 0, 0, 0, 0, 0}, {}, {1, 0, 0, 0, 2, 0, 0, 0}, []byte("hi")} {
		if _, err := host.Write(packet); err != nil {
			t.Fatal(err)
		}
	}
	if msg, err := frontend.read(); err != nil || msg.Type != 2 || msg.Contents != "" {
		t.Fatalf("empty message: %+v %v", msg, err)
	}
	if msg, err := frontend.read(); err != nil || msg.Type != 1 || msg.Contents != "hi" {
		t.Fatalf("next message: %+v %v", msg, err)
	}
}

func loginMessage(institute, username, password string) string {
	data, _ := json.Marshal(credentials{Institute: institute, Username: username, Password: password})
	return string(data)
}

func TestLoginAdoptsAccountAndSyncs(t *testing.T) {
	failing := false
	a, rec := newApp(t, fakeKreta(t, &failing), "")
	if err := a.store.saveCache(`{"student":{"name":"Előző fiók"}}`); err != nil {
		t.Fatal(err)
	}
	a.login(context.Background(), loginMessage(" https://Teszt.e-kreta.hu/ ", "diak", "jelszo"))
	last := rec.last(t)
	if last.Status != "ready" || strings.Contains(string(last.View), "Előző fiók") {
		t.Fatalf("state: %+v", last)
	}
	saved, _ := a.store.loadAccount()
	if saved == nil || saved.RefreshToken != "rotated" || saved.InstituteCode != "teszt" {
		t.Fatalf("account: %+v", saved)
	}
	data, _ := os.ReadFile(filepath.Join(a.store.dir, "account.json"))
	if strings.Contains(string(data), "jelszo") {
		t.Error("password saved")
	}
}

func TestFailedLoginKeepsExpiredDataOnScreen(t *testing.T) {
	failing := false
	a, rec := newApp(t, fakeKreta(t, &failing), "dead")
	if err := a.store.saveCache(`{"student":{"name":"Mentett"}}`); err != nil {
		t.Fatal(err)
	}
	a.login(context.Background(), loginMessage("teszt", "diak", "rossz"))
	last := rec.last(t)
	if last.Status != "login_expired" || !strings.Contains(last.Error, "Hibás") || !strings.Contains(string(last.View), "Mentett") {
		t.Fatalf("state: %+v", last)
	}
}

func TestLoginErrorsAreForTheScreen(t *testing.T) {
	failing := false
	server := fakeKreta(t, &failing)
	for _, tc := range []struct{ institute, username, password, want string }{
		{"teszt", "diak", "rossz", "Hibás"},
		{"masik", "diak", "jelszo", "Hibás"},
		{"pelda.gimi", "diak", "jelszo", "Hibás"},
		{"teszt", "tanar", "jelszo", "diákfiók"},
		{"teszt", "", "jelszo", "Add meg"},
	} {
		a, rec := newApp(t, server, "")
		a.login(context.Background(), loginMessage(tc.institute, tc.username, tc.password))
		last := rec.last(t)
		if last.Status != "logged_out" || !strings.Contains(last.Error, tc.want) {
			t.Errorf("%s/%s: %+v", tc.institute, tc.username, last)
		}
		if acc, _ := a.store.loadAccount(); acc != nil {
			t.Errorf("%s/%s: account saved", tc.institute, tc.username)
		}
	}
	a, rec := newApp(t, server, "")
	server.Close()
	a.login(context.Background(), loginMessage("teszt", "diak", "jelszo"))
	if last := rec.last(t); !strings.Contains(last.Error, "Wi-Fi") {
		t.Errorf("offline: %+v", last)
	}
}

// Errors may reach a log; the password must not.
func TestLoginErrorsNeverCarryThePassword(t *testing.T) {
	failing := false
	server := fakeKreta(t, &failing)
	hosts := fakeHosts(server.URL)
	_, err := login(context.Background(), hosts, credentials{Institute: "teszt", Username: "diak", Password: "titok-123"})
	if err == nil || strings.Contains(err.Error(), "titok-123") {
		t.Errorf("wrong password: %v", err)
	}
	server.Close()
	_, err = login(context.Background(), hosts, credentials{Institute: "teszt", Username: "diak", Password: "titok-123"})
	if err == nil || strings.Contains(err.Error(), "titok-123") {
		t.Errorf("offline: %v", err)
	}
}

func TestLogoutForgetsEverythingAndRevokes(t *testing.T) {
	failing := false
	a, rec := newApp(t, fakeKreta(t, &failing), "old")
	a.sync(context.Background())
	a.logout(context.Background())
	if got := rec.last(t); got.Status != "logged_out" || len(got.View) != 0 {
		t.Fatalf("state: %+v", got)
	}
	for _, name := range []string{"account.json", "cache.json"} {
		if _, err := os.Stat(filepath.Join(a.store.dir, name)); !os.IsNotExist(err) {
			t.Errorf("%s still there: %v", name, err)
		}
	}
	if got := revoked.Load(); got != "rotated" {
		t.Errorf("revoked %v", got)
	}
}

func TestLogoutWorksWithoutNetwork(t *testing.T) {
	failing := false
	server := fakeKreta(t, &failing)
	a, rec := newApp(t, server, "old")
	server.Close()
	a.logout(context.Background())
	if got := rec.last(t).Status; got != "logged_out" {
		t.Fatalf("status %s", got)
	}
	if acc, _ := a.store.loadAccount(); acc != nil {
		t.Error("account survived")
	}
}
