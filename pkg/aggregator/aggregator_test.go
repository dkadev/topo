package aggregator

import (
	"reflect"
	"testing"
)

func TestMergeDedupesAndVersionSorts(t *testing.T) {
	got := Merge(
		[]string{"https://a.com/b", "", "https://a.com/a"},
		[]string{"https://a.com/b", "https://a.com/v10", "https://a.com/v2"},
	)
	want := []string{
		"https://a.com/a",
		"https://a.com/b",
		"https://a.com/v2",
		"https://a.com/v10", // version sort: v2 before v10
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("Merge = %q, want %q", got, want)
	}
}

func TestVersionLess(t *testing.T) {
	cases := [][2]string{
		{"x/v2", "x/v10"},
		{"a", "b"},
		{"a", "a1"},
		{"chunk.2", "chunk.11"},
	}
	for _, c := range cases {
		if !versionLess(c[0], c[1]) {
			t.Errorf("versionLess(%q, %q) = false", c[0], c[1])
		}
		if versionLess(c[1], c[0]) {
			t.Errorf("versionLess(%q, %q) = true (asymmetry)", c[1], c[0])
		}
	}
}

func TestExtractJS(t *testing.T) {
	in := []string{
		"https://a.com/app.js",
		"https://a.com/app.js?v=2",
		"https://a.com/APP.JS",
		"https://a.com/page",
		"https://a.com/app.jsa",
	}
	want := []string{"https://a.com/app.js", "https://a.com/app.js?v=2", "https://a.com/APP.JS"}
	if got := ExtractJS(in); !reflect.DeepEqual(got, want) {
		t.Errorf("ExtractJS = %q, want %q", got, want)
	}
}
