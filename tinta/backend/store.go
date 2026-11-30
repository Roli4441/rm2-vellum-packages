package main

import (
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

// account is the tablet's own login to a student's school account, so it
// stays in a 0600 file and never reaches a log. The password is never kept.
type account struct {
	InstituteCode string `json:"institute_code"`
	BaseURL       string `json:"base_url"`  // the school's ellenőrző API
	AdminURL      string `json:"admin_url"` // e-ügyintézés: messages
	TokenURL      string `json:"token_url"`
	RefreshToken  string `json:"refresh_token"`
}

type store struct{ dir string }

// defaultDataDir is outside xochitl's synced data on the tablet.
func defaultDataDir() string {
	if dir := os.Getenv("TINTA_DATA_DIR"); dir != "" {
		return dir
	}
	home, err := os.UserHomeDir()
	if err != nil {
		home = "."
	}
	return filepath.Join(home, ".tinta")
}

func (s store) writeSecret(name string, data []byte) error {
	if err := os.MkdirAll(s.dir, 0o700); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(s.dir, name+".*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	if err := tmp.Chmod(0o600); err != nil {
		tmp.Close()
		return err
	}
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Sync(); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), filepath.Join(s.dir, name))
}

func (s store) remove(name string) error {
	err := os.Remove(filepath.Join(s.dir, name))
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	return err
}

// loadAccount returns nil for no login, including one from an older build
// that doesn't know its school.
func (s store) loadAccount() (*account, error) {
	data, err := os.ReadFile(filepath.Join(s.dir, "account.json"))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	acc := &account{}
	if err := json.Unmarshal(data, acc); err != nil {
		return nil, err
	}
	if acc.InstituteCode == "" || acc.RefreshToken == "" {
		return nil, nil
	}
	return acc, nil
}

func (s store) saveAccount(acc *account) error {
	data, err := json.Marshal(acc)
	if err != nil {
		return err
	}
	return s.writeSecret("account.json", data)
}

func (s store) clearAccount() error { return s.remove("account.json") }
func (s store) clearCache() error   { return s.remove("cache.json") }

func (s store) loadCache() string {
	data, err := os.ReadFile(filepath.Join(s.dir, "cache.json"))
	if err != nil {
		return ""
	}
	return string(data)
}

func (s store) saveCache(view string) error {
	return s.writeSecret("cache.json", []byte(view))
}

// hosts are the official KRÉTA servers unless `entry dev-fake <url>` pointed
// this tablet at the fake server.
func (s store) hosts() kretaHosts {
	data, err := os.ReadFile(filepath.Join(s.dir, "fake-kreta"))
	if base := strings.TrimSpace(string(data)); err == nil && base != "" {
		return fakeHosts(base)
	}
	return officialHosts()
}

func (s store) setFakeHost(base string) error {
	if base == "" {
		return s.remove("fake-kreta")
	}
	return s.writeSecret("fake-kreta", []byte(base))
}
