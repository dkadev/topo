package source

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func TestReadStripsCRLF(t *testing.T) {
	path := filepath.Join(t.TempDir(), "domains.txt")
	if err := os.WriteFile(path, []byte("a.example.com\r\nb.example.com\nc.example.com"), 0o644); err != nil {
		t.Fatal(err)
	}
	file, err := Read(path)
	if err != nil {
		t.Fatalf("Read: %v", err)
	}
	want := []string{"a.example.com", "b.example.com", "c.example.com"}
	if !reflect.DeepEqual(file.Lines, want) {
		t.Errorf("lines = %q, want %q", file.Lines, want)
	}
	if file.Path != path {
		t.Errorf("path = %q, want %q", file.Path, path)
	}
}

func TestReadMissingFile(t *testing.T) {
	if _, err := Read(filepath.Join(t.TempDir(), "missing.txt")); err == nil {
		t.Error("expected error for missing file")
	}
}
