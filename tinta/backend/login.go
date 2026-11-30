package main

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"regexp"
	"strings"
	"time"
)

var (
	errBadLogin   = errors.New("wrong school, username or password")
	errNotStudent = errors.New("not a student account")
)

// credentials come from the login screen. The password only lives for one
// login: it is never stored and never part of an error.
type credentials struct {
	Institute string `json:"institute"`
	Username  string `json:"username"`
	Password  string `json:"password"`
}

// instituteCode is the start of the school's KRÉTA address (pelda-gimi in
// pelda-gimi.e-kreta.hu), not its OM number. It becomes a host name.
var instituteCode = regexp.MustCompile(`^[a-z0-9][a-z0-9-]*$`)

// login does the official app's browser login without a browser: authorize
// lands on the login form, the form takes the credentials, and the redirect
// back to the official app carries a code, traded for tokens with PKCE.
func login(ctx context.Context, hosts kretaHosts, cred credentials) (*account, error) {
	if !instituteCode.MatchString(cred.Institute) || cred.Username == "" || cred.Password == "" {
		return nil, errBadLogin
	}
	jar, err := cookiejar.New(nil)
	if err != nil {
		return nil, err
	}
	client := &http.Client{Timeout: 30 * time.Second, Jar: jar,
		// The official app's redirect address is never fetched, only read.
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if strings.HasPrefix(req.URL.String(), redirectURI) {
				return http.ErrUseLastResponse
			}
			if len(via) >= 10 {
				return errors.New("login: too many redirects")
			}
			return nil
		}}
	verifier, state, nonce := randomURLSafe(32), randomURLSafe(16), randomURLSafe(16)
	challenge := sha256.Sum256([]byte(verifier))
	authorize := hosts.IDP + "/connect/authorize?" + url.Values{
		"prompt":                {"login"},
		"nonce":                 {nonce},
		"response_type":         {"code"},
		"code_challenge":        {base64.RawURLEncoding.EncodeToString(challenge[:])},
		"code_challenge_method": {"S256"},
		"scope":                 {oauthScope},
		"state":                 {state},
		"client_id":             {clientID},
		"redirect_uri":          {redirectURI},
	}.Encode()

	page, err := browse(ctx, client, http.MethodGet, authorize, nil)
	if err != nil {
		return nil, err
	}
	fields := hiddenFields(page.body)
	returnURL := fields["ReturnUrl"]
	if returnURL == "" {
		returnURL = page.url.Query().Get("ReturnUrl")
	}
	if fields["__RequestVerificationToken"] == "" || !strings.HasPrefix(returnURL, "/") || strings.HasPrefix(returnURL, "//") {
		return nil, errors.New("login: unexpected login page")
	}
	form := url.Values{
		"ReturnUrl":                  {returnURL},
		"IsTemporaryLogin":           {"false"},
		"UserName":                   {cred.Username},
		"Password":                   {cred.Password},
		"InstituteCode":              {cred.Institute},
		"loginType":                  {"InstituteLogin"},
		"__RequestVerificationToken": {fields["__RequestVerificationToken"]},
	}
	answer, err := browse(ctx, client, http.MethodPost, page.url.Scheme+"://"+page.url.Host+"/Account/Login", form)
	if err != nil {
		return nil, err
	}
	code := answer.code(state)
	if code == "" {
		// A login that answers with a page instead of a redirect has set its
		// cookie; the return address then hands out the code.
		back, err := browse(ctx, client, http.MethodGet, page.url.Scheme+"://"+page.url.Host+returnURL, nil)
		if err != nil {
			return nil, err
		}
		code = back.code(state)
	}
	if code == "" {
		return nil, errBadLogin
	}

	tokens, err := requestTokens(ctx, client, hosts.IDP+"/connect/token", url.Values{
		"code":          {code},
		"code_verifier": {verifier},
		"redirect_uri":  {redirectURI},
		"client_id":     {clientID},
		"grant_type":    {"authorization_code"},
	})
	if err != nil {
		return nil, fmt.Errorf("login: code exchange: %w", err)
	}
	var claims struct {
		Role      string `json:"role"`
		Institute string `json:"kreta:institute_code"`
	}
	if err := jwtClaims(tokens.Access, &claims); err != nil {
		return nil, err
	}
	if claims.Role != "Tanulo" {
		return nil, errNotStudent
	}
	if !instituteCode.MatchString(claims.Institute) || tokens.Refresh == "" {
		return nil, errors.New("login: incomplete token response")
	}
	return &account{
		InstituteCode: claims.Institute,
		BaseURL:       hosts.school(claims.Institute),
		AdminURL:      hosts.Admin,
		TokenURL:      hosts.IDP + "/connect/token",
		RefreshToken:  tokens.Refresh,
	}, nil
}

type browsed struct {
	url      *url.URL // after redirects
	status   int
	location string
	body     []byte
}

// code is the login code if this response is the redirect to the official app.
func (b browsed) code(state string) string {
	if b.status < 300 || b.status > 399 || !strings.HasPrefix(b.location, redirectURI) {
		return ""
	}
	target, err := url.Parse(b.location)
	if err != nil || target.Query().Get("state") != state {
		return ""
	}
	return target.Query().Get("code")
}

// browse is a request with the login's cookies. Its errors never carry the
// form, which holds the password.
func browse(ctx context.Context, client *http.Client, method, target string, form url.Values) (browsed, error) {
	var body io.Reader
	if form != nil {
		body = strings.NewReader(form.Encode())
	}
	req, err := http.NewRequestWithContext(ctx, method, target, body)
	if err != nil {
		return browsed{}, err
	}
	if form != nil {
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	}
	req.Header.Set("User-Agent", userAgent)
	resp, err := client.Do(req)
	if err != nil {
		return browsed{}, err
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxPacket))
	return browsed{url: resp.Request.URL, status: resp.StatusCode, location: resp.Header.Get("Location"), body: data}, err
}

var (
	inputTag  = regexp.MustCompile(`(?is)<input\b[^>]*>`)
	attribute = regexp.MustCompile(`(?is)\b(name|value)\s*=\s*(?:"([^"]*)"|'([^']*)')`)
)

// hiddenFields reads the name and value of every input on a page.
func hiddenFields(page []byte) map[string]string {
	fields := map[string]string{}
	for _, tag := range inputTag.FindAll(page, -1) {
		var name, value string
		for _, attr := range attribute.FindAllSubmatch(tag, -1) {
			text := html.UnescapeString(string(attr[2]) + string(attr[3]))
			if strings.EqualFold(string(attr[1]), "name") {
				name = text
			} else {
				value = text
			}
		}
		if name != "" {
			fields[name] = value
		}
	}
	return fields
}

// jwtClaims reads a token's claims without checking its signature: the token
// came straight from KRÉTA over HTTPS, and only says which account this is.
func jwtClaims(jwt string, out any) error {
	parts := strings.Split(jwt, ".")
	if len(parts) < 2 {
		return errors.New("login: access token is not a JWT")
	}
	data, err := base64.RawURLEncoding.DecodeString(strings.TrimRight(parts[1], "="))
	if err != nil {
		return errors.New("login: access token is not a JWT")
	}
	if err := json.Unmarshal(data, out); err != nil {
		return errors.New("login: access token is not a JWT")
	}
	return nil
}

func randomURLSafe(size int) string {
	buf := make([]byte, size)
	_, _ = rand.Read(buf)
	return base64.RawURLEncoding.EncodeToString(buf)
}
