package gau

import (
	"os"
	"reflect"
	"strings"
	"testing"

	"github.com/dkadev/topo/pkg/scope"
	"github.com/dkadev/topo/pkg/tool"
)

func TestPassiveCmd(t *testing.T) {
	got := PassiveCmd(5, "").String()
	if got != "gau --threads 5" {
		t.Errorf("PassiveCmd = %q", got)
	}
}

func TestPassiveCmdOverride(t *testing.T) {
	if got := PassiveCmd(12, "").String(); got != "gau --threads 12" {
		t.Errorf("PassiveCmd override = %q", got)
	}
}

func TestPassiveFiltersAndExtractsJS(t *testing.T) {
	dir := t.TempDir()
	bin := dir + "/gau"
	script := `#!/bin/sh
cat
echo "https://app.example.net/a"
echo "https://evil.example.net/b"
echo "https://app.example.com/static/app.js?v=1"
echo "https://app.example.com/static/app.js"
`
	if err := os.WriteFile(bin, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir)

	out := t.TempDir()
	cfg := tool.Config{Input: dir + "/in.txt", RunDir: out, BatchSize: 500}
	in := tool.Input{Cfg: cfg, Exec: &tool.Executor{}, Scope: scope.NewEngine([]string{"example.com"})}

	res, err := Passive(t.Context(), in)
	if err != nil {
		t.Fatalf("Passive: %v", err)
	}
	if res.Count != 2 {
		t.Errorf("Count = %d, want 2 (out-of-scope dropped)", res.Count)
	}
	urls, _ := tool.ReadLines(cfg.PassiveURLs())
	if !reflect.DeepEqual(urls, []string{"https://app.example.com/static/app.js?v=1", "https://app.example.com/static/app.js"}) {
		t.Errorf("passive_urls.txt = %q", urls)
	}
}

func TestPassiveMissingToolTouchesOutputs(t *testing.T) {
	var logs strings.Builder
	tool.Out = &logs
	defer func() { tool.Out = os.Stderr }()

	t.Setenv("PATH", t.TempDir()) // no gau
	out := t.TempDir()
	cfg := tool.Config{Input: "x.txt", RunDir: out, BatchSize: 500}
	in := tool.Input{Cfg: cfg, Exec: &tool.Executor{}, Scope: scope.NewEngine([]string{"a.com"})}

	res, err := Passive(t.Context(), in)
	if err != nil {
		t.Fatalf("Passive: %v", err)
	}
	if res.Count != 0 {
		t.Errorf("Count = %d, want 0", res.Count)
	}
	for _, f := range []string{cfg.PassiveURLs(), cfg.RawGau()} {
		if _, err := os.Stat(f); err != nil {
			t.Errorf("%s missing: %v", f, err)
		}
	}
	if !strings.Contains(logs.String(), "gau not installed") {
		t.Errorf("missing skip warning: %q", logs.String())
	}
}

func TestPassiveCmdProxy(t *testing.T) {
	got := PassiveCmd(5, "http://127.0.0.1:8080")
	if !strings.Contains(got.String(), "-p http://127.0.0.1:8080") {
		t.Errorf("PassiveCmd proxy = %q", got.String())
	}
}
