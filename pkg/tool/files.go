package tool

import (
	"bytes"
	"crypto/sha1"
	"encoding/hex"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

// File path helpers: the output contract lives here, in one place.
// Layout per run directory: lists/ (processed URL lists), findings/
// (analysis results), meta/ (raw tool output for traceability),
// corpus/ (downloaded content mirroring the URL structure).
func (c Config) meta(n string) string    { return filepath.Join(c.RunDir, "meta", n) }
func (c Config) list(n string) string    { return filepath.Join(c.RunDir, "lists", n) }
func (c Config) finding(n string) string { return filepath.Join(c.RunDir, "findings", n) }

func (c Config) AliveMeta() string   { return c.meta("alive-httpx.txt") }
func (c Config) Alive() string       { return c.list("alive.txt") }
func (c Config) PassiveURLs() string { return c.list("passive.txt") }
func (c Config) DiscoveredFast() string {
	return c.list("crawl.txt")
}
func (c Config) RawCrawl() string { return c.meta("katana-crawl-raw.txt") }
func (c Config) DiscoveredHeadless() string {
	return c.list("headless.txt")
}
func (c Config) RawHeadless() string { return c.meta("katana-headless-raw.txt") }
func (c Config) SpaCandidates() string {
	return c.list("spa-candidates.txt")
}
func (c Config) DiscoveredAllUnfiltered() string {
	return c.list("merged-unfiltered.txt")
}
func (c Config) DiscoveredAll() string { return c.list("merged.txt") }
func (c Config) DownloadsJSONL() string {
	return c.meta("fetches.jsonl")
}
func (c Config) RawStoreIndex() string { return c.meta("httpx-store-index.txt") }
func (c Config) RawGau() string        { return c.meta("gau-raw.txt") }
func (c Config) JSURLs() string        { return c.list("js-urls.txt") }
func (c Config) JSFindings() string    { return c.finding("js.jsonl") }
func (c Config) Corpus() string        { return filepath.Join(c.RunDir, "corpus") }

// RawResponsesDir is the raw exchange layer: every exchange httpx stored —
// 2xx and non-2xx alike — is kept here byte-identical, disposable.
func (c Config) RawResponsesDir() string {
	return filepath.Join(c.RunDir, "meta", "responses")
}

// ReadLines returns the non-empty trimmed lines of a file.
func ReadLines(path string) ([]string, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("failed to read %s: %w", path, err)
	}
	var lines []string
	for _, l := range strings.Split(strings.TrimSuffix(string(data), "\n"), "\n") {
		l = strings.TrimSpace(l)
		if l != "" {
			lines = append(lines, l)
		}
	}
	return lines, nil
}

// ReadLinesOrEmpty tolerates a missing file, returning nil (the shell's
// `2>/dev/null || true` greps).
func ReadLinesOrEmpty(path string) []string {
	lines, err := ReadLines(path)
	if err != nil {
		return nil
	}
	return lines
}

// WriteLines creates (or truncates) a file with one line per entry,
// creating parent directories as needed.
func WriteLines(path string, lines []string) error {
	if len(lines) == 0 {
		lines = nil
	}
	data := strings.Join(lines, "\n")
	if len(lines) > 0 {
		data += "\n"
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return fmt.Errorf("failed to create %s: %w", filepath.Dir(path), err)
	}
	if err := os.WriteFile(path, []byte(data), 0o644); err != nil {
		return fmt.Errorf("failed to write %s: %w", path, err)
	}
	return nil
}

// Touch creates an empty file (`touch`), parent dirs included.
func Touch(path string) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return fmt.Errorf("failed to create %s: %w", filepath.Dir(path), err)
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		return fmt.Errorf("failed to touch %s: %w", path, err)
	}
	return f.Close()
}

// AppendBytes appends raw data to a file, creating it and its parent
// directories if needed.
func AppendBytes(path string, data []byte) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return fmt.Errorf("failed to create %s: %w", filepath.Dir(path), err)
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
	if err != nil {
		return fmt.Errorf("failed to append to %s: %w", path, err)
	}
	defer f.Close()
	if _, err := f.Write(data); err != nil {
		return fmt.Errorf("failed to append to %s: %w", path, err)
	}
	return nil
}

// FileNonEmpty reports whether a file exists with size > 0 (phase_done).
func FileNonEmpty(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.Size() > 0
}

// DirExists reports whether a directory exists.
func DirExists(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.IsDir()
}

// HostOf returns the host component of an http(s) URL, "" otherwise
// (shell awk -F/ '{print $3}').
func HostOf(rawURL string) string {
	parts := strings.Split(rawURL, "/")
	if len(parts) < 3 {
		return ""
	}
	return parts[2]
}

// noisePattern matches the shell NOISE_PATTERN (grep -viE).
var noisePattern = regexp.MustCompile(`(?i)(_next/static/chunks/|/dev/std|/proc/self|\.css$|\.woff|\.ttf|\.eot|\.svg$|\.png$|\.jpg$|\.gif$|\.ico$|\.webp$|\.map$)`)

// FilterNoise drops noise URLs. JS URLs are exempt by design — webpack
// chunks can expose API endpoints and app config (README, noise filter).
func FilterNoise(urls []string) []string {
	var kept []string
	for _, u := range urls {
		if noisePattern.MatchString(u) && !IsJSURL(u) {
			continue
		}
		kept = append(kept, u)
	}
	return kept
}

// SanitizeSegment keeps URL path segments safe as file/directory names.
func SanitizeSegment(s string) string {
	s = unsafeSegment.ReplaceAllString(s, "_")
	if s == "" {
		return "_"
	}
	return s
}

var unsafeSegment = regexp.MustCompile(`[^A-Za-z0-9._~-]+`)

// URLTarget maps a fetched URL to its human-navigable corpus location:
// `corpus/{host}/{url-path}/{base}{ext}` — the URL directory
// structure mirrored on disk, the original path segment (or "index") as the
// file name. On collision with a different URL a short URL-hash infix is
// inserted before the extension. The taken map must be shared by the whole
// organization pass; it records target path → source URL.
func URLTarget(corpus, rawURL, ext string, taken map[string]string) string {
	u, err := url.Parse(rawURL)
	if err != nil || u.Host == "" {
		return ""
	}
	host := SanitizeSegment(u.Host)
	parts := strings.Split(strings.TrimPrefix(u.Path, "/"), "/")
	base := "index"
	if u.Path != "" && !strings.HasSuffix(u.Path, "/") && len(parts) > 0 {
		base = SanitizeSegment(parts[len(parts)-1])
		parts = parts[:len(parts)-1]
	}
	var segments []string
	for _, seg := range parts {
		switch seg {
		case "", ".":
			continue
		case "..":
			seg = "_"
		}
		if seg = SanitizeSegment(seg); seg == "" {
			continue
		}
		segments = append(segments, seg)
	}
	// Append the extension unless the segment already carries it (JS URLs
	// keep their original name: /js/app.js → app.js, not app.js.js).
	name := base
	if !strings.EqualFold(filepath.Ext(base), ext) {
		name = base + ext
	}

	dir := filepath.Join(append([]string{corpus, host}, segments...)...)
	target := filepath.Join(dir, name)
	if prev, clash := taken[target]; clash && prev != rawURL {
		sum := sha1.Sum([]byte(rawURL))
		infix := hex.EncodeToString(sum[:])[:8]
		target = filepath.Join(dir, strings.TrimSuffix(name, ext)+"."+infix+ext)
	}
	return target
}

var jsURLPattern = regexp.MustCompile(`(?i)\.js($|\?)`)

// IsJSURL reports whether a URL points at a .js file, including query
// strings (shell grep -iE '\.js($|\?)').
func IsJSURL(u string) bool { return jsURLPattern.MatchString(u) }

var corpusJSPattern = regexp.MustCompile(`(?i)https?://[^"'<> ]+\.js`)

// ExtractCorpusJSURLs finds JS URLs mentioned inside stored response bodies
// (shell grep -rhoiE 'https?://[^"'"'"'<> ]+\.js' over the corpus).
func ExtractCorpusJSURLs(content string) []string {
	return corpusJSPattern.FindAllString(content, -1)
}

// SPAFrameworks matches SPA tech-detect names (shell phase 4c grep).
var SPAFrameworks = regexp.MustCompile(`(?i)React|Vue|Angular|Astro|Next\.js|Nuxt|Svelte|Gatsby`)

// mimeExt maps the Content-Type values worth naming by onto file
// extensions. // ponytail: six-entry-at-a-time map — extend when a run
// surfaces a type the corpus actually stores.
var mimeExt = map[string]string{
	"text/html":              ".html",
	"text/plain":             ".txt",
	"application/json":       ".json",
	"application/javascript": ".js",
	"text/javascript":        ".js",
	"text/css":               ".css",
	"application/xml":        ".xml",
	"text/xml":               ".xml",
	"application/pdf":        ".pdf",
	"application/xhtml+xml":  ".xhtml",
	"text/csv":               ".csv",
	"image/svg+xml":          ".svg",
}

// magicExts maps body leading bytes to extensions, used when no extension
// can be derived from Content-Type or URL.
var magicExts = []struct {
	sig []byte
	ext string
}{
	{[]byte("PK\x03\x04"), ".zip"},
	{[]byte{0x1f, 0x8b}, ".gz"},
	{[]byte("%PDF"), ".pdf"},
	{[]byte("\x89PNG\r\n\x1a\n"), ".png"},
	{[]byte("\xff\xd8\xff"), ".jpg"},
	{[]byte("GIF8"), ".gif"},
	{[]byte("wOF2"), ".woff2"},
	{[]byte("OTTO"), ".otf"},
}

// ExtFor resolves a corpus file's extension so the name describes the
// payload: 1) the server Content-Type when it maps to a known type (MIME
// only — matched before ';' with case ignored); 2) else the URL path's own
// extension; 3) else .txt for text/* types; 4) else a magic-byte sniff of
// peek (the first bytes of the stored body); 5) else .dat.
func ExtFor(contentType, urlPath string, peek []byte) string {
	mt := strings.ToLower(strings.TrimSpace(strings.SplitN(contentType, ";", 2)[0]))
	if ext, ok := mimeExt[mt]; ok {
		return ext
	}
	p := urlPath
	if i := strings.IndexAny(p, "?#"); i >= 0 {
		p = p[:i]
	}
	if ext := filepath.Ext(p); ext != "" {
		return ext
	}
	if strings.HasPrefix(mt, "text/") {
		return ".txt"
	}
	for _, m := range magicExts {
		if bytes.HasPrefix(peek, m.sig) {
			return m.ext
		}
	}
	return ".dat"
}

// TempBatch writes lines to a temp file for tools that take a list file
// (-l/-list). The caller must run cleanup.
func TempBatch(lines []string) (path string, cleanup func(), err error) {
	f, err := os.CreateTemp("", "topo-batch-*")
	if err != nil {
		return "", nil, fmt.Errorf("failed to create batch file: %w", err)
	}
	name := f.Name()
	if _, err := f.WriteString(strings.Join(lines, "\n") + "\n"); err != nil {
		f.Close()
		os.Remove(name)
		return "", nil, fmt.Errorf("failed to write batch file: %w", err)
	}
	if err := f.Close(); err != nil {
		os.Remove(name)
		return "", nil, err
	}
	return name, func() { os.Remove(name) }, nil
}
