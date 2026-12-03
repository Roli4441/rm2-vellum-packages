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
	"strings"
	"time"

	"github.com/gorilla/websocket"
	"golang.org/x/net/proxy"
)

// Every connection to Discord goes through the SOCKS5 proxy (the tablet's tunnel), so
// Discord sees Roli's home IP and never the VM's. There is no direct fallback: when the
// tunnel is down, requests fail and the server waits.

const userAgent = "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 Safari/537.36"

// Variables only so the tests can point them at a fake Discord.
var (
	apiBase    = "https://discord.com/api/v9"
	gatewayURL = "wss://gateway.discord.gg/?encoding=json&v=9"
	remoteAuth = "wss://remote-auth-gateway.discord.gg/?v=2"
)

type netClient struct {
	dial       func(ctx context.Context, network, addr string) (net.Conn, error)
	http       *http.Client
	superProps string
	props      map[string]any
}

func newNetClient(socksAddr string, buildNumber int) (*netClient, error) {
	if socksAddr == "" {
		return nil, errors.New("DISCORD_PROXY is empty; refusing to connect directly")
	}
	d, err := proxy.SOCKS5("tcp", socksAddr, nil, &net.Dialer{Timeout: 15 * time.Second})
	if err != nil {
		return nil, err
	}
	cd, ok := d.(proxy.ContextDialer)
	if !ok {
		return nil, errors.New("socks dialer has no DialContext")
	}
	// Only host names go to the proxy (it resolves them at home), never a locally resolved IP.
	dial := func(ctx context.Context, network, addr string) (net.Conn, error) {
		return cd.DialContext(ctx, "tcp", addr)
	}
	tr := &http.Transport{
		DialContext:           dial,
		ForceAttemptHTTP2:     true,
		MaxIdleConns:          4,
		IdleConnTimeout:       90 * time.Second,
		TLSHandshakeTimeout:   20 * time.Second,
		ResponseHeaderTimeout: 40 * time.Second,
		Proxy:                 nil,
	}
	props := map[string]any{
		"os":                       "Windows",
		"browser":                  "Chrome",
		"device":                   "",
		"system_locale":            "hu-HU",
		"browser_user_agent":       userAgent,
		"browser_version":          "131.0.0.0",
		"os_version":               "10",
		"referrer":                 "",
		"referring_domain":         "",
		"referrer_current":         "",
		"referring_domain_current": "",
		"release_channel":          "stable",
		"client_build_number":      buildNumber,
		"client_event_source":      nil,
	}
	b, _ := json.Marshal(props)
	return &netClient{
		dial:       dial,
		http:       &http.Client{Transport: tr, Timeout: 60 * time.Second},
		superProps: base64.StdEncoding.EncodeToString(b),
		props:      props,
	}, nil
}

func (n *netClient) websocket(ctx context.Context, url string) (*websocket.Conn, error) {
	d := websocket.Dialer{
		NetDialContext:   n.dial,
		HandshakeTimeout: 30 * time.Second,
		ReadBufferSize:   64 << 10,
	}
	h := http.Header{}
	h.Set("Origin", "https://discord.com")
	h.Set("User-Agent", userAgent)
	c, _, err := d.DialContext(ctx, url, h)
	return c, err
}

type apiError struct {
	Status int
	Body   string
}

func (e *apiError) Error() string {
	var m struct {
		Message string `json:"message"`
	}
	if json.Unmarshal([]byte(e.Body), &m) == nil && m.Message != "" {
		return fmt.Sprintf("Discord: %s (HTTP %d)", m.Message, e.Status)
	}
	return fmt.Sprintf("Discord: HTTP %d", e.Status)
}

// api calls the REST API as the logged-in web client. body may be nil.
func (n *netClient) api(ctx context.Context, method, path, token string, body any, out any) error {
	var rd io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return err
		}
		rd = strings.NewReader(string(b))
	}
	req, err := http.NewRequestWithContext(ctx, method, apiBase+path, rd)
	if err != nil {
		return err
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if token != "" {
		req.Header.Set("Authorization", token)
	}
	req.Header.Set("User-Agent", userAgent)
	req.Header.Set("X-Super-Properties", n.superProps)
	req.Header.Set("X-Discord-Locale", "hu")
	req.Header.Set("X-Discord-Timezone", "Europe/Budapest")
	req.Header.Set("Origin", "https://discord.com")
	req.Header.Set("Referer", "https://discord.com/channels/@me")
	req.Header.Set("Accept-Language", "hu-HU,hu;q=0.9,en;q=0.8")

	resp, err := n.http.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	if err != nil {
		return err
	}
	if resp.StatusCode == 429 {
		var rl struct {
			RetryAfter float64 `json:"retry_after"`
		}
		_ = json.Unmarshal(data, &rl)
		return fmt.Errorf("Discord: túl sok kérés, várj %.0f mp-et", rl.RetryAfter+1)
	}
	if resp.StatusCode/100 != 2 {
		return &apiError{resp.StatusCode, string(data)}
	}
	if out != nil && len(data) > 0 {
		return json.Unmarshal(data, out)
	}
	return nil
}

// fetch downloads a CDN file (attachment, sticker) through the proxy.
func (n *netClient) fetch(ctx context.Context, url string, limit int64) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, "GET", url, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", userAgent)
	client := *n.http
	client.CheckRedirect = func(next *http.Request, _ []*http.Request) error {
		if !discordHost(next.URL.String()) {
			return errors.New("átirányítás idegen címre")
		}
		return nil
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return nil, fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, limit+1))
	if err != nil {
		return nil, err
	}
	if int64(len(data)) > limit {
		return nil, errors.New("túl nagy fájl")
	}
	return data, nil
}
