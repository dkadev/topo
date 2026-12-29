package scope

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/dkadev/topo/pkg/tool"
)

func TestRootOf(t *testing.T) {
	cases := map[string]string{
		"email.example.com": "example.com",
		"a.b.example.com":    "example.com",
		"example.com":        "example.com",
		"localhost":          "localhost",
	}
	for in, want := range cases {
		if got := RootOf(in); got != want {
			t.Errorf("RootOf(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestNewEngineDedup(t *testing.T) {
	e := NewEngine([]string{"email.example.com", "api.example.com", "", "example.com"})
	if len(e.roots) != 1 {
		t.Errorf("roots = %v, want exactly example.com", e.roots)
	}
	if _, ok := e.roots["example.com"]; !ok {
		t.Errorf("roots missing example.com: %v", e.roots)
	}
}

func TestFilterScopesURLs(t *testing.T) {
	e := NewEngine([]string{"example.com"})
	in := []string{
		"https://app.example.com/login",
		"https://evil.example.net/x",
		"https://example.com/",
		"notaurl",
	}
	kept, removed := e.Filter(in)
	want := []string{"https://app.example.com/login", "https://example.com/"}
	if !reflect.DeepEqual(kept, want) {
		t.Errorf("kept = %q, want %q", kept, want)
	}
	if removed != 2 {
		t.Errorf("removed = %d, want 2", removed)
	}
}

func TestApplyToFileWarnsOnTotalRemoval(t *testing.T) {
	var logs strings.Builder
	tool.Out = &logs
	defer func() { tool.Out = os.Stderr }()

	dir := t.TempDir()
	path := filepath.Join(dir, "urls.txt")
	original := []string{"https://evil.example.net/a", "https://other.example.org/b"}
	if err := tool.WriteLines(path, original); err != nil {
		t.Fatal(err)
	}

	e := NewEngine([]string{"example.com"})
	n, err := e.ApplyToFile(path)
	if err != nil {
		t.Fatalf("ApplyToFile: %v", err)
	}
	if n != 0 {
		t.Errorf("kept = %d, want 0", n)
	}
	if !strings.Contains(logs.String(), "removed ALL URLs") {
		t.Errorf("missing loud warning, logs = %q", logs.String())
	}
	// Original file must be untouched.
	lines, _ := tool.ReadLines(path)
	if !reflect.DeepEqual(lines, original) {
		t.Errorf("file rewritten on total removal: %q", lines)
	}
}

func TestApplyToFileFiltersAndLogs(t *testing.T) {
	var logs strings.Builder
	tool.Out = &logs
	defer func() { tool.Out = os.Stderr }()

	dir := t.TempDir()
	path := filepath.Join(dir, "urls.txt")
	if err := tool.WriteLines(path, []string{"https://app.example.com/a", "https://evil.example.net/b"}); err != nil {
		t.Fatal(err)
	}

	e := NewEngine([]string{"example.com"})
	n, err := e.ApplyToFile(path)
	if err != nil {
		t.Fatalf("ApplyToFile: %v", err)
	}
	if n != 1 {
		t.Errorf("kept = %d, want 1", n)
	}
	lines, _ := tool.ReadLines(path)
	if !reflect.DeepEqual(lines, []string{"https://app.example.com/a"}) {
		t.Errorf("lines = %q", lines)
	}
	if !strings.Contains(logs.String(), "Scope filter: 2 → 1") {
		t.Errorf("missing before/after log: %q", logs.String())
	}
}
