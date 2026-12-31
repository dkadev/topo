package httpx

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/dkadev/topo/pkg/tool"
)

// wireExchange builds a stored exchange the way httpx writes them:
// request block, blank line, response status+headers, blank line, body
// in wire format, then the bare-newline URL trailer.
func wireExchange(ct, body string) string {
	return "GET / HTTP/1.1\r\nHost: h\r\n\r\nHTTP/1.1 200 OK\r\nContent-Type: " + ct + "\r\n\r\n" + body
}

func TestOrganizeCorpus(t *testing.T) {
	out := t.TempDir()
	cfg := tool.Config{RunDir: out}
	corpus := cfg.Corpus()

	// Simulate httpx's store: hash names under the response/ layer, one
	// 200 (HTML), one 403, one 404. Organized bodies land directly under
	// corpus/{host}/ (no response/ layer).
	storeDir := filepath.Join(corpus, "response", "example.org")
	expectDir := filepath.Join(corpus, "example.org")
	if err := os.MkdirAll(storeDir, 0o755); err != nil {
		t.Fatal(err)
	}
	files := map[string]string{
		"aaaa1111.txt": wireExchange("text/html; charset=UTF-8", "<html>home</html>"),
		"bbbb2222.txt": wireExchange("text/html", "<html>forbidden</html>"),
		"cccc3333.txt": wireExchange("text/html", "<html>missing</html>"),
	}
	for name, content := range files {
		if err := os.WriteFile(filepath.Join(storeDir, name), []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	var records []corpusEntry
	add := func(url, file string, status int, ct string) {
		records = append(records, corpusEntry{
			URL: url, StatusCode: status, StoredResponsePath: filepath.Join(storeDir, file),
			ContentType: ct,
		})
	}
	add("https://example.org/", "aaaa1111.txt", 200, "text/html; charset=UTF-8")
	add("https://example.org/contacto", "bbbb2222.txt", 403, "text/html")
	add("https://example.org/missing.js", "cccc3333.txt", 404, "text/html")
	if err := os.MkdirAll(filepath.Dir(cfg.DownloadsJSONL()), 0o755); err != nil {
		t.Fatal(err)
	}
	var lines []string
	for _, r := range records {
		b, _ := json.Marshal(r)
		lines = append(lines, string(b))
	}
	if err := os.WriteFile(cfg.DownloadsJSONL(), []byte(strings.Join(lines, "\n")+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	if err := OrganizeCorpus(cfg); err != nil {
		t.Fatalf("OrganizeCorpus: %v", err)
	}

	// 200 body decoded to its URL-mirrored readable name with a true
	// extension.
	home, err := os.ReadFile(filepath.Join(expectDir, "index.html"))
	if err != nil {
		t.Fatalf("decoded home body: %v", err)
	}
	if string(home) != "<html>home</html>" {
		t.Errorf("home body = %q, want decoded HTML", home)
	}
	if _, err := os.Stat(filepath.Join(expectDir, "index.txt")); !os.IsNotExist(err) {
		t.Error("old .txt naming survived")
	}

	// Every exchange — raw copy, errors, and all — is retained in the raw
	// layer under an honest .http name (content byte-identical).
	for name, content := range map[string]string{
		"bbbb2222.http": files["bbbb2222.txt"],
		"cccc3333.http": files["cccc3333.txt"],
		"aaaa1111.http": files["aaaa1111.txt"],
	} {
		raw, err := os.ReadFile(filepath.Join(cfg.RawResponsesDir(), "example.org", name))
		if err != nil {
			t.Errorf("raw layer missing %s: %v", name, err)
			continue
		}
		if string(raw) != content {
			t.Errorf("raw %s not byte-identical", name)
		}
	}

	// index.txt rewritten as a file→URL index (2xx only).
	idx, err := os.ReadFile(filepath.Join(corpus, "index.txt"))
	if err != nil {
		t.Fatalf("index.txt: %v", err)
	}
	if !strings.Contains(string(idx), "example.org/index.html\thttps://example.org/") {
		t.Errorf("index not human-readable:\n%s", idx)
	}
	if strings.Contains(string(idx), "contacto") {
		t.Errorf("403 URL indexed:\n%s", idx)
	}

	// Idempotent resume: a second pass keeps everything consistent.
	if err := OrganizeCorpus(cfg); err != nil {
		t.Fatalf("second OrganizeCorpus: %v", err)
	}
	if _, err := os.Stat(filepath.Join(expectDir, "index.html")); err != nil {
		t.Errorf("decoded body lost on re-run: %v", err)
	}
	idx2, err := os.ReadFile(filepath.Join(corpus, "index.txt"))
	if err != nil || string(idx2) != string(idx) {
		t.Errorf("index changed on re-run: %q vs %q", idx2, idx)
	}
}

func TestOrganizeCorpusWithoutJSONL(t *testing.T) {
	if err := OrganizeCorpus(tool.Config{OutDir: t.TempDir()}); err != nil {
		t.Errorf("OrganizeCorpus without jsonl: %v", err)
	}
}

// Interrupted fetch: no JSONL, but httpx's own index.txt maps the hash
// files; organization must recover them through ExtFor rules 2-4 (no
// content type available).
func TestOrganizeRecoversViaIndex(t *testing.T) {
	out := t.TempDir()
	cfg := tool.Config{RunDir: out}
	store := filepath.Join(cfg.Corpus(), "response", "h.com")
	if err := os.MkdirAll(store, 0o755); err != nil {
		t.Fatal(err)
	}
	ex := wireExchange("application/json", `{"ok":true}`)
	if err := os.WriteFile(filepath.Join(store, "abc123.txt"), []byte(ex), 0o644); err != nil {
		t.Fatal(err)
	}
	// No Content-Type metadata survives (no JSONL): rules 2-4 decide from
	// the URL alone. httpx's index carries the full stored path.
	idx := store + "/abc123.txt https://h.com/api/state.json (200 OK)\n"
	if err := os.WriteFile(filepath.Join(cfg.Corpus(), "response", "index.txt"), []byte(idx), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := OrganizeCorpus(cfg); err != nil {
		t.Fatalf("OrganizeCorpus: %v", err)
	}
	got, err := os.ReadFile(filepath.Join(cfg.Corpus(), "h.com", "api", "state.json"))
	if err != nil {
		t.Fatalf("recovered body: %v", err)
	}
	if string(got) != `{"ok":true}` {
		t.Errorf("recovered body = %q", got)
	}
}
