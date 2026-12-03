package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"image"
	"image/color"
	_ "image/gif"
	"image/jpeg"
	_ "image/png"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"golang.org/x/image/draw"
	_ "golang.org/x/image/webp"
)

// Pictures for the tablet: fetched through the tablet's proxy (already shrunk by Discord's
// media server when it can), turned grey, at most 1000 px, and cached on disk for 30 days.
// One at a time, so a big picture never costs more than one decode's worth of memory.

const (
	maxImageSide   = 1000
	maxImageBytes  = 15 << 20
	imageCacheDays = 30
)

type imgSrc struct {
	URL     string
	W, H    int
	Sticker bool
}

type images struct {
	dir  string
	net  *netClient
	mu   sync.Mutex // one conversion at a time
	smu  sync.Mutex
	srcs map[string]imgSrc
}

func newImages(dir string, n *netClient) (*images, error) {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, err
	}
	im := &images{dir: dir, net: n, srcs: map[string]imgSrc{}}
	go im.pruneLoop()
	return im, nil
}

// register remembers where a picture comes from and returns its key for /img/<key>.
func (im *images) register(key string, src imgSrc) string {
	im.smu.Lock()
	defer im.smu.Unlock()
	if len(im.srcs) > 5000 {
		im.srcs = map[string]imgSrc{}
	}
	im.srcs[key] = src
	return key
}

func safeKey(k string) bool {
	if k == "" || len(k) > 80 {
		return false
	}
	for _, r := range k {
		if !(r >= '0' && r <= '9' || r >= 'a' && r <= 'z' || r == '_') {
			return false
		}
	}
	return true
}

func fitted(w, h int) (int, int) {
	if w <= 0 || h <= 0 {
		return 0, 0
	}
	if w <= maxImageSide && h <= maxImageSide {
		return w, h
	}
	if w >= h {
		return maxImageSide, h * maxImageSide / w
	}
	return w * maxImageSide / h, maxImageSide
}

const maxImagePixels = 40_000_000

// discordHost: pictures are only fetched from Discord's own servers over https, so a
// message can't make the server (and the tablet's network behind it) open any address.
func discordHost(raw string) bool {
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "https" {
		return false
	}
	h := strings.ToLower(u.Hostname())
	for _, d := range []string{"discordapp.net", "discordapp.com", "discord.com"} {
		if h == d || strings.HasSuffix(h, "."+d) {
			return true
		}
	}
	return false
}

// sourceURL asks Discord's media server for a smaller copy when the size is known.
func sourceURL(src imgSrc) string {
	u := src.URL
	w, h := fitted(src.W, src.H)
	if w == 0 || !strings.Contains(u, ".discordapp.net/") {
		return u
	}
	sep := "?"
	if strings.Contains(u, "?") {
		sep = "&"
	}
	return fmt.Sprintf("%s%swidth=%d&height=%d", u, sep, w, h)
}

func (im *images) get(ctx context.Context, key string) ([]byte, error) {
	if !safeKey(key) {
		return nil, os.ErrNotExist
	}
	p := filepath.Join(im.dir, key+".jpg")
	if data, err := os.ReadFile(p); err == nil {
		return data, nil
	}
	im.smu.Lock()
	src, ok := im.srcs[key]
	im.smu.Unlock()
	if !ok {
		return nil, os.ErrNotExist
	}
	im.mu.Lock()
	defer im.mu.Unlock()
	if data, err := os.ReadFile(p); err == nil {
		return data, nil
	}
	if !discordHost(src.URL) {
		return nil, errors.New("nem a Discord képe")
	}
	raw, err := im.net.fetch(ctx, sourceURL(src), maxImageBytes)
	if err != nil {
		return nil, err
	}
	out, err := shrinkGrey(raw)
	if err != nil {
		return nil, err
	}
	_ = os.WriteFile(p, out, 0o600)
	return out, nil
}

// shrinkGrey decodes any picture, puts it on white (stickers are transparent), scales it to
// at most maxImageSide and returns a grey JPEG.
func shrinkGrey(raw []byte) ([]byte, error) {
	// The header is read first: a small file can claim a size that needs gigabytes to decode.
	cfg, _, err := image.DecodeConfig(bytes.NewReader(raw))
	if err != nil {
		return nil, errors.New("ismeretlen képformátum")
	}
	if cfg.Width <= 0 || cfg.Height <= 0 || cfg.Width*cfg.Height > maxImagePixels {
		return nil, errors.New("túl nagy kép")
	}
	src, _, err := image.Decode(bytes.NewReader(raw))
	if err != nil {
		return nil, errors.New("ismeretlen képformátum")
	}
	b := src.Bounds()
	w, h := fitted(b.Dx(), b.Dy())
	if w == 0 {
		return nil, errors.New("üres kép")
	}
	rgba := image.NewRGBA(image.Rect(0, 0, w, h))
	draw.Draw(rgba, rgba.Bounds(), image.NewUniform(color.White), image.Point{}, draw.Src)
	draw.CatmullRom.Scale(rgba, rgba.Bounds(), src, b, draw.Over, nil)
	grey := image.NewGray(rgba.Bounds())
	draw.Draw(grey, grey.Bounds(), rgba, image.Point{}, draw.Src)
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, grey, &jpeg.Options{Quality: 82}); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

func (im *images) pruneLoop() {
	for {
		entries, _ := os.ReadDir(im.dir)
		for _, e := range entries {
			if info, err := e.Info(); err == nil && time.Since(info.ModTime()) > imageCacheDays*24*time.Hour {
				_ = os.Remove(filepath.Join(im.dir, e.Name()))
			}
		}
		time.Sleep(12 * time.Hour)
	}
}

func (im *images) clear() {
	entries, _ := os.ReadDir(im.dir)
	for _, e := range entries {
		_ = os.Remove(filepath.Join(im.dir, e.Name()))
	}
	im.smu.Lock()
	im.srcs = map[string]imgSrc{}
	im.smu.Unlock()
}
