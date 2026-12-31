package output

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/dkadev/topo/pkg/tool"
)

func contextTestData(t *testing.T) (tool.Config, SummaryData, time.Time) {
	t.Helper()
	cfg := tool.Config{
		Input:     "/tmp/in/domains.txt",
		RunDir:    t.TempDir(),
		BatchSize: 500,
	}
	data := SummaryData{
		TotalInput: 3, Alive: 1, Passive: 12, Fast: 40,
		SPACandidates: 1, Headless: 5, All: 57, JSInScope: 4, JSDownloaded: 3,
	}
	return cfg, data, time.Date(2026, 12, 31, 9, 46, 7, 0, time.UTC)
}

func TestWriteContextRendersRun(t *testing.T) {
	cfg, data, at := contextTestData(t)
	roots := []string{"example.com", "other.example"}
	if err := WriteContext(data, cfg, roots, at); err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(filepath.Join(cfg.RunDir, "CONTEXT.md"))
	if err != nil {
		t.Fatalf("CONTEXT.md: %v", err)
	}
	s := string(b)
	for _, want := range []string{
		filepath.Base(cfg.RunDir),
		"2026-12-31 09:46:07",
		"domains.txt", "3 domains",
		"example.com", "other.example",
		"Alive hosts | 1", "Total merged URLs | 57",
		"lists/", "findings/", "meta/",
		"meta/responses/", "disposable", ".http",
		"corpus/", "Content-Type",
		"corpus/index.txt", "meta/fetches.jsonl", "findings/js.jsonl",
	} {
		if !strings.Contains(s, want) {
			t.Errorf("CONTEXT.md missing %q\n%s", want, s)
		}
	}
}

func TestWriteContextRewrites(t *testing.T) {
	cfg, data, at := contextTestData(t)
	if err := WriteContext(data, cfg, nil, at); err != nil {
		t.Fatal(err)
	}
	first, _ := os.ReadFile(filepath.Join(cfg.RunDir, "CONTEXT.md"))
	data.All = 99
	if err := WriteContext(data, cfg, nil, at); err != nil {
		t.Fatal(err)
	}
	second, _ := os.ReadFile(filepath.Join(cfg.RunDir, "CONTEXT.md"))
	if string(first) == string(second) {
		t.Error("second render identical to first — rewrite did not happen")
	}
	if !strings.Contains(string(second), "99") {
		t.Errorf("updated count missing: %s", second)
	}
}
