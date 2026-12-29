package httpx

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/dkadev/topo/pkg/tool"
)

func TestOrganizeCorpus(t *testing.T) {
	out := t.TempDir()
	cfg := tool.Config{RunDir: out}
	corpus := cfg.Corpus()
	if err := os.MkdirAll(cfg.RunDir, 0o755); err != nil {
		t.Fatal(err)
	}

	// Simulate httpx's store: hash names, one 200, one 403, one 404.
	hostDir := filepath.Join(corpus, "example.net")
	if err := os.MkdirAll(hostDir, 0o755); err != nil {
		t.Fatal(err)
	}
	files := map[string][2]int{ // file → (status, dummy)
		"aaaa.txt": {200, 0},
		"bbbb.txt": {403, 0},
		"cccc.txt": {404, 0},
	}
	for name := range files {
		if err := os.WriteFile(filepath.Join(hostDir, name), []byte("body-"+name), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	var records []corpusEntry
	add := func(url, file string, status int) {
		records = append(records, corpusEntry{URL: url, StatusCode: status, StoredResponsePath: filepath.Join(hostDir, file)})
	}
	add("https://example.net/", "aaaa.txt", 200)
	add("https://example.net/contacto", "bbbb.txt", 403)
	add("https://example.net/missing.js", "cccc.txt", 404)
	if err := os.MkdirAll(filepath.Dir(cfg.DownloadsJSONL()), 0o755); err != nil {
		t.Fatal(err)
	}
	buf, _ := json.Marshal(records[0])
	line1, _ := json.Marshal(records[1])
	line2, _ := json.Marshal(records[2])
	if err := os.WriteFile(cfg.DownloadsJSONL(), []byte(string(buf)+"\n"+string(line1)+"\n"+string(line2)+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	if err := OrganizeCorpus(cfg); err != nil {
		t.Fatalf("OrganizeCorpus: %v", err)
	}

	// 200 body moved to URL-mirrored readable name.
	if _, err := os.Stat(filepath.Join(hostDir, "index.txt")); err != nil {
		t.Errorf("index.txt body missing: %v", err)
	}
	// 403/404 bodies deleted.
	if _, err := os.Stat(filepath.Join(hostDir, "bbbb.txt")); !os.IsNotExist(err) {
		t.Error("403 body survived")
	}
	if _, err := os.Stat(filepath.Join(hostDir, "cccc.txt")); !os.IsNotExist(err) {
		t.Error("404 body survived")
	}
	// index.txt rewritten as file→URL index.
	idx, err := os.ReadFile(filepath.Join(corpus, "index.txt"))
	if err != nil {
		t.Fatalf("index.txt: %v", err)
	}
	if !strings.Contains(string(idx), "example.net/index.txt\thttps://example.net/") {
		t.Errorf("index not human-readable:\n%s", idx)
	}
	if strings.Contains(string(idx), "contacto") {
		t.Errorf("403 URL indexed:\n%s", idx)
	}
}

func TestOrganizeCorpusWithoutJSONL(t *testing.T) {
	if err := OrganizeCorpus(tool.Config{OutDir: t.TempDir()}); err != nil {
		t.Errorf("OrganizeCorpus without jsonl: %v", err)
	}
}
