package cli

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/dkadev/topo/pkg/scope"
	"github.com/dkadev/topo/pkg/tool"
)

func TestSpaPhaseDetectsCandidates(t *testing.T) {
	cfg := newTestCfg(t)
	if err := os.MkdirAll(cfg.OutDir, 0o755); err != nil {
		t.Fatal(err)
	}
	// alive: three hosts; fast: one high-yield, one low-yield (1 URL);
	// meta: one SPA-framework host with high yield.
	if err := tool.WriteLines(cfg.Alive(), []string{
		"https://high-yield.example.org",
		"https://low-yield.example.org",
		"https://spa-tech.example.org",
	}); err != nil {
		t.Fatal(err)
	}
	if err := tool.WriteLines(cfg.DiscoveredFast(), []string{
		"https://high-yield.example.org/1",
		"https://high-yield.example.org/2",
		"https://high-yield.example.org/3",
		"https://high-yield.example.org/4",
		"https://low-yield.example.org/only",
	}); err != nil {
		t.Fatal(err)
	}
	if err := tool.WriteLines(cfg.AliveMeta(), []string{
		"https://spa-tech.example.org [200] [React,Next.js]",
		"https://high-yield.example.org [200] [Nginx]",
	}); err != nil {
		t.Fatal(err)
	}

	res, err := (spaPhase{}).Run(t.Context(), tool.Input{Cfg: cfg, Exec: &tool.Executor{}, Scope: scope.NewEngine(nil)})
	if err != nil {
		t.Fatalf("spaPhase.Run: %v", err)
	}
	got, _ := tool.ReadLines(cfg.SpaCandidates())
	// high-yield: 4 URLs (> threshold, no SPA tech) → NOT a candidate;
	// low-yield: 1 URL → candidate; spa-tech: SPA framework → candidate.
	want := []string{"low-yield.example.org", "spa-tech.example.org"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("spa_candidates.txt = %q, want %q", got, want)
	}
	if res.Count != 2 {
		t.Errorf("Count = %d, want 2", res.Count)
	}
}

func TestSpaPhaseAllAliveWhenFastEmpty(t *testing.T) {
	cfg := newTestCfg(t)
	if err := os.MkdirAll(cfg.OutDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := tool.WriteLines(cfg.Alive(), []string{"https://a.example.org", "https://b.example.org"}); err != nil {
		t.Fatal(err)
	}
	if err := tool.Touch(cfg.DiscoveredFast()); err != nil {
		t.Fatal(err)
	}
	if _, err := (spaPhase{}).Run(t.Context(), tool.Input{Cfg: cfg, Exec: &tool.Executor{}, Scope: scope.NewEngine(nil)}); err != nil {
		t.Fatalf("spaPhase.Run: %v", err)
	}
	got, _ := tool.ReadLines(cfg.SpaCandidates())
	want := []string{"a.example.org", "b.example.org"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("spa_candidates.txt = %q, want %q", got, want)
	}
}

func TestToolsSubcommandListsStatus(t *testing.T) {
	var out strings.Builder
	saved := os.Stdout
	tmp := filepath.Join(t.TempDir(), "stdout")
	f, err := os.Create(tmp)
	if err != nil {
		t.Fatal(err)
	}
	os.Stdout = f
	err = runToolsList()
	os.Stdout = saved
	f.Close()
	if err != nil {
		t.Fatalf("runToolsList: %v", err)
	}
	data, _ := os.ReadFile(tmp)
	out.Write(data)
	if !strings.Contains(out.String(), "httpx") || !strings.Contains(out.String(), "required") {
		t.Errorf("tools list incomplete:\n%s", out.String())
	}
}
