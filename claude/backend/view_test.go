package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestCurrentBranchFollowsLeaf(t *testing.T) {
	// m1 was edited on the web: m1 and m1b both answer m0.
	conv := &rawConversation{CurrentLeaf: "m2b", ChatMessages: []rawMessage{
		{UUID: "m0", Parent: rootParent, Sender: "human", Index: 0},
		{UUID: "m1", Parent: "m0", Sender: "assistant", Index: 1},
		{UUID: "m1b", Parent: "m0", Sender: "assistant", Index: 1},
		{UUID: "m2", Parent: "m1", Sender: "human", Index: 2},
		{UUID: "m2b", Parent: "m1b", Sender: "human", Index: 2},
	}}
	var got []string
	for _, m := range currentBranch(conv) {
		got = append(got, m.UUID)
	}
	if strings.Join(got, ",") != "m0,m1b,m2b" {
		t.Errorf("branch = %v", got)
	}
	conv.CurrentLeaf = ""
	if b := currentBranch(conv); len(b) != 3 {
		t.Errorf("without a leaf: %d messages", len(b))
	}
}

func TestBuildMessage(t *testing.T) {
	m := buildMessage(rawMessage{UUID: "a", Sender: "assistant", Content: []rawBlock{
		{Type: "thinking", Thinking: "secret plan"},
		{Type: "tool_use", Name: "web_search"},
		{Type: "tool_result", Name: "web_search"},
		{Type: "tool_use", Name: "web_search"},
		{Type: "text", Text: "Itt a jegyzet."},
		{Type: "tool_use", Name: "SendUserFile"},
		{Type: "tool_result", Name: "SendUserFile", FileDeliveries: []rawDelivery{
			{Path: "/mnt/user-data/outputs/Reformkor.pdf"}, {Path: "/mnt/user-data/outputs/abra.png"}}},
	}, Files: []rawFile{{FileName: "kezIras.png"}}})
	if m.Text != "Itt a jegyzet." {
		t.Errorf("text = %q", m.Text)
	}
	if strings.Join(m.Notes, "|") != "Gondolkodás|Keresés a weben ×2|Fájl átadása" {
		t.Errorf("notes = %v", m.Notes)
	}
	if len(m.Files) != 2 || !m.Files[0].PDF || m.Files[0].Name != "Reformkor.pdf" || m.Files[1].PDF {
		t.Errorf("files = %+v", m.Files)
	}
	if len(m.Attachments) != 1 {
		t.Errorf("attachments = %v", m.Attachments)
	}
	if strings.Contains(m.Text, "secret plan") {
		t.Error("thinking leaked into the text")
	}
}

func TestLibraryAddAndList(t *testing.T) {
	lib := library{dir: t.TempDir()}
	now := time.Date(2026, 11, 8, 12, 0, 0, 0, time.UTC)
	if _, err := lib.addPDF("x", []byte("not a pdf"), now); err == nil {
		t.Error("took a file that is not a PDF")
	}
	id, err := lib.addPDF("Reformkor összefoglaló", []byte("%PDF-1.4 x"), now)
	if err != nil {
		t.Fatal(err)
	}
	var meta docMetadata
	data, _ := os.ReadFile(filepath.Join(lib.dir, id+".metadata"))
	if err := json.Unmarshal(data, &meta); err != nil || meta.Type != "DocumentType" || meta.Parent != "" ||
		meta.VisibleName != "Reformkor összefoglaló" || meta.LastModified != "1794139200000" {
		t.Errorf("metadata = %+v, %v", meta, err)
	}
	var content map[string]any
	data, _ = os.ReadFile(filepath.Join(lib.dir, id+".content"))
	if json.Unmarshal(data, &content) != nil || content["fileType"] != "pdf" {
		t.Errorf("content = %s", data)
	}
	// Nothing half-written stays behind.
	entries, _ := os.ReadDir(lib.dir)
	if len(entries) != 3 {
		t.Errorf("library holds %d files", len(entries))
	}

	// A trashed PDF and a notebook are not offered.
	os.WriteFile(filepath.Join(lib.dir, "aaaa.metadata"), []byte(`{"type":"DocumentType","parent":"trash","visibleName":"t","lastModified":"1"}`), 0o644)
	os.WriteFile(filepath.Join(lib.dir, "aaaa.content"), []byte(`{"fileType":"pdf"}`), 0o644)
	os.WriteFile(filepath.Join(lib.dir, "aaaa.pdf"), []byte("%PDF-"), 0o644)
	os.WriteFile(filepath.Join(lib.dir, "bbbb.metadata"), []byte(`{"type":"DocumentType","visibleName":"n","lastModified":"2"}`), 0o644)
	os.WriteFile(filepath.Join(lib.dir, "bbbb.content"), []byte(`{"fileType":"notebook"}`), 0o644)
	docs, err := lib.pdfs()
	if err != nil || len(docs) != 1 || docs[0].ID != id {
		t.Errorf("pdfs = %+v, %v", docs, err)
	}
	if _, _, err := lib.readPDF("../../etc/passwd"); err == nil {
		t.Error("read outside the library")
	}
}

func TestReplyPDF(t *testing.T) {
	md := "# Reformkor\n\nA **reformkor** 1825–1848 között zajlott: őszi, űrlap.\n\n" +
		"- Széchenyi\n  - Hitel\n1. első\n\n> idézet\n\n```\nkód\n```\n\n| a | b |\n|---|---|\n| 1 | 2 |\n\n---\n\n[link](http://x)"
	pdf, err := replyPDF("Lecke", md, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.HasPrefix(pdf, []byte("%PDF-")) || !bytes.Contains(pdf[len(pdf)-32:], []byte("%%EOF")) {
		t.Error("not a complete PDF")
	}
	long := strings.Repeat("Hosszú bekezdés sok szóval, ami több oldalra fut. ", 600)
	if _, err := replyPDF("Hosszú", long, time.Now()); err != nil {
		t.Fatal(err)
	}
}

func TestSpans(t *testing.T) {
	got := spans("a **b** `c` [d](http://e)")
	if len(got) != 3 || got[1].text != "b" || !got[1].bold || got[2].text != " c d" {
		t.Errorf("spans = %+v", got)
	}
}
