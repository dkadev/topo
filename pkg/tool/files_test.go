package tool

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func TestFilterNoise(t *testing.T) {
	in := []string{
		"https://a.com/_next/static/chunks/main-abc.js",
		"https://a.com/_next/static/chunks/webpack.css",
		"https://a.com/app.js?query=1",
		"https://a.com/styles.css",
		"https://a.com/logo.png",
		"https://a.com/bundle.map",
		"https://a.com/dev/stdout",
		"https://a.com/proc/self/mem",
		"https://a.com/fonts/x.woff",
		"https://a.com/page",
	}
	got := FilterNoise(in)
	want := []string{
		"https://a.com/_next/static/chunks/main-abc.js", // JS exempt by design
		"https://a.com/app.js?query=1",
		"https://a.com/page",
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("FilterNoise = %q, want %q", got, want)
	}
}

func TestIsJSURL(t *testing.T) {
	cases := map[string]bool{
		"https://a.com/app.js":     true,
		"https://a.com/app.js?v=2": true,
		"https://a.com/APP.JS":     true,
		"https://a.com/app.jsa":    false,
		"https://a.com/json":       false,
		"https://a.com/path.js/x":  false,
	}
	for url, want := range cases {
		if got := IsJSURL(url); got != want {
			t.Errorf("IsJSURL(%q) = %v, want %v", url, got, want)
		}
	}
}

func TestHostOf(t *testing.T) {
	cases := map[string]string{
		"https://sub.example.com/x": "sub.example.com",
		"http://example.com":        "example.com",
		"not-a-url":                 "",
	}
	for in, want := range cases {
		if got := HostOf(in); got != want {
			t.Errorf("HostOf(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestExtractCorpusJSURLs(t *testing.T) {
	content := `html <script src="https://cdn.example.com/app.js"></script>
url: http://a.example.com/chunk.1a2b.js?ver=3
plain text`
	// the shell's corpus grep stops at .js (query strings dropped here; the
	// discovered_all_js extraction is the one that keeps queries).
	want := []string{"https://cdn.example.com/app.js", "http://a.example.com/chunk.1a2b.js"}
	if got := ExtractCorpusJSURLs(content); !reflect.DeepEqual(got, want) {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestFileHelpers(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "urls.txt")

	if FileNonEmpty(path) {
		t.Error("missing file must not count as non-empty")
	}
	if err := Touch(path); err != nil {
		t.Fatalf("Touch: %v", err)
	}
	if FileNonEmpty(path) {
		t.Error("touched (empty) file must not count as non-empty")
	}
	if err := WriteLines(path, []string{"https://a.com", "https://b.com"}); err != nil {
		t.Fatalf("WriteLines: %v", err)
	}
	if !FileNonEmpty(path) {
		t.Error("written file should be non-empty")
	}
	lines, err := ReadLines(path)
	if err != nil {
		t.Fatalf("ReadLines: %v", err)
	}
	if !reflect.DeepEqual(lines, []string{"https://a.com", "https://b.com"}) {
		t.Errorf("lines = %q", lines)
	}
	if err := AppendBytes(path, []byte("https://c.com\n")); err != nil {
		t.Fatalf("AppendBytes: %v", err)
	}
	lines, _ = ReadLines(path)
	if !reflect.DeepEqual(lines, []string{"https://a.com", "https://b.com", "https://c.com"}) {
		t.Errorf("lines after append = %q", lines)
	}
	info, err := os.Stat(path)
	if err != nil || info.Size() == 0 {
		t.Error("expected non-empty file after appends")
	}
}

func TestSplitBatches(t *testing.T) {
	items := []string{"1", "2", "3", "4", "5"}
	got := SplitBatches(items, 2)
	if len(got) != 3 || len(got[0]) != 2 || len(got[2]) != 1 {
		t.Errorf("SplitBatches = %v", got)
	}
	if got := SplitBatches(nil, 2); got != nil {
		t.Errorf("SplitBatches(nil) = %v, want nil", got)
	}
}

func TestExtFor(t *testing.T) {
	cases := []struct {
		ct, path string
		peek     []byte
		want     string
	}{
		{"text/html; charset=UTF-8", "/user/login", nil, ".html"},
		{"APPLICATION/JSON", "/x", nil, ".json"},
		{"text/csv; charset=ISO-8859-1", "/e.csv", nil, ".csv"},
		{"image/svg+xml", "/img/logo", nil, ".svg"},
		{"", "/img/pic.jpg", nil, ".jpg"},
		{"application/octet-stream", "/img/pic.jpg", nil, ".jpg"},
		{"application/json", "/api/users", nil, ".json"},
		{"text/markdown", "/notes", nil, ".txt"},
		{"application/octet-stream", "/d", []byte("PK\x03\x04rest"), ".zip"},
		{"", "/d", []byte{0x1f, 0x8b, 0x00}, ".gz"},
		{"", "/d", []byte("%PDF-1.7"), ".pdf"},
		{"", "/d", []byte("plain text"), ".dat"},
		{"text/plain", "/x?query=1", nil, ".txt"},
	}
	for _, c := range cases {
		if got := ExtFor(c.ct, c.path, c.peek); got != c.want {
			t.Errorf("ExtFor(%q, %q, %v) = %q, want %q", c.ct, c.path, c.peek, got, c.want)
		}
	}
}
