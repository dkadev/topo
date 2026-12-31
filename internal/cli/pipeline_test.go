package cli

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/dkadev/topo/pkg/tool"
)

// stubPhase records invocations and writes its sentinel once.
type stubPhase struct {
	name     string
	sentinel string
	runs     *int
}

func (s stubPhase) Name() string      { return s.name }
func (s stubPhase) IsInstalled() bool { return true }
func (s stubPhase) Run(ctx context.Context, in tool.Input) (*tool.PhaseResult, error) {
	*s.runs++
	if s.sentinel != "" && !in.Cfg.DryRun {
		_ = tool.WriteLines(filepath.Join(in.Cfg.RunDir, s.sentinel), []string{"x"})
	}
	return &tool.PhaseResult{Count: 1}, nil
}

func newTestCfg(t *testing.T) tool.Config {
	t.Helper()
	dir := t.TempDir()
	input := filepath.Join(dir, "domains.txt")
	if err := os.WriteFile(input, []byte("app.example.com\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	return tool.Config{Input: input, OutDir: dir, RunDir: filepath.Join(dir, "out"), BatchSize: 500}
}

func TestRunPipelineSkipForceSelective(t *testing.T) {
	cfg := newTestCfg(t)
	a, b, c := 0, 0, 0
	phases := []tool.Tool{
		stubPhase{"alive", "meta/alive-httpx.txt", &a},
		stubPhase{"passive", "meta/gau-raw.txt", &b},
		stubPhase{"merge", "", &c},
	}

	// First run: everything runs.
	if err := runPipelineWith(t.Context(), cfg, phases); err != nil {
		t.Fatalf("first run: %v", err)
	}
	if a != 1 || b != 1 || c != 1 {
		t.Fatalf("first run counts: alive=%d passive=%d merge=%d", a, b, c)
	}

	// Second run: sentinel phases skip, merge re-runs.
	if err := runPipelineWith(t.Context(), cfg, phases); err != nil {
		t.Fatalf("second run: %v", err)
	}
	if a != 1 || b != 1 || c != 2 {
		t.Errorf("second run counts: alive=%d passive=%d merge=%d (want 1,1,2)", a, b, c)
	}

	// Selective re-run: delete passive sentinel only.
	if err := os.Remove(filepath.Join(cfg.RunDir, "meta/gau-raw.txt")); err != nil {
		t.Fatal(err)
	}
	if err := runPipelineWith(t.Context(), cfg, phases); err != nil {
		t.Fatalf("third run: %v", err)
	}
	if a != 1 || b != 2 || c != 3 {
		t.Errorf("third run counts: alive=%d passive=%d merge=%d (want 1,2,3)", a, b, c)
	}

	// --force re-runs everything.
	cfg.Force = true
	if err := runPipelineWith(t.Context(), cfg, phases); err != nil {
		t.Fatalf("force run: %v", err)
	}
	if a != 2 || b != 3 || c != 4 {
		t.Errorf("force run counts: alive=%d passive=%d merge=%d (want 2,3,4)", a, b, c)
	}
}

func TestRunPipelineAbortsOnNoAliveHosts(t *testing.T) {
	// Real alive phase + fake httpx that reports zero alive hosts. Fake
	// katana/curl satisfy the preflight.
	dir := t.TempDir()
	script := `#!/bin/sh
out=""
prev=""
for a in "$@"; do
  [ "$prev" = "-o" ] && out="$a"
  prev="$a"
done
[ -n "$out" ] && : > "$out"
`
	for _, toolName := range []string{"httpx", "katana", "curl"} {
		if err := os.WriteFile(filepath.Join(dir, toolName), []byte(script), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("PATH", dir)

	cfg := newTestCfg(t)
	err := runPipelineWith(t.Context(), cfg, registry()[:1])
	if err == nil || !strings.Contains(err.Error(), "no alive hosts") {
		t.Errorf("err = %v, want no-alive-hosts abort", err)
	}
}

func TestRunPipelinePreflightMissingTool(t *testing.T) {
	cfg := newTestCfg(t)
	cfg.DryRun = false
	orig := lookPath
	lookPath = func(name string) (string, error) {
		if name == "katana" {
			return "", errors.New("not found")
		}
		return "/bin/" + name, nil
	}
	defer func() { lookPath = orig }()

	err := runPipelineWith(t.Context(), cfg, []tool.Tool{})
	if err == nil || !strings.Contains(err.Error(), "katana") {
		t.Errorf("err = %v, want katana preflight error", err)
	}
}

func TestRunPipelineSkipPassiveFlag(t *testing.T) {
	var logs strings.Builder
	tool.Out = &logs
	defer func() { tool.Out = os.Stderr }()

	cfg := newTestCfg(t)
	cfg.SkipPassive = true
	passiveRuns := 0
	n := 0
	phases := []tool.Tool{
		stubPhase{"alive", "meta/alive-httpx.txt", &n},
		stubPhase{"passive", "meta/gau-raw.txt", &passiveRuns},
	}
	if err := runPipelineWith(t.Context(), cfg, phases); err != nil {
		t.Fatalf("run: %v", err)
	}
	if passiveRuns != 0 {
		t.Errorf("passive ran %d times under --skip-passive", passiveRuns)
	}
	for _, f := range []string{"lists/passive.txt"} {
		if _, err := os.Stat(filepath.Join(cfg.RunDir, f)); err != nil {
			t.Errorf("%s not touched: %v", f, err)
		}
	}
	if !strings.Contains(logs.String(), "Skipping passive phase") {
		t.Errorf("missing skip log: %q", logs.String())
	}
}

func TestRunPipelineDryRunCreatesNoFiles(t *testing.T) {
	var logs strings.Builder
	tool.Out = &logs
	defer func() { tool.Out = os.Stderr }()

	cfg := newTestCfg(t)
	cfg.DryRun = true
	n := 0
	phases := []tool.Tool{
		stubPhase{"alive", "meta/alive-httpx.txt", &n},
		stubPhase{"merge", "", &n},
	}
	if err := runPipelineWith(t.Context(), cfg, phases); err != nil {
		t.Fatalf("dry-run: %v", err)
	}
	// Empty output/corpus directories are fine (the shell's mkdir -p ran in
	// dry-run too); no phase output FILE may exist.
	var files []string
	err := filepath.WalkDir(cfg.RunDir, func(path string, d os.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			files = append(files, path)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(files) != 0 {
		t.Errorf("dry-run created output files: %v", files)
	}
}

func TestCollectSummaryCountsCorpusJS(t *testing.T) {
	cfg := newTestCfg(t)
	if err := os.MkdirAll(filepath.Join(cfg.Corpus(), "a.com"), 0o755); err != nil {
		t.Fatal(err)
	}
	for _, f := range []string{"a.js", "b.js", "resp.txt"} {
		if err := os.WriteFile(filepath.Join(cfg.Corpus(), "a.com", f), []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	data := collectSummary(cfg, 1)
	if data.JSDownloaded != 2 {
		t.Errorf("JSDownloaded = %d, want 2", data.JSDownloaded)
	}
}

func TestRegistryOrderMatchesTopoSh(t *testing.T) {
	got := registry()
	want := []string{"alive", "passive", "crawl", "spa-detect", "headless", "merge", "responses", "js-analysis"}
	var names []string
	for _, p := range got {
		names = append(names, p.Name())
	}
	if !reflect.DeepEqual(names, want) {
		t.Errorf("registry order = %v, want %v", names, want)
	}
}

func TestRunPipelineWritesContextFile(t *testing.T) {
	var logs strings.Builder
	tool.Out = &logs
	defer func() { tool.Out = os.Stderr }()

	cfg := newTestCfg(t)
	n := 0
	phases := []tool.Tool{
		stubPhase{"alive", "meta/alive-httpx.txt", &n},
		stubPhase{"merge", "", &n},
	}
	if err := runPipelineWith(t.Context(), cfg, phases); err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(filepath.Join(cfg.RunDir, "CONTEXT.md"))
	if err != nil {
		t.Fatalf("CONTEXT.md: %v", err)
	}
	s := string(b)
	for _, want := range []string{
		"Alive hosts | 0", "example.com",
		"Input:", filepath.Base(cfg.Input), "(1 domains)",
	} {
		if !strings.Contains(s, want) {
			t.Errorf("CONTEXT.md missing %q\n%s", want, s)
		}
	}
	// Scope roots listed, not just the count.
	if !strings.Contains(s, "## Scope") || !strings.Contains(s, "## Counts") {
		t.Errorf("CONTEXT.md missing sections:\n%s", s)
	}
}
