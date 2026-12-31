package httpx

import (
	"bytes"
	"compress/gzip"
	"strconv"
	"strings"
	"testing"
)

// buildExchange mirrors httpx's stored format: raw wire conversation
// (CRLF endings) followed by a bare-newline URL trailer.
func buildExchange(preamble, wireBody, fetchURL string) []byte {
	return []byte(preamble + wireBody + "\n\n\n" + fetchURL)
}

func chunkedBody(chunks ...string) string {
	var sb strings.Builder
	for _, c := range chunks {
		sb.WriteString(strconv.FormatInt(int64(len(c)), 16))
		sb.WriteString("\r\n")
		sb.WriteString(c)
		sb.WriteString("\r\n")
	}
	sb.WriteString("0\r\n\r\n")
	return sb.String()
}

func TestDecodeStoredBodyChunked(t *testing.T) {
	ex := buildExchange(
		"GET /p HTTP/1.1\r\nHost: h\r\n\r\nHTTP/1.1 200 OK\r\nTransfer-Encoding: chunked\r\n\r\n",
		chunkedBody("hello", " wo"),
		"https://h/p")
	got, warn := decodeStoredBody(ex, "https://h/p", 1<<20)
	if got == nil || warn != "" {
		t.Fatalf("warn = %q", warn)
	}
	if string(got) != "hello wo" {
		t.Errorf("body = %q, want %q", got, "hello wo")
	}
	if strings.Contains(string(got), "0\r\n") || strings.Contains(string(got), "https://h/p") {
		t.Errorf("chunk framing or trailer leaked: %q", got)
	}
}

func TestDecodeStoredBodyContentLength(t *testing.T) {
	ex := buildExchange(
		"GET /p HTTP/1.1\r\nHost: h\r\n\r\nHTTP/1.1 200 OK\r\nContent-Length: 5\r\n\r\n",
		"hello",
		"https://h/p")
	got, warn := decodeStoredBody(ex, "https://h/p", 1<<20)
	if warn != "" {
		t.Fatalf("warn = %q", warn)
	}
	if string(got) != "hello" {
		t.Errorf("body = %q, want %q (trailer must be excluded)", got, "hello")
	}
}

func TestDecodeStoredBodyNoFraming(t *testing.T) {
	ex := buildExchange(
		"GET /p HTTP/1.1\r\nHost: h\r\n\r\nHTTP/1.1 200 OK\r\nConnection: close\r\n\r\n",
		"raw-body-data",
		"https://h/p")
	got, warn := decodeStoredBody(ex, "https://h/p", 1<<20)
	if warn != "" {
		t.Fatalf("warn = %q", warn)
	}
	if string(got) != "raw-body-data" {
		t.Errorf("body = %q, want %q", got, "raw-body-data")
	}
}

func TestDecodeStoredBodyGzip(t *testing.T) {
	var buf bytes.Buffer
	zw := gzip.NewWriter(&buf)
	if _, err := zw.Write([]byte("payload-data")); err != nil {
		t.Fatal(err)
	}
	zw.Close()
	ex := buildExchange(
		"GET /p HTTP/1.1\r\nHost: h\r\n\r\nHTTP/1.1 200 OK\r\nContent-Encoding: gzip\r\nContent-Length: "+strconv.Itoa(len(buf.String()))+"\r\n\r\n",
		buf.String(),
		"https://h/p")
	got, warn := decodeStoredBody(ex, "https://h/p", 1<<20)
	if warn != "" {
		t.Fatalf("warn = %q", warn)
	}
	if string(got) != "payload-data" {
		t.Errorf("body = %q, want %q", got, "payload-data")
	}
}

func TestDecodeStoredBodyBadChunkFailSoft(t *testing.T) {
	wire := "zz\r\nnot-hex\r\n0\r\n\r\n"
	ex := buildExchange(
		"GET /p HTTP/1.1\r\nHost: h\r\n\r\nHTTP/1.1 200 OK\r\nTransfer-Encoding: chunked\r\n\r\n",
		wire,
		"https://h/p")
	got, warn := decodeStoredBody(ex, "https://h/p", 1<<20)
	if warn == "" {
		t.Fatal("expected a warning for malformed chunking")
	}
	// Fail-soft keeps the raw wire bytes (trailer included) untouched.
	if want := wire + "\n\n\nhttps://h/p"; string(got) != want {
		t.Errorf("fail-soft body = %q, want raw wire %q", got, want)
	}
}

