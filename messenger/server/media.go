package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"image"
	_ "image/gif"
	"image/jpeg"
	_ "image/png"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"sync"
	"time"

	"go.mau.fi/whatsmeow"
	"go.mau.fi/whatsmeow/proto/waMediaTransport"
	"golang.org/x/image/draw"
	_ "golang.org/x/image/webp"
	"google.golang.org/protobuf/proto"
)

// Pictures for the tablet: downloaded (through the tablet's proxy like all Meta traffic),
// decrypted for E2EE chats, shrunk to fit the e-ink screen and turned grey, then cached on disk.
// One at a time, so a big photo never costs more than one decode's worth of the VM's memory.

const (
	maxImageSide   = 1000     // the chat bubble is at most ~1100 px wide on the 1404 px screen
	maxImageBytes  = 15 << 20 // download limit
	mediaCacheDays = 30
	maxImagePixels = 40_000_000
)

type MediaCache struct {
	dir  string
	sess *Session
	db   *Store
	mu   sync.Mutex // one conversion at a time
}

func NewMediaCache(dir string, sess *Session, db *Store) (*MediaCache, error) {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, err
	}
	mc := &MediaCache{dir: dir, sess: sess, db: db}
	go mc.pruneLoop()
	return mc, nil
}

func (mc *MediaCache) path(thread int64, msg string, idx int) string {
	// Message ids are Meta's ("mid.$...") or numbers; keep the file name to safe characters.
	safe := make([]rune, 0, len(msg))
	for _, r := range msg {
		if r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '-' || r == '_' {
			safe = append(safe, r)
		} else {
			safe = append(safe, '_')
		}
	}
	return filepath.Join(mc.dir, fmt.Sprintf("%d_%s_%d.jpg", thread, string(safe), idx))
}

// Get returns the shrunk grey JPEG of one picture, making it on first request.
func (mc *MediaCache) Get(ctx context.Context, thread int64, msg string, idx int) ([]byte, error) {
	p := mc.path(thread, msg, idx)
	// The database decides: a file left from a wiped account or a deleted thread is not served.
	ref, ok := mc.db.Media(ctx, thread, msg, idx)
	if !ok {
		return nil, os.ErrNotExist
	}
	if data, err := os.ReadFile(p); err == nil {
		return data, nil
	}
	mc.mu.Lock()
	defer mc.mu.Unlock()
	if data, err := os.ReadFile(p); err == nil { // made while we waited
		return data, nil
	}
	raw, err := mc.download(ctx, ref)
	if err != nil {
		return nil, err
	}
	data, err := shrink(raw)
	raw = nil
	if err != nil {
		return nil, err
	}
	tmp := p + ".tmp"
	if err = os.WriteFile(tmp, data, 0o600); err == nil {
		err = os.Rename(tmp, p)
	}
	return data, err
}

func (mc *MediaCache) download(ctx context.Context, ref MediaRef) ([]byte, error) {
	if len(ref.WA) > 0 {
		var transport waMediaTransport.WAMediaTransport
		if err := proto.Unmarshal(ref.WA, &transport); err != nil {
			return nil, err
		}
		mc.sess.mu.Lock()
		e2ee := mc.sess.e2ee
		mc.sess.mu.Unlock()
		if e2ee == nil {
			return nil, ErrNotReady
		}
		raw, err := e2ee.DownloadFB(ctx, transport.GetIntegral(), whatsmeow.MediaImage)
		if err == nil && len(raw) > maxImageBytes {
			return nil, errors.New("image too large")
		}
		return raw, err
	}
	if ref.URL == "" {
		return nil, errors.New("no media source")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, ref.URL, nil)
	if err != nil {
		return nil, err
	}
	resp, err := mediaHTTP().Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("media download: HTTP %d", resp.StatusCode)
	}
	return io.ReadAll(io.LimitReader(resp.Body, maxImageBytes))
}

var (
	mediaClient     *http.Client
	mediaClientOnce sync.Once
)

// mediaHTTP goes through the same SOCKS proxy as the rest of the Meta traffic.
func mediaHTTP() *http.Client {
	mediaClientOnce.Do(func() {
		mediaClient = clientConfig.ClientSettings.WithGlobalTimeout(60 * time.Second).Compile()
	})
	return mediaClient
}

// shrink decodes JPEG/PNG/GIF/WebP, fits it in maxImageSide, and encodes a greyscale JPEG.
func shrink(raw []byte) ([]byte, error) {
	// The header first: a small file can claim a size that needs gigabytes to decode.
	cfg, _, err := image.DecodeConfig(bytes.NewReader(raw))
	if err != nil {
		return nil, fmt.Errorf("decode image: %w", err)
	}
	if cfg.Width <= 0 || cfg.Height <= 0 || cfg.Width*cfg.Height > maxImagePixels {
		return nil, errors.New("image too large")
	}
	src, _, err := image.Decode(bytes.NewReader(raw))
	if err != nil {
		return nil, fmt.Errorf("decode image: %w", err)
	}
	b := src.Bounds()
	w, h := b.Dx(), b.Dy()
	if w <= 0 || h <= 0 {
		return nil, errors.New("empty image")
	}
	if scale := float64(maxImageSide) / float64(max(w, h)); scale < 1 {
		w, h = max(1, int(float64(w)*scale)), max(1, int(float64(h)*scale))
	}
	dst := image.NewGray(image.Rect(0, 0, w, h))
	// White first, so transparent stickers come out on paper, not black.
	draw.Draw(dst, dst.Bounds(), image.White, image.Point{}, draw.Src)
	draw.ApproxBiLinear.Scale(dst, dst.Bounds(), src, b, draw.Over, nil)
	var out bytes.Buffer
	if err = jpeg.Encode(&out, dst, &jpeg.Options{Quality: 80}); err != nil {
		return nil, err
	}
	return out.Bytes(), nil
}

// pruneLoop drops cached pictures nobody looked at for a month.
// Clear deletes every cached picture, for logout.
func (mc *MediaCache) Clear() {
	mc.mu.Lock()
	defer mc.mu.Unlock()
	entries, _ := os.ReadDir(mc.dir)
	for _, e := range entries {
		_ = os.Remove(filepath.Join(mc.dir, e.Name()))
	}
}

func (mc *MediaCache) pruneLoop() {
	for {
		entries, _ := os.ReadDir(mc.dir)
		cutoff := time.Now().AddDate(0, 0, -mediaCacheDays)
		for _, e := range entries {
			if info, err := e.Info(); err == nil && info.ModTime().Before(cutoff) {
				_ = os.Remove(filepath.Join(mc.dir, e.Name()))
			}
		}
		time.Sleep(24 * time.Hour)
	}
}

func (mc *MediaCache) Handle(w http.ResponseWriter, r *http.Request) {
	thread, err := strconv.ParseInt(r.PathValue("thread"), 10, 64)
	idx, err2 := strconv.Atoi(r.PathValue("idx"))
	msg := r.PathValue("msg")
	if err != nil || err2 != nil || idx < 0 || msg == "" {
		http.NotFound(w, r)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 60*time.Second)
	defer cancel()
	data, err := mc.Get(ctx, thread, msg, idx)
	if err != nil {
		if !errors.Is(err, os.ErrNotExist) {
			mc.sess.log.Warn().Err(err).Int64("thread", thread).Msg("Picture failed")
		}
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", "image/jpeg")
	// Pictures don't change; the tablet may keep them.
	w.Header().Set("Cache-Control", "private, max-age=2592000")
	_, _ = w.Write(data)
}
