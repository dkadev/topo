package httpx

import (
	"bytes"
	"compress/gzip"
	"fmt"
	"io"
	"strconv"
	"strings"
)

// decodeStoredBody extracts the response body from a stored httpx
// exchange: a request block, a blank line, the response status and headers,
// another blank line, then the body in wire format (chunked framing kept
// exactly as transferred). Bodies are decoded accordingly: chunked framing
// removed, gzip decompressed when Content-Encoding says so, output capped
// at maxBytes. A non-empty warn means the exchange was malformed and the
// post-header bytes were returned as-is — organization never loses data on
// a body it cannot parse.
func decodeStoredBody(exchange []byte, fetchURL string, maxBytes int64) (body []byte, warn string) {
	reqEnd := blankLine(exchange)
	if reqEnd < 0 {
		return nil, "no request/response separator"
	}
	resp := exchange[reqEnd:]
	if !bytes.HasPrefix(bytes.TrimSpace(resp), []byte("HTTP/")) {
		return nil, "response block missing status line"
	}
	hdrEnd := blankLine(resp)
	if hdrEnd < 0 {
		return nil, "no response header/body separator"
	}
	hdr, wire := resp[:hdrEnd], resp[hdrEnd:]

	chunked, contentLen := framing(hdr)
	switch {
	case chunked:
		out, err := dechunk(wire, maxBytes)
		if err != nil {
			return wire, fmt.Sprintf("dechunk failed (%v); kept wire bytes", err)
		}
		body = out
	case contentLen >= 0:
		if int64(len(wire)) < contentLen {
			warn = fmt.Sprintf("body shorter than Content-Length: %d < %d", len(wire), contentLen)
		}
		n := contentLen
		if int64(len(wire)) < n {
			n = int64(len(wire))
		}
		if n > maxBytes {
			n = maxBytes
		}
		body = wire[:n]
	default:
		// No framing: close-delimited body. httpx appends a bare-newline
		// URL trailer after the body; strip it only on an exact match.
		wire = stripURLTrailer(wire, fetchURL)
		if int64(len(wire)) > maxBytes {
			wire = wire[:maxBytes]
		}
		body = wire
	}

	if contentEncoding(hdr) == "gzip" {
		out, err := gunzip(body, maxBytes)
		if err != nil {
			return body, fmt.Sprintf("gunzip failed (%v); kept wire bytes", err)
		}
		body = out
	}
	return body, warn
}

// blankLine returns the byte offset just past the first blank line (""
// CRLF-CRLF or LF-LF), or -1.
func blankLine(data []byte) int {
	if i := bytes.Index(data, []byte("\r\n\r\n")); i >= 0 {
		return i + 4
	}
	if i := bytes.Index(data, []byte("\n\n")); i >= 0 {
		return i + 2
	}
	return -1
}

// framing reports whether the headers announce chunked transfer and, if a
// Content-Length is present, its value (-1 when absent).
func framing(hdr []byte) (chunked bool, contentLen int64) {
	contentLen = -1
	for _, line := range strings.Split(string(hdr), "\n") {
		line = strings.TrimSpace(line)
		name, val, found := strings.Cut(line, ":")
		if !found {
			continue
		}
		switch strings.ToLower(strings.TrimSpace(name)) {
		case "transfer-encoding":
			if strings.Contains(strings.ToLower(val), "chunked") {
				chunked = true
			}
		case "content-length":
			if n, err := strconv.ParseInt(strings.TrimSpace(val), 10, 64); err == nil {
				contentLen = n
			}
		}
	}
	return chunked, contentLen
}

// contentEncoding returns the lowercased Content-Encoding header value
// ("" when absent).
func contentEncoding(hdr []byte) string {
	for _, line := range strings.Split(string(hdr), "\n") {
		name, val, found := strings.Cut(strings.TrimSpace(line), ":")
		if found && strings.EqualFold(strings.TrimSpace(name), "content-encoding") {
			return strings.ToLower(strings.TrimSpace(val))
		}
	}
	return ""
}

// dechunk reassembles a chunk-framed body, tolerating chunk extensions and
// trailers, capping output at maxBytes.
func dechunk(wire []byte, maxBytes int64) ([]byte, error) {
	var out []byte
	i := 0
	for {
		lineEnd := bytes.IndexByte(wire[i:], '\n')
		if lineEnd < 0 {
			return nil, fmt.Errorf("unterminated chunk size at offset %d", i)
		}
		sizeStr := string(wire[i : i+lineEnd])
		sizeStr = strings.TrimSpace(sizeStr)
		if semi := strings.IndexByte(sizeStr, ';'); semi >= 0 {
			sizeStr = sizeStr[:semi] // chunk extension
		}
		size, err := strconv.ParseUint(sizeStr, 16, 64)
		if err != nil {
			return nil, fmt.Errorf("bad chunk size %q", sizeStr)
		}
		i += lineEnd + 1
		if size == 0 {
			break // trailers and final CRLF ignored
		}
		remaining := maxBytes - int64(len(out))
		if remaining <= 0 {
			break
		}
		if int64(size) > remaining {
			size = uint64(remaining)
		}
		if i+int(size) > len(wire) {
			return nil, fmt.Errorf("chunk of %d bytes overruns body", size)
		}
		out = append(out, wire[i:i+int(size)]...)
		i += int(size)
		if bytes.HasPrefix(wire[i:], []byte("\r\n")) {
			i += 2
		} else if i < len(wire) && wire[i] == '\n' {
			i++
		}
	}
	if int64(len(out)) > maxBytes {
		out = out[:maxBytes]
	}
	return out, nil
}

// gunzip decompresses a gzip body, capping output at maxBytes.
func gunzip(body []byte, maxBytes int64) ([]byte, error) {
	zr, err := gzip.NewReader(bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	defer zr.Close()
	out, err := io.ReadAll(io.LimitReader(zr, maxBytes))
	if err != nil {
		return nil, err
	}
	return out, nil
}

// stripURLTrailer removes httpx's bare-newline URL trailer from a body,
// only when the file ends exactly with the separator plus this URL.
func stripURLTrailer(wire []byte, fetchURL string) []byte {
	if fetchURL == "" {
		return wire
	}
	for _, sep := range []string{"\n\n\n", "\n\n"} {
		suf := []byte(sep + fetchURL)
		if bytes.HasSuffix(wire, suf) {
			return wire[:len(wire)-len(suf)]
		}
	}
	return wire
}
