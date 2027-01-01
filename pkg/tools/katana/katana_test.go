package katana

import (
	"os"
	"reflect"
	"strings"
	"testing"

	"github.com/dkadev/topo/pkg/scope"
	"github.com/dkadev/topo/pkg/tool"
)

func contains(s, sub string) bool { return strings.Contains(s, sub) }

func TestFastCmdSingleMode(t *testing.T) {
	got := FastCmd("out/alive.txt", "out/discovered_fast.txt", 10, 75, 3, tool.DefaultUserAgent, "").String()
	want := "katana -list out/alive.txt -silent -known-files all -depth 3 -field-scope fqdn -form-extraction -concurrency 10 -rate-limit 75 -timeout 10 -retry 1 -o out/discovered_fast.txt"
	if got != want {
		t.Errorf("FastCmd = %q, want %q", got, want)
	}
}

func TestFastCmdReduced(t *testing.T) {
	got := FastCmd("l", "o", 5, 50, 3, tool.DefaultUserAgent, "").String()
	if !contains(got, "-concurrency 5") || !contains(got, "-rate-limit 50") {
		t.Errorf("reduced flags missing: %q", got)
	}
}

func TestHeadlessCmd(t *testing.T) {
	got := HeadlessCmd("list.txt", "out/discovered_headless.txt", 3, tool.DefaultUserAgent, "").String()
	want := "katana -list list.txt -silent -headless -H User-Agent: " + tool.DefaultUserAgent + " -known-files all -depth 3 -field-scope fqdn -form-extraction -concurrency 3 -rate-limit 20 -timeout 15 -system-chrome -headless-options -no-sandbox --disable-gpu --disable-dev-shm-usage -o out/discovered_headless.txt"
	if got != want {
		t.Errorf("HeadlessCmd = %q, want %q", got, want)
	}
}

func TestFastThreadsWinOnReducedPath(t *testing.T) {
	dir := t.TempDir()
	bin := dir + "/katana"
	capture := dir + "/args.txt"
	script := `#!/bin/sh
printf '%s\n' "$@" > "` + capture + `"
echo "https://app.example.com/page"
`
	if err := os.WriteFile(bin, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir)

	out := t.TempDir()
	cfg := tool.Config{Input: dir + "/in.txt", RunDir: out, BatchSize: 500, Threads: 12}
	if err := tool.WriteLines(cfg.Alive(), []string{"https://app.example.com"}); err != nil {
		t.Fatal(err)
	}
	in := tool.Input{
		Cfg: cfg, Exec: &tool.Executor{},
		Scope:      scope.NewEngine([]string{"example.com"}),
		TotalInput: 601, // > BatchSize: reduced path applies
	}

	if _, err := Fast(t.Context(), in); err != nil {
		t.Fatalf("Fast: %v", err)
	}
	args, err := os.ReadFile(capture)
	if err != nil {
		t.Fatalf("capture: %v", err)
	}
	line := string(args)
	// Operator -t wins for concurrency; the reduced rate limit still applies.
	// The fake binary records one arg per line, so check tokens.
	if !contains(line, "-concurrency\n12") || !contains(line, "-rate-limit\n50") {
		t.Errorf("reduced+override args = %q", line)
	}
}

func TestFastFiltersScopeAndNoise(t *testing.T) {
	dir := t.TempDir()
	bin := dir + "/katana"
	// Fake katana prints discovered URLs; -o path carried in args.
	script := `#!/bin/sh
out=""
prev=""
for a in "$@"; do
  [ "$prev" = "-o" ] && out="$a"
  prev="$a"
done
lines='https://app.example.com/page1
https://app.example.com/styles.css
https://app.example.com/_next/static/chunks/main.js
https://evil.example.net/x'
if [ -n "$out" ]; then mkdir -p "$(dirname "$out")" && printf '%s\n' "$lines" > "$out"; else printf '%s\n' "$lines"; fi
`
	if err := os.WriteFile(bin, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))

	out := t.TempDir()
	cfg := tool.Config{Input: dir + "/in.txt", RunDir: out, BatchSize: 500}
	if err := tool.WriteLines(cfg.Alive(), []string{"https://app.example.com"}); err != nil {
		t.Fatal(err)
	}
	in := tool.Input{
		Cfg: cfg, Exec: &tool.Executor{},
		Scope:      scope.NewEngine([]string{"example.com"}),
		TotalInput: 1,
	}

	res, err := Fast(t.Context(), in)
	if err != nil {
		t.Fatalf("Fast: %v", err)
	}
	lines, _ := tool.ReadLines(cfg.DiscoveredFast())
	// Noise filter preserves input order (grep -viE); the chunk is
	// kept because JS URLs bypass the noise filter.
	want := []string{
		"https://app.example.com/page1",
		"https://app.example.com/_next/static/chunks/main.js",
	}
	if !reflect.DeepEqual(lines, want) {
		t.Errorf("discovered_fast.txt = %q, want %q", lines, want)
	}
	if res.Count != 2 {
		t.Errorf("Count = %d, want 2 (out-of-scope + css removed)", res.Count)
	}
}
