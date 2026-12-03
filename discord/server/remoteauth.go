package main

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"
)

// QR login, the way the desktop web page does it: the server opens Discord's remote-auth
// gateway, the tablet shows the QR code, and Roli scans it with the Discord app on the phone
// and taps "Yes, log me in". No password and no captcha go through the tablet.

type loginState struct {
	mu       sync.Mutex
	Stage    string // "" idle, "starting", "scan", "confirm", "done", "error"
	QRURL    string
	User     string
	Err      string
	cancel   context.CancelFunc
	started  time.Time
	attempts []time.Time
}

func (l *loginState) snapshot() map[string]any {
	l.mu.Lock()
	defer l.mu.Unlock()
	return map[string]any{"stage": l.Stage, "user": l.User, "error": l.Err, "hasQR": l.QRURL != ""}
}

func (l *loginState) set(f func(l *loginState)) {
	l.mu.Lock()
	f(l)
	l.mu.Unlock()
}

// start begins one QR login. At most 5 starts per hour, so a stuck tablet can't hammer Discord.
func (s *server) startLogin() error {
	l := &s.login
	l.mu.Lock()
	if l.Stage == "starting" || l.Stage == "scan" || l.Stage == "confirm" {
		l.mu.Unlock()
		return nil
	}
	now := time.Now()
	recent := l.attempts[:0]
	for _, t := range l.attempts {
		if now.Sub(t) < time.Hour {
			recent = append(recent, t)
		}
	}
	l.attempts = recent
	if len(recent) >= 5 {
		l.mu.Unlock()
		return errors.New("egy órán belül már 5 belépési próba volt, várj egy kicsit")
	}
	l.attempts = append(l.attempts, now)
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	l.Stage, l.QRURL, l.User, l.Err, l.cancel, l.started = "starting", "", "", "", cancel, now
	l.mu.Unlock()

	go func() {
		defer cancel()
		token, err := s.remoteAuth(ctx)
		if err != nil {
			msg := err.Error()
			if errors.Is(err, context.DeadlineExceeded) {
				msg = "lejárt az idő, kezdd újra"
			} else if errors.Is(err, context.Canceled) {
				msg = ""
			}
			l.set(func(l *loginState) { l.Stage, l.Err, l.QRURL = "error", msg, "" })
			if msg == "" {
				l.set(func(l *loginState) { l.Stage = "" })
			}
			s.logf("login: %v", err)
			return
		}
		if err := s.setToken(token); err != nil {
			l.set(func(l *loginState) { l.Stage, l.Err, l.QRURL = "error", err.Error(), "" })
			return
		}
		l.set(func(l *loginState) { l.Stage, l.QRURL = "done", "" })
		s.logf("login: ok")
	}()
	return nil
}

func (s *server) cancelLogin() {
	s.login.set(func(l *loginState) {
		if l.cancel != nil {
			l.cancel()
		}
		l.Stage, l.QRURL, l.Err = "", "", ""
	})
}

func (s *server) remoteAuth(ctx context.Context) (string, error) {
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		return "", err
	}
	pub, err := x509.MarshalPKIXPublicKey(&key.PublicKey)
	if err != nil {
		return "", err
	}
	decrypt := func(b64 string) ([]byte, error) {
		raw, err := base64.StdEncoding.DecodeString(b64)
		if err != nil {
			return nil, err
		}
		return rsa.DecryptOAEP(sha256.New(), nil, key, raw, nil)
	}

	ws, err := s.net.websocket(ctx, remoteAuth)
	if err != nil {
		return "", fmt.Errorf("nem érem el a Discordot (fut a tablet alagútja?): %w", err)
	}
	defer ws.Close()
	go func() { <-ctx.Done(); ws.Close() }()

	var wmu sync.Mutex
	send := func(v any) error {
		wmu.Lock()
		defer wmu.Unlock()
		ws.SetWriteDeadline(time.Now().Add(15 * time.Second))
		return ws.WriteJSON(v)
	}

	for {
		var m map[string]any
		if err := ws.ReadJSON(&m); err != nil {
			if ctx.Err() != nil {
				return "", ctx.Err()
			}
			return "", fmt.Errorf("a QR-kapcsolat megszakadt: %w", err)
		}
		op, _ := m["op"].(string)
		switch op {
		case "hello":
			iv, _ := m["heartbeat_interval"].(float64)
			if iv < 1000 {
				iv = 41250
			}
			go func() {
				t := time.NewTicker(time.Duration(iv) * time.Millisecond)
				defer t.Stop()
				for {
					select {
					case <-ctx.Done():
						return
					case <-t.C:
						if send(map[string]any{"op": "heartbeat"}) != nil {
							return
						}
					}
				}
			}()
			if err := send(map[string]any{"op": "init", "encoded_public_key": base64.StdEncoding.EncodeToString(pub)}); err != nil {
				return "", err
			}
		case "nonce_proof":
			enc, _ := m["encrypted_nonce"].(string)
			nonce, err := decrypt(enc)
			if err != nil {
				return "", fmt.Errorf("nonce: %w", err)
			}
			sum := sha256.Sum256(nonce)
			if err := send(map[string]any{"op": "nonce_proof", "proof": base64.RawURLEncoding.EncodeToString(sum[:])}); err != nil {
				return "", err
			}
		case "pending_remote_init":
			fp, _ := m["fingerprint"].(string)
			s.login.set(func(l *loginState) { l.Stage, l.QRURL = "scan", "https://discord.com/ra/"+fp })
		case "pending_ticket", "pending_finish":
			enc, _ := m["encrypted_user_payload"].(string)
			user := ""
			if raw, err := decrypt(enc); err == nil {
				// "id:discriminator:avatar:username"
				parts := strings.SplitN(string(raw), ":", 4)
				if len(parts) == 4 {
					user = parts[3]
				}
			}
			s.login.set(func(l *loginState) { l.Stage, l.User = "confirm", user })
		case "pending_login":
			ticket, _ := m["ticket"].(string)
			var out struct {
				EncryptedToken string `json:"encrypted_token"`
			}
			if err := s.net.api(ctx, "POST", "/users/@me/remote-auth/login", "", map[string]any{"ticket": ticket}, &out); err != nil {
				return "", err
			}
			tok, err := decrypt(out.EncryptedToken)
			if err != nil {
				return "", fmt.Errorf("token: %w", err)
			}
			return string(tok), nil
		case "finish": // older protocol: the token comes encrypted right here
			enc, _ := m["encrypted_token"].(string)
			tok, err := decrypt(enc)
			if err != nil {
				return "", fmt.Errorf("token: %w", err)
			}
			return string(tok), nil
		case "cancel":
			return "", errors.New("a telefonon elutasítottad a belépést")
		case "heartbeat_ack":
		default:
			b, _ := json.Marshal(m)
			s.logf("remote-auth: unknown %s", truncate(string(b), 200))
		}
	}
}

func truncate(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n]) + "…"
}
