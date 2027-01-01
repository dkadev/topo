package tool

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestExecDryRunOnlyLogs(t *testing.T) {
	var buf strings.Builder
	Out = &buf
	defer func() { Out = os.Stderr }()

	e := &Executor{DryRun: true}
	out, err := e.Exec(context.Background(), Cmd{Name: "httpx", Args: []string{"-l", "x"}}, 10)
	if err != nil {
		t.Fatalf("Exec: %v", err)
	}
	if out != nil {
		t.Errorf("dry-run returned output %q", out)
	}
	if !strings.Contains(buf.String(), "DRY-RUN: httpx -l x") {
		t.Errorf("log missing DRY-RUN line: %q", buf.String())
	}
}

func TestExecRunsFakeTool(t *testing.T) {
	dir := t.TempDir()
	bin := filepath.Join(dir, "fakehttpx")
	script := "#!/bin/sh\necho one two three\n"
	if err := os.WriteFile(bin, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))

	e := &Executor{}
	out, err := e.Exec(context.Background(), Cmd{Name: "fakehttpx"}, 10)
	if err != nil {
		t.Fatalf("Exec: %v", err)
	}
	if !strings.Contains(string(out), "one two three") {
		t.Errorf("stdout = %q", out)
	}
}

func TestExecTimeoutKillsHungTool(t *testing.T) {
	dir := t.TempDir()
	bin := filepath.Join(dir, "fakehang")
	// exec so the killed child IS the sleeper, not a shell leaving an
	// orphan holding our stdout pipe.
	script := "#!/bin/sh\nexec sleep 30\n"
	if err := os.WriteFile(bin, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))

	e := &Executor{}
	if _, err := e.Exec(context.Background(), Cmd{Name: "fakehang"}, 1); err == nil {
		t.Error("expected timeout error from hung tool")
	}
}

func TestLookPathOK(t *testing.T) {
	dir := t.TempDir()
	bin := filepath.Join(dir, "present")
	if err := os.WriteFile(bin, []byte("#!/bin/sh\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir)
	if !LookPathOK("present") {
		t.Error("LookPathOK(present) = false")
	}
	if LookPathOK("definitely-missing-binary") {
		t.Error("LookPathOK(missing) = true")
	}
}

func TestExecVerboseEchoesCommand(t *testing.T) {
	var buf strings.Builder
	Out = &buf
	defer func() { Out = os.Stderr }()

	e := &Executor{Verbose: true}
	_, err := e.Exec(t.Context(), Cmd{Name: "echo", Args: []string{"hi"}}, 10)
	if err != nil {
		t.Fatalf("Exec: %v", err)
	}
	if !strings.Contains(buf.String(), "EXEC: echo hi") {
		t.Errorf("missing EXEC echo: %q", buf.String())
	}
}
