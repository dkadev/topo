package tool

import (
	"path/filepath"
	"strings"
	"testing"
)

func TestURLTargetMirrorsPath(t *testing.T) {
	taken := map[string]string{}
	cases := [][3]string{
		{"https://example.net/", "index.txt"},
		{"https://example.net", "index.txt"},
		{"https://example.net/contacto", "contacto.txt"},
		{"https://example.net/contacto/", filepath.Join("contacto", "index.txt")},
		{"https://example.net/blog/post/1", filepath.Join("blog", "post", "1.txt")},
		{"https://example.net/js/app.js", filepath.Join("js", "app.js.txt")},
	}
	for _, c := range cases {
		got := URLTarget("/corpus", c[0], ".txt", taken)
		want := filepath.Join("/corpus", "example.net", c[1])
		if got != want {
			t.Errorf("URLTarget(%q) = %q, want %q", c[0], got, want)
		}
	}
}

func TestURLTargetSanitizesSegments(t *testing.T) {
	got := URLTarget("/corpus", "https://h.com/.cm4all/widgetres.php/show?x=1", ".txt", map[string]string{})
	// query is not part of the path; unsafe chars in segments become "_"
	if !strings.HasPrefix(filepath.Base(got), "show") {
		t.Errorf("base = %q, want show*.txt", filepath.Base(got))
	}
	if strings.Contains(got, "?") || strings.Contains(got, "..") {
		t.Errorf("unsafe chars leaked: %q", got)
	}
}

func TestURLTargetCollisionSuffixes(t *testing.T) {
	taken := map[string]string{}
	a := URLTarget("/corpus", "https://h.com/app?v=1", ".txt", taken)
	taken[a] = "https://h.com/app?v=1"
	b := URLTarget("/corpus", "https://h.com/app?v=2", ".txt", taken)
	if a == b {
		t.Errorf("collision produced identical targets: %q", a)
	}
	if !strings.Contains(filepath.Base(b), ".") || filepath.Ext(b) != ".txt" {
		t.Errorf("suffixed name malformed: %q", b)
	}
	// Same URL twice must NOT be treated as a collision.
	c := URLTarget("/corpus", "https://h.com/app?v=1", ".txt", taken)
	if c != a {
		t.Errorf("same URL remapped: %q != %q", c, a)
	}
}

func TestURLTargetRejectsNonURL(t *testing.T) {
	if got := URLTarget("/corpus", "notaurl", ".txt", map[string]string{}); got != "" {
		t.Errorf("URLTarget(notaurl) = %q, want empty", got)
	}
}
