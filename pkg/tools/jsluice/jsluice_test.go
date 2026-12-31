package jsluice

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/dkadev/topo/pkg/scope"
	"github.com/dkadev/topo/pkg/tool"
)

func TestBundleTargetKeepsOriginalName(t *testing.T) {
	got := tool.URLTarget("/corpus", "https://www.googletagmanager.com/gtm.js?id=GTM-XXX", ".js", map[string]string{})
	want := filepath.Join("/corpus", "www.googletagmanager.com", "gtm.js")
	if got != want {
		t.Errorf("BundleTarget = %q, want %q", got, want)
	}
	nested := tool.URLTarget("/corpus", "https://a.com/js/app.min.js", ".js", map[string]string{})
	if !strings.HasSuffix(nested, filepath.Join("js", "app.min.js")) {
		t.Errorf("nested bundle path wrong: %q", nested)
	}
}

func TestSanitizeSegment(t *testing.T) {
	// Slashes (the traversal vector) are replaced; dots are harmless.
	got := tool.SanitizeSegment("../etc")
	if strings.Contains(got, "/") {
		t.Errorf("SanitizeSegment kept a slash: %q", got)
	}
}

func TestCollectMergesAllSourcesAndScopes(t *testing.T) {
	out := t.TempDir()
	cfg := tool.Config{OutDir: out, RunDir: out}
	if err := tool.WriteLines(cfg.PassiveURLs(), []string{"https://a.com/page", "https://a.com/p.js", "https://evil.net/x.js"}); err != nil {
		t.Fatal(err)
	}
	if err := tool.WriteLines(cfg.DiscoveredAllUnfiltered(), []string{"https://a.com/d.js", "https://a.com/p.js"}); err != nil {
		t.Fatal(err)
	}
	// Corpus response body mentioning a JS URL.
	hostDir := filepath.Join(cfg.Corpus(), "response", "a.com")
	if err := os.MkdirAll(hostDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(hostDir, "resp.txt"), []byte(`<script src="https://a.com/body.js"></script>`), 0o644); err != nil {
		t.Fatal(err)
	}

	in := tool.Input{Cfg: cfg, Exec: &tool.Executor{}, Scope: scope.NewEngine([]string{"a.com"})}
	n, err := Collect(t.Context(), in)
	if err != nil {
		t.Fatalf("Collect: %v", err)
	}
	urls, _ := tool.ReadLines(cfg.JSURLs())
	want := []string{"https://a.com/body.js", "https://a.com/d.js", "https://a.com/p.js"}
	if !reflect.DeepEqual(urls, want) {
		t.Errorf("js_urls.txt = %q, want %q", urls, want)
	}
	if n != 3 {
		t.Errorf("count = %d, want 3", n)
	}
}

func TestDownloadAndAnalyzeWithFakes(t *testing.T) {
	dir := t.TempDir()
	curl := dir + "/curl"
	jsl := dir + "/jsluice"
	// Fake curl ignores URL and prints a tiny body.
	if err := os.WriteFile(curl, []byte("#!/bin/sh\necho 'console.log(1)'\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	// Fake jsluice prints one finding per invocation.
	if err := os.WriteFile(jsl, []byte("#!/bin/sh\necho \"{\\\"type\\\":\\\"$1\\\"}\"\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir)

	out := t.TempDir()
	cfg := tool.Config{RunDir: out, MaxJSSize: 5000000}
	if err := tool.WriteLines(cfg.JSURLs(), []string{"https://a.com/js/app.js", "https://b.com/x.js"}); err != nil {
		t.Fatal(err)
	}
	in := tool.Input{Cfg: cfg, Exec: &tool.Executor{}, Scope: scope.NewEngine([]string{"a.com", "b.com"})}

	downloaded, err := DownloadAndAnalyze(t.Context(), in)
	if err != nil {
		t.Fatalf("DownloadAndAnalyze: %v", err)
	}
	if downloaded != 2 {
		t.Errorf("downloaded = %d, want 2", downloaded)
	}
	bundle := filepath.Join(cfg.Corpus(), "a.com", "js", "app.js")
	if data, err := os.ReadFile(bundle); err != nil || !strings.Contains(string(data), "console.log") {
		t.Errorf("bundle missing at %s: %v", bundle, err)
	}
	findings, _ := tool.ReadLines(cfg.JSFindings())
	if len(findings) != 2 { // one jsluice urls pass per file
		t.Errorf("findings = %q, want 2 lines", findings)
	}

	// Second run: downloads cached, no new findings appended.
	downloaded2, err := DownloadAndAnalyze(t.Context(), in)
	if err != nil {
		t.Fatalf("second run: %v", err)
	}
	if downloaded2 != 2 {
		t.Errorf("cached downloads = %d, want 2", downloaded2)
	}
	findings2, _ := tool.ReadLines(cfg.JSFindings())
	if len(findings2) != 2 {
		t.Errorf("findings duplicated on re-run: %d lines", len(findings2))
	}
}

func TestDownloadSkipsHTTPErrorBodies(t *testing.T) {
	dir := t.TempDir()
	curl := dir + "/curl"
	// Fake curl with --fail: exits 22 (HTTP error) so nothing is saved.
	if err := os.WriteFile(curl, []byte("#!/bin/sh\ncase \" $* \" in *' --fail '*) exit 22 ;; esac\necho body\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir)

	out := t.TempDir()
	cfg := tool.Config{RunDir: out, MaxJSSize: 5000000}
	if err := tool.WriteLines(cfg.JSURLs(), []string{"https://a.com/missing.js"}); err != nil {
		t.Fatal(err)
	}
	in := tool.Input{Cfg: cfg, Exec: &tool.Executor{}, Scope: scope.NewEngine([]string{"a.com"})}
	downloaded, err := DownloadAndAnalyze(t.Context(), in)
	if err != nil {
		t.Fatalf("DownloadAndAnalyze: %v", err)
	}
	if downloaded != 0 {
		t.Errorf("downloaded = %d, want 0 (HTTP error skipped)", downloaded)
	}
	matches, _ := filepath.Glob(filepath.Join(cfg.Corpus(), "**", "*.js"))
	if len(matches) != 0 {
		t.Errorf("garbage saved despite HTTP error: %v", matches)
	}
}

// Fake curl serves a JS URL with a real bundle and another .js URL with an
// HTML page (the SPA-fallback lie): naming must follow the response type.
func TestDownloadAndAnalyzeNamesByContentType(t *testing.T) {
	dir := t.TempDir()
	bin := dir + "/curl"
	script := `#!/bin/sh
url=""
for a in "$@"; do
  case "$a" in https://*) url="$a" ;; esac
done
case "$url" in
  *bundle.js)  printf '<!DOCTYPE html><html>spa</html>' ;;
  *app.min.js) printf 'console.log(1)' ;;
esac
printf '\n%s\n' "text/html"
`
	// The content type is per-URL; the fixture above prints text/html for
	// both, so split it: emit the type matching the served body.
	script = `#!/bin/sh
url=""
for a in "$@"; do
  case "$a" in https://*) url="$a" ;; esac
done
case "$url" in
  *bundle.js)  printf '<!DOCTYPE html><html>spa</html>\ntext/html\n' ;;
  *app.min.js) printf 'console.log(1)\napplication/javascript\n' ;;
esac
`
	if err := os.WriteFile(bin, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))

	out := t.TempDir()
	cfg := tool.Config{RunDir: out, MaxJSSize: 1 << 20}
	if err := tool.WriteLines(cfg.JSURLs(), []string{
		"https://h.com/js/bundle.js",
		"https://h.com/js/app.min.js",
	}); err != nil {
		t.Fatal(err)
	}
	in := tool.Input{Cfg: cfg, Exec: &tool.Executor{}}

	downloaded, err := DownloadAndAnalyze(t.Context(), in)
	if err != nil {
		t.Fatal(err)
	}
	if downloaded != 2 {
		t.Errorf("downloaded = %d, want 2", downloaded)
	}
	// The HTML page served at a .js URL is named honestly.
	html, err := os.ReadFile(filepath.Join(cfg.Corpus(), "h.com", "js", "bundle.js.html"))
	if err != nil {
		t.Fatalf("bundle body: %v", err)
	}
	if !strings.Contains(string(html), "<!DOCTYPE html>") {
		t.Errorf("bundle body = %q", html)
	}
	if _, err := os.Stat(filepath.Join(cfg.Corpus(), "h.com", "js", "bundle.js")); !os.IsNotExist(err) {
		t.Error("non-JS body saved as .js")
	}
	// The real bundle keeps its original filename.
	js, err := os.ReadFile(filepath.Join(cfg.Corpus(), "h.com", "js", "app.min.js"))
	if err != nil {
		t.Fatalf("app.min.js: %v", err)
	}
	if !strings.Contains(string(js), "console.log") {
		t.Errorf("app.min.js body = %q", js)
	}
}
