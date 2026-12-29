package cli

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// TestEndToEndSmoke runs the real pipeline against example.com when
// TOPO_E2E=1 and the required tools are installed; otherwise it skips.
// It verifies the output tree and resume behavior.
func TestEndToEndSmoke(t *testing.T) {
	if os.Getenv("TOPO_E2E") != "1" {
		t.Skip("set TOPO_E2E=1 to run the end-to-end smoke test")
	}
	for _, name := range []string{"httpx", "katana", "curl"} {
		if _, err := exec.LookPath(name); err != nil {
			t.Skipf("%s not installed", name)
		}
	}

	dir := t.TempDir()
	input := filepath.Join(dir, "domains.txt")
	if err := os.WriteFile(input, []byte("example.com\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(dir, "out")

	run := func(args ...string) string {
		argv := append([]string{"run", ".", "-i", input, "-o", out}, args...)
		cmd := exec.Command("go", argv...)
		cmd.Dir = repoRoot(t)
		outBytes, _ := cmd.CombinedOutput()
		return string(outBytes)
	}

	log := run("--skip-passive", "--skip-headless")
	if strings.Contains(log, "[ERROR]") {
		t.Fatalf("first run errored:\n%s", log)
	}
	runDir, err := latestRun(out)
	if err != nil {
		t.Fatalf("no run directory created: %v", err)
	}
	for _, f := range []string{
		"meta/alive-httpx.txt", "lists/alive.txt", "meta/katana-crawl-raw.txt",
		"lists/crawl.txt", "lists/spa-candidates.txt", "lists/headless.txt",
		"lists/merged.txt", "lists/merged-unfiltered.txt", "meta/fetches.jsonl",
		"lists/js-urls.txt", "findings/js.jsonl", "corpus/index.txt",
	} {
		if _, err := os.Stat(filepath.Join(runDir, f)); err != nil {
			t.Errorf("missing output file %s", f)
		}
	}
	hosts, _ := os.ReadDir(filepath.Join(runDir, "corpus"))
	if len(hosts) == 0 {
		t.Error("no per-host corpus directories")
	}

	// Second run: sentinel-gated phases skip; 6 and 8 refresh.
	log2 := run("--skip-passive", "--skip-headless")
	if !strings.Contains(log2, "Phase 1 output exists") {
		t.Errorf("second run did not skip phase 1:\n%s", log2)
	}
	if !strings.Contains(log2, "Total merged URLs") {
		t.Errorf("second run did not re-run merge:\n%s", log2)
	}
}

func repoRoot(t *testing.T) string {
	t.Helper()
	wd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	return filepath.Dir(filepath.Dir(wd)) // internal/cli → repo root
}
