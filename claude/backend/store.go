package main

import (
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

// store keeps everything outside xochitl's synced folder, in 0600 files: the
// session key is a full login to the claude.ai account, and the cached
// conversations are private too.
type store struct{ dir string }

func defaultDataDir() string {
	if dir := os.Getenv("CLAUDE_RM_DATA_DIR"); dir != "" {
		return dir
	}
	home, err := os.UserHomeDir()
	if err != nil {
		home = "."
	}
	return filepath.Join(home, ".config", "claude-remarkable")
}

func (s store) write(name string, data []byte) error {
	if err := os.MkdirAll(s.dir, 0o700); err != nil {
		return err
	}
	return writeAtomic(filepath.Join(s.dir, name), data, 0o600)
}

func (s store) read(name string) ([]byte, error) {
	return os.ReadFile(filepath.Join(s.dir, name))
}

func (s store) remove(name string) error {
	err := os.Remove(filepath.Join(s.dir, name))
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	return err
}

// sessionKey is "" when there is none yet. It's copied here by hand from the
// computer, see the README.
func (s store) sessionKey() (string, error) {
	data, err := s.read("session")
	if errors.Is(err, fs.ErrNotExist) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	key := strings.TrimSpace(string(data))
	// A cookie header line pasted whole is fine too.
	key = strings.TrimPrefix(key, "sessionKey=")
	return key, nil
}

func (s store) setSessionKey(key string) error {
	return s.write("session", []byte(strings.TrimSpace(key)+"\n"))
}

// deviceID stays the same on this tablet, like a browser's.
func (s store) deviceID() string {
	if data, err := s.read("device-id"); err == nil && validID(strings.TrimSpace(string(data))) {
		return strings.TrimSpace(string(data))
	}
	id := newUUID()
	_ = s.write("device-id", []byte(id))
	return id
}

// baseURL is claude.ai unless `entry dev-fake <url>` pointed us elsewhere.
func (s store) baseURL() string {
	data, err := s.read("fake-claude")
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(data))
}

func (s store) setBaseURL(base string) error {
	if base == "" {
		return s.remove("fake-claude")
	}
	return s.write("fake-claude", []byte(base))
}

func (s store) loadJSON(name string, out any) bool {
	data, err := s.read(name)
	return err == nil && json.Unmarshal(data, out) == nil
}

func (s store) saveJSON(name string, v any) error {
	data, err := json.Marshal(v)
	if err != nil {
		return err
	}
	return s.write(name, data)
}

func convFile(id string) string { return "conv-" + id + ".json" }

// draft is what's on the writing screen and not sent yet.
type draft struct {
	Conversation string          `json:"conversation"`
	Text         string          `json:"text"`
	Strokes      json.RawMessage `json:"strokes,omitempty"`
	PDFs         []libraryDoc    `json:"pdfs"`
}
