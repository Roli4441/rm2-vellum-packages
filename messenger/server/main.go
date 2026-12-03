// rm-messenger: a small Facebook Messenger client for the reMarkable app.
//
// It keeps one Messenger account connected (via mautrix-meta's messagix library and
// whatsmeow for end-to-end encrypted chats) and serves JSON to the tablet under
// /<MESSENGER_SECRET>/. Caddy terminates HTTPS in front of it.
package main

import (
	"context"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/rs/zerolog"

	"go.mau.fi/mautrix-meta/pkg/messagix/types"
)

func main() {
	log := zerolog.New(os.Stdout).With().Timestamp().Logger().Level(zerolog.InfoLevel)
	if os.Getenv("MESSENGER_DEBUG") != "" {
		log = log.Level(zerolog.DebugLevel)
	}
	secret := os.Getenv("MESSENGER_SECRET")
	if len(secret) < 24 {
		log.Fatal().Msg("MESSENGER_SECRET must be at least 24 characters")
	}
	// Required on purpose: without it the server would reach Meta from the VM's datacenter IP,
	// which got the account locked once.
	proxy := os.Getenv("MESSENGER_PROXY")
	if !strings.HasPrefix(proxy, "socks5://") && !strings.HasPrefix(proxy, "socks5h://") {
		log.Fatal().Msg("MESSENGER_PROXY must be a socks5:// address (the tablet tunnel)")
	}
	if err := useProxy(proxy); err != nil {
		log.Fatal().Err(err).Msg("MESSENGER_PROXY")
	}
	addr := envOr("MESSENGER_ADDR", "127.0.0.1:8790")
	dir := envOr("STATE_DIRECTORY", ".")
	platform := types.MessengerLiteAndroid
	if os.Getenv("MESSENGER_PLATFORM") == "ios" {
		platform = types.MessengerLiteIOS
	}

	db, err := OpenStore(filepath.Join(dir, "messenger.db"))
	if err != nil {
		log.Fatal().Err(err).Msg("open database")
	}
	sess, err := NewSession(db, log, platform)
	if err != nil {
		log.Fatal().Err(err).Msg("start session")
	}
	media, err := NewMediaCache(filepath.Join(dir, "media"), sess, db)
	if err != nil {
		log.Fatal().Err(err).Msg("media cache")
	}
	srv := &http.Server{
		Addr:              addr,
		Handler:           newHandler(secret, sess, db, media),
		ReadHeaderTimeout: 10 * time.Second,
	}
	log.Info().Str("addr", addr).Msg("Listening")
	if err = srv.ListenAndServe(); err != nil {
		log.Fatal().Err(err).Msg("http")
	}
}

func envOr(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}

const maxMessageLen = 4000

func newHandler(secret string, sess *Session, db *Store, media *MediaCache) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /media/{thread}/{msg}/{idx}", media.Handle)
	mux.HandleFunc("GET /state", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, sess.Status())
	})
	mux.HandleFunc("POST /login/start", func(w http.ResponseWriter, r *http.Request) {
		respondStatus(w, sess, sess.StartLogin(r.Context()))
	})
	mux.HandleFunc("POST /login/submit", func(w http.ResponseWriter, r *http.Request) {
		var input map[string]string
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 16<<10)).Decode(&input); err != nil {
			writeError(w, http.StatusBadRequest, "hibás kérés")
			return
		}
		respondStatus(w, sess, sess.SubmitLogin(r.Context(), input))
	})
	mux.HandleFunc("POST /login/cookies", func(w http.ResponseWriter, r *http.Request) {
		var input map[string]string
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 16<<10)).Decode(&input); err != nil {
			writeError(w, http.StatusBadRequest, "hibás kérés")
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), 60*time.Second)
		defer cancel()
		respondStatus(w, sess, sess.LoginWithCookies(ctx, input))
	})
	mux.HandleFunc("GET /login/captcha", func(w http.ResponseWriter, r *http.Request) {
		data, mime, ok := sess.CaptchaImage()
		if !ok {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", mime)
		_, _ = w.Write(data)
	})
	mux.HandleFunc("POST /login/cancel", func(w http.ResponseWriter, r *http.Request) {
		sess.CancelLogin()
		respondStatus(w, sess, nil)
	})
	mux.HandleFunc("POST /history/pin", func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			PIN string `json:"pin"`
		}
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<10)).Decode(&body); err != nil {
			writeError(w, http.StatusBadRequest, "hibás kérés")
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), 90*time.Second)
		defer cancel()
		respondStatus(w, sess, sess.RestoreHistory(ctx, strings.TrimSpace(body.PIN)))
	})
	mux.HandleFunc("POST /logout", func(w http.ResponseWriter, r *http.Request) {
		err := sess.Logout(r.Context())
		media.Clear()
		respondStatus(w, sess, err)
	})
	mux.HandleFunc("GET /threads", func(w http.ResponseWriter, r *http.Request) {
		threads, err := db.Threads(r.Context(), sess.Me(), 60)
		if err != nil {
			writeError(w, http.StatusInternalServerError, err.Error())
			return
		}
		if threads == nil {
			threads = []ThreadSummary{}
		}
		writeJSON(w, http.StatusOK, map[string]any{"threads": threads, "status": sess.Status()})
	})
	mux.HandleFunc("GET /thread/{id}", func(w http.ResponseWriter, r *http.Request) {
		id, ok := threadID(w, r)
		if !ok {
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), 25*time.Second)
		sess.FetchOlder(ctx, id)
		cancel()
		msgs, err := db.Messages(r.Context(), id, sess.Me(), 100)
		if err != nil {
			writeError(w, http.StatusInternalServerError, err.Error())
			return
		}
		if msgs == nil {
			msgs = []Message{}
		}
		// Read only here, on the server: the other side sees no "seen".
		_ = db.MarkThreadRead(r.Context(), id)
		typ, _ := db.ThreadType(r.Context(), id)
		writeJSON(w, http.StatusOK, map[string]any{
			"id":        strconv.FormatInt(id, 10),
			"name":      db.ThreadName(r.Context(), id, sess.Me()),
			"encrypted": threadKind(typ).encrypted,
			"messages":  msgs,
		})
	})
	mux.HandleFunc("POST /thread/{id}/send", func(w http.ResponseWriter, r *http.Request) {
		id, ok := threadID(w, r)
		if !ok {
			return
		}
		var body struct {
			Text string `json:"text"`
		}
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 32<<10)).Decode(&body); err != nil {
			writeError(w, http.StatusBadRequest, "hibás kérés")
			return
		}
		text := strings.TrimSpace(body.Text)
		if text == "" || !utf8.ValidString(text) || len(text) > maxMessageLen {
			writeError(w, http.StatusBadRequest, "üres vagy túl hosszú üzenet")
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), 40*time.Second)
		defer cancel()
		if err := sess.Send(ctx, id, text); err != nil {
			status := http.StatusBadGateway
			if errors.Is(err, ErrNotReady) {
				status = http.StatusServiceUnavailable
			}
			writeError(w, status, "Nem sikerült elküldeni: "+err.Error())
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"ok": true})
	})

	return withSecret(secret, mux)
}

// withSecret serves mux under /<secret>, and 404s anything else without leaking timing.
func withSecret(secret string, mux http.Handler) http.Handler {
	prefix := "/" + secret
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		path := r.URL.Path
		if len(path) < len(prefix) || subtle.ConstantTimeCompare([]byte(path[:len(prefix)]), []byte(prefix)) != 1 {
			http.NotFound(w, r)
			return
		}
		rest := path[len(prefix):]
		if rest != "" && rest[0] != '/' {
			http.NotFound(w, r)
			return
		}
		r2 := r.Clone(r.Context())
		r2.URL.Path = rest
		// Keep escapes like %2F inside a message id: the secret has none, so cut the same prefix.
		r2.URL.RawPath = ""
		if raw := r.URL.RawPath; strings.HasPrefix(raw, prefix) {
			r2.URL.RawPath = raw[len(prefix):]
		}
		w.Header().Set("Cache-Control", "no-store")
		mux.ServeHTTP(w, r2)
	})
}

func threadID(w http.ResponseWriter, r *http.Request) (int64, bool) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id <= 0 {
		writeError(w, http.StatusBadRequest, "hibás beszélgetés-azonosító")
		return 0, false
	}
	return id, true
}

func respondStatus(w http.ResponseWriter, sess *Session, err error) {
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, sess.Status())
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeError(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]string{"error": msg})
}
