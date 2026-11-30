package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"
)

// library is xochitl's document folder. A document is <id>.pdf, <id>.content
// and <id>.metadata side by side; the metadata is what makes it show up.
type library struct{ dir string }

const xochitlDir = "/home/root/.local/share/remarkable/xochitl"

type libraryDoc struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Modified string `json:"modified"`
	modified int64
}

type docMetadata struct {
	CreatedTime      string `json:"createdTime"`
	Deleted          bool   `json:"deleted"`
	LastModified     string `json:"lastModified"`
	LastOpened       string `json:"lastOpened"`
	LastOpenedPage   int    `json:"lastOpenedPage"`
	MetadataModified bool   `json:"metadatamodified"`
	Modified         bool   `json:"modified"`
	Parent           string `json:"parent"`
	Pinned           bool   `json:"pinned"`
	Synced           bool   `json:"synced"`
	Type             string `json:"type"`
	Version          int    `json:"version"`
	VisibleName      string `json:"visibleName"`
}

// pdfs lists the PDFs that are not in the trash, newest first.
func (l library) pdfs() ([]libraryDoc, error) {
	names, err := filepath.Glob(filepath.Join(l.dir, "*.metadata"))
	if err != nil {
		return nil, err
	}
	docs := []libraryDoc{}
	for _, name := range names {
		id := strings.TrimSuffix(filepath.Base(name), ".metadata")
		var meta docMetadata
		if data, err := os.ReadFile(name); err != nil || json.Unmarshal(data, &meta) != nil {
			continue
		}
		if meta.Type != "DocumentType" || meta.Deleted || meta.Parent == "trash" {
			continue
		}
		var content struct {
			FileType string `json:"fileType"`
		}
		if data, err := os.ReadFile(filepath.Join(l.dir, id+".content")); err != nil || json.Unmarshal(data, &content) != nil || content.FileType != "pdf" {
			continue
		}
		if _, err := os.Stat(filepath.Join(l.dir, id+".pdf")); err != nil {
			continue
		}
		ms, _ := strconv.ParseInt(meta.LastModified, 10, 64)
		docs = append(docs, libraryDoc{ID: id, Name: meta.VisibleName, modified: ms,
			Modified: time.UnixMilli(ms).In(budapest).Format("2006-01-02")})
	}
	sort.Slice(docs, func(i, j int) bool { return docs[i].modified > docs[j].modified })
	return docs, nil
}

// readPDF returns a library PDF and its name, by document id.
func (l library) readPDF(id string) (string, []byte, error) {
	if !validID(id) {
		return "", nil, errors.New("library: bad document id")
	}
	var meta docMetadata
	data, err := os.ReadFile(filepath.Join(l.dir, id+".metadata"))
	if err != nil {
		return "", nil, err
	}
	if err := json.Unmarshal(data, &meta); err != nil {
		return "", nil, err
	}
	pdf, err := os.ReadFile(filepath.Join(l.dir, id+".pdf"))
	return meta.VisibleName, pdf, err
}

func validID(id string) bool {
	if id == "" || len(id) > 64 {
		return false
	}
	for _, r := range id {
		if !(r >= '0' && r <= '9' || r >= 'a' && r <= 'f' || r == '-') {
			return false
		}
	}
	return true
}

// addPDF puts a new document in the library. Everything is written under
// temporary names first and the metadata goes in last, so xochitl never
// sees half a document.
func (l library) addPDF(name string, pdf []byte, now time.Time) (string, error) {
	if !isPDF(pdf) {
		return "", errors.New("library: not a PDF")
	}
	if err := l.checkSpace(int64(len(pdf)) + 1<<20); err != nil {
		return "", err
	}
	id := newUUID()
	ms := strconv.FormatInt(now.UnixMilli(), 10)
	meta, _ := json.MarshalIndent(docMetadata{
		CreatedTime: ms, LastModified: ms, LastOpened: "0", Type: "DocumentType", VisibleName: name,
	}, "", "    ")
	content, _ := json.MarshalIndent(map[string]any{
		"coverPageNumber": 0, "extraMetadata": map[string]any{}, "fileType": "pdf", "fontName": "",
		"lineHeight": -1, "margins": 125, "orientation": "portrait", "pageCount": 0, "textScale": 1,
	}, "", "    ")
	parts := []struct {
		ext  string
		data []byte
	}{{".pdf", pdf}, {".content", content}, {".metadata", meta}}
	var written []string
	cleanup := func() {
		for _, p := range written {
			os.Remove(p)
		}
	}
	for _, p := range parts {
		final := filepath.Join(l.dir, id+p.ext)
		if err := writeAtomic(final, p.data, 0o644); err != nil {
			cleanup()
			return "", err
		}
		written = append(written, final)
	}
	return id, nil
}

func (l library) checkSpace(need int64) error {
	free, err := freeBytes(l.dir)
	if err != nil {
		return nil // can't tell; the write itself fails if it must
	}
	if free < need {
		return errNoSpace
	}
	return nil
}

var errNoSpace = errors.New("library: not enough space")

// writeAtomic writes beside the target under a name xochitl ignores, then
// renames it into place.
func writeAtomic(final string, data []byte, perm os.FileMode) error {
	tmp, err := os.CreateTemp(filepath.Dir(final), "."+filepath.Base(final)+".*.tmp")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	if err := tmp.Chmod(perm); err != nil {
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
	return os.Rename(tmp.Name(), final)
}

// safeName keeps a document name readable and short.
func safeName(name string) string {
	name = strings.Join(strings.Fields(name), " ")
	if r := []rune(name); len(r) > 80 {
		name = string(r[:80])
	}
	if name == "" {
		name = fmt.Sprintf("Claude %s", time.Now().In(budapest).Format("2006-01-02 15:04"))
	}
	return name
}
