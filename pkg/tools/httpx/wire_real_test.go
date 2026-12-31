package httpx

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/dkadev/topo/pkg/tool"
)

// TestDecodeRealStoredExchange decodes an exchange captured by a real run
// (the 20261229 corpus), pinning the decoder to httpx's actual output
// format. Skipped when that run directory is not present.
func TestDecodeRealStoredExchange(t *testing.T) {
	const real = "../../../output/20261229-111603/corpus/example.org/user/login.txt"
	ex, err := os.ReadFile(filepath.FromSlash(real))
	if err != nil {
		t.Skipf("real corpus not present: %v", err)
	}
	body, warn := decodeStoredBody(ex, "https://example.org/user/login", tool.ResponseSizeToSave)
	if warn != "" {
		t.Fatalf("unexpected warning: %q", warn)
	}
	if len(body) == 0 {
		t.Fatal("empty body")
	}
	s := string(body)
	if !strings.HasPrefix(s, "<!DOCTYPE html>") {
		t.Errorf("body should start with the HTML doctype, got %q", s[:40])
	}
	if !strings.HasSuffix(strings.TrimSpace(s), "</html>") {
		t.Errorf("body should end with </html>, got %q", s[len(s)-40:])
	}
	for _, leak := range []string{"\r\n0\r\n", "\r\n2", "Transfer-Encoding: chunked"} {
		if strings.Contains(s, leak) {
			t.Errorf("wire framing leaked into decoded body: %q", leak)
		}
	}
}
