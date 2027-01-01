package httpx

import (
	"fmt"
	"os"
	"reflect"
	"strings"
	"testing"

	"github.com/dkadev/topo/pkg/scope"
	"github.com/dkadev/topo/pkg/tool"
)

func TestAliveCmdSingleMode(t *testing.T) {
	got := AliveCmd("domains.txt", "out/alive_meta.txt", 25, tool.DefaultUserAgent, "")
	want := fmt.Sprintf("httpx -l domains.txt -silent -follow-redirects -no-color "+
		"-H User-Agent: %[1]s -threads 25 -rate-limit 50 -title -tech-detect -status-code -o out/alive_meta.txt",
		tool.DefaultUserAgent)
	if got.String() != want {
		t.Errorf("AliveCmd = %q, want %q", got.String(), want)
	}
}

func TestAliveCmdBatchModeOmitsO(t *testing.T) {
	got := AliveCmd("/tmp/batch", "", 25, tool.DefaultUserAgent, "")
	if strings.Contains(got.String(), " -o") {
		t.Errorf("batch mode must not carry -o: %q", got.String())
	}
}

func TestStoreCmdSingleMode(t *testing.T) {
	got := StoreCmd("out/discovered_all.txt", "out/httpx_downloads.jsonl", "out/corpus", 25, tool.DefaultUserAgent, "")
	want := fmt.Sprintf("httpx -l out/discovered_all.txt -silent -follow-redirects "+
		"-H User-Agent: %[1]s -json -store-response -store-response-dir out/corpus -response-size-to-save 20000000 -threads 25 -rate-limit 50 -timeout 15 -o out/httpx_downloads.jsonl",
		tool.DefaultUserAgent)
	if got.String() != want {
		t.Errorf("StoreCmd = %q, want %q", got.String(), want)
	}
}

func TestAliveDerivesAndScopes(t *testing.T) {
	// Fake httpx echoing two metadata lines, one out-of-scope.
	dir := t.TempDir()
	bin := dir + "/httpx"
	// Fake httpx: print metadata lines; in single mode the -o arg carries
	// the output path (the real httpx writes the file itself).
	script := `#!/bin/sh
out=""
prev=""
for a in "$@"; do
  [ "$prev" = "-o" ] && out="$a"
  prev="$a"
done
lines='https://app.example.com/ [200] [Next.js]
https://evil.example.net/ [200]'
if [ -n "$out" ]; then mkdir -p "$(dirname "$out")" && printf '%s\n' "$lines" > "$out"; else printf '%s\n' "$lines"; fi
`
	if err := os.WriteFile(bin, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))

	out := t.TempDir()
	cfg := tool.Config{Input: dir + "/in.txt", RunDir: out, BatchSize: 500}
	if err := tool.WriteLines(cfg.Input, []string{"app.example.com"}); err != nil {
		t.Fatal(err)
	}
	in := tool.Input{Cfg: cfg, Exec: &tool.Executor{}, Scope: scope.NewEngine([]string{"example.com"})}

	res, err := Alive(t.Context(), in)
	if err != nil {
		t.Fatalf("Alive: %v", err)
	}
	if res.Count != 1 {
		t.Errorf("Count = %d, want 1 (out-of-scope dropped)", res.Count)
	}
	alive, _ := tool.ReadLines(cfg.Alive())
	if !reflect.DeepEqual(alive, []string{"https://app.example.com/"}) {
		t.Errorf("alive.txt = %q", alive)
	}
	// Raw meta keeps everything (no scope filter on raw output).
	raw, _ := tool.ReadLines(cfg.AliveMeta())
	if len(raw) != 2 {
		t.Errorf("raw meta lines = %d, want 2 (unfiltered)", len(raw))
	}
}

func TestAliveCmdThreadsOverride(t *testing.T) {
	got := AliveCmd("l", "", 7, tool.DefaultUserAgent, "").String()
	if !strings.Contains(got, "-threads 7") {
		t.Errorf("AliveCmd override = %q", got)
	}
}

func TestAliveCmdProxyFlag(t *testing.T) {
	got := AliveCmd("l", "", 25, tool.DefaultUserAgent, "http://127.0.0.1:8080").String()
	if !strings.Contains(got, "-proxy http://127.0.0.1:8080") {
		t.Errorf("expected -proxy, got %q", got)
	}
}
