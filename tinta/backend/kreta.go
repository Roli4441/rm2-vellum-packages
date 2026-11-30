package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"
)

// The tablet logs in as the official student app (the client id can't be
// changed without KRÉTA's operator) but names itself in the User-Agent and
// sends no official API key, like Tinta.
const (
	clientID    = "kreta-ellenorzo-student-mobile-ios"
	redirectURI = "https://mobil.e-kreta.hu/ellenorzo-student/prod/oauthredirect"
	oauthScope  = "openid email offline_access kreta-ellenorzo-webapi.public kreta-eugyintezes-webapi.public " +
		"kreta-fileservice-webapi.public kreta-mobile-global-webapi.public kreta-dkt-webapi.public kreta-ier-webapi.public"
	userAgent = "Tinta-reMarkable/1.0 (+https://tinta.pacuka.hu)"
)

// kretaHosts are KRÉTA's official servers. Only dev builds point them at the
// fake server (see store.fakeHost), and then all of them at once.
type kretaHosts struct {
	IDP     string // login and tokens
	Admin   string // e-ügyintézés: messages
	Schools string // school search
	fake    string // non-empty: every school is this host
}

func officialHosts() kretaHosts {
	return kretaHosts{IDP: "https://idp.e-kreta.hu", Admin: "https://eugyintezes.e-kreta.hu",
		Schools: "https://intezmenykereso.e-kreta.hu"}
}

func fakeHosts(base string) kretaHosts {
	base = strings.TrimRight(base, "/")
	return kretaHosts{IDP: base, Admin: base, Schools: base, fake: base}
}

func (h kretaHosts) school(institute string) string {
	if h.fake != "" {
		return h.fake
	}
	return "https://" + url.PathEscape(institute) + ".e-kreta.hu"
}

var errLoginExpired = errors.New("login expired")

type kretaClient struct {
	http  *http.Client
	store store
	now   func() time.Time

	mu      sync.Mutex // guards acc.RefreshToken, access and expires
	acc     *account
	access  string
	expires time.Time
}

func newKretaClient(acc *account, st store, now func() time.Time) *kretaClient {
	return &kretaClient{http: &http.Client{Timeout: 30 * time.Second}, acc: acc, store: st, now: now}
}

// token returns a valid access token, refreshing when it is missing, about to
// expire, or the same one the server just turned down.
func (k *kretaClient) token(ctx context.Context, rejected string) (string, error) {
	k.mu.Lock()
	defer k.mu.Unlock()
	if k.access != "" && k.access != rejected && k.now().Before(k.expires) {
		return k.access, nil
	}
	if err := k.refreshLocked(ctx); err != nil {
		return "", err
	}
	return k.access, nil
}

// refreshLocked swaps the refresh token for an access token. KRÉTA rotates the
// refresh token, so the new one is on disk before anything uses it.
func (k *kretaClient) refreshLocked(ctx context.Context) error {
	form := url.Values{
		"grant_type":        {"refresh_token"},
		"refresh_token":     {k.acc.RefreshToken},
		"client_id":         {clientID},
		"institute_code":    {k.acc.InstituteCode},
		"refresh_user_data": {"false"},
	}
	tokens, err := requestTokens(ctx, k.http, k.acc.TokenURL, form)
	if err != nil {
		return err
	}
	if tokens.Refresh != "" && tokens.Refresh != k.acc.RefreshToken {
		k.acc.RefreshToken = tokens.Refresh
		if err := k.store.saveAccount(k.acc); err != nil {
			return fmt.Errorf("saving rotated token: %w", err)
		}
	}
	k.access = tokens.Access
	life := time.Duration(tokens.ExpiresIn) * time.Second
	if life <= 0 {
		life = 5 * time.Minute
	}
	k.expires = k.now().Add(life - time.Minute)
	return nil
}

type tokenResponse struct {
	Access    string `json:"access_token"`
	Refresh   string `json:"refresh_token"`
	ExpiresIn int    `json:"expires_in"`
}

// requestTokens posts to the token endpoint. The body holds tokens, so it is
// never part of an error.
func requestTokens(ctx context.Context, client *http.Client, tokenURL string, form url.Values) (*tokenResponse, error) {
	body, status, err := send(ctx, client, http.MethodPost, tokenURL, strings.NewReader(form.Encode()),
		"application/x-www-form-urlencoded", "")
	if err != nil {
		return nil, err
	}
	if status == http.StatusBadRequest || status == http.StatusUnauthorized {
		return nil, errLoginExpired
	}
	if status != http.StatusOK {
		return nil, fmt.Errorf("token endpoint: HTTP %d", status)
	}
	var tokens tokenResponse
	if err := json.Unmarshal(body, &tokens); err != nil {
		return nil, errors.New("token response: not JSON")
	}
	if tokens.Access == "" {
		return nil, errors.New("token response: no access token")
	}
	return &tokens, nil
}

// revoke is best effort: the login is already gone from the tablet by now.
func (k *kretaClient) revoke(ctx context.Context) error {
	target, ok := strings.CutSuffix(k.acc.TokenURL, "/token")
	if !ok {
		return errors.New("revoke: unknown token url shape")
	}
	// "token" is the standard name, "refresh_token" is what Tinta sends KRÉTA.
	form := url.Values{"token": {k.acc.RefreshToken}, "refresh_token": {k.acc.RefreshToken}, "client_id": {clientID}}
	_, _, err := send(ctx, k.http, http.MethodPost, target+"/revocation", strings.NewReader(form.Encode()),
		"application/x-www-form-urlencoded", "")
	return err
}

func send(ctx context.Context, client *http.Client, method, target string, body io.Reader, contentType, bearer string) ([]byte, int, error) {
	req, err := http.NewRequestWithContext(ctx, method, target, body)
	if err != nil {
		return nil, 0, err
	}
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}
	if contentType == "application/json" {
		// Only e-ügyintézés takes JSON; the official app names the language.
		req.Header.Set("X-Uzenet-Lokalizacio", "hu-HU")
	}
	if bearer != "" {
		req.Header.Set("Authorization", "Bearer "+bearer)
	}
	req.Header.Set("User-Agent", userAgent)
	resp, err := client.Do(req)
	if err != nil {
		// url.Error embeds the URL; none of ours carry a token, the body does.
		return nil, 0, err
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxPacket))
	return data, resp.StatusCode, err
}

// call sends an authorized request, and once more with a fresh token if the
// server turns the first one down.
func (k *kretaClient) call(ctx context.Context, method, target string, payload []byte, contentType string) ([]byte, error) {
	rejected := ""
	for attempt := 0; attempt < 2; attempt++ {
		access, err := k.token(ctx, rejected)
		if err != nil {
			return nil, err
		}
		var body io.Reader
		if payload != nil {
			body = bytes.NewReader(payload)
		}
		data, status, err := send(ctx, k.http, method, target, body, contentType, access)
		if err != nil {
			return nil, err
		}
		switch {
		case status == http.StatusUnauthorized:
			rejected = access
		case status < 200 || status > 299:
			return nil, fmt.Errorf("%s: HTTP %d", strings.SplitN(target, "?", 2)[0], status)
		default:
			return data, nil
		}
	}
	return nil, errLoginExpired
}

// get reads JSON from a KRÉTA host: base is acc.BaseURL or acc.AdminURL.
func (k *kretaClient) get(ctx context.Context, base, path string, query url.Values, out any) error {
	target := strings.TrimRight(base, "/") + path
	if len(query) > 0 {
		target += "?" + query.Encode()
	}
	data, err := k.call(ctx, http.MethodGet, target, nil, "")
	if err != nil {
		return err
	}
	return json.Unmarshal(data, out)
}

func (k *kretaClient) postJSON(ctx context.Context, base, path string, payload any) error {
	data, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	_, err = k.call(ctx, http.MethodPost, strings.TrimRight(base, "/")+path, data, "application/json")
	return err
}
