package httpx

import (
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/dkadev/topo/pkg/tool"
)

// corpusEntry is one httpx_downloads.jsonl record we care about.
type corpusEntry struct {
	URL                string `json:"url"`
	StatusCode         int    `json:"status_code"`
	StoredResponsePath string `json:"stored_response_path"`
	ContentType        string `json:"content_type"`
}

// OrganizeCorpus turns httpx's stored exchanges into a human-navigable
// corpus plus a raw layer. Every stored exchange — 2xx and non-2xx alike —
// is kept byte-identical under meta/responses/ (nothing is deleted);
// 2xx bodies are decoded from httpx's wire format and written to
// corpus/{host}/{url-path}/ mirroring the URL structure with readable
// names and an extension resolved by tool.ExtFor. It is idempotent and
// safe to run after an interrupted fetch: bodies are also recovered from
// httpx's own index.txt.
func OrganizeCorpus(cfg tool.Config) error {
	taken := map[string]string{} // target path → source URL
	type indexed struct{ path, url string }
	var kept []indexed
	processed := map[string]bool{} // stored paths already handled

	// Previous index (before rewrite): lets a re-organization keep files
	// whose stored source an earlier pass already consumed (resume).
	prevIndex := map[string]string{} // url → corpus-relative path
	if b, err := os.ReadFile(filepath.Join(cfg.Corpus(), "index.txt")); err == nil {
		for _, line := range strings.Split(strings.TrimSuffix(string(b), "\n"), "\n") {
			if rel, url, ok := strings.Cut(line, "\t"); ok && rel != "" {
				prevIndex[url] = rel
			}
		}
	}

	handle := func(src, rawURL string, status int, contentType string) {
		if src == "" || processed[src] {
			return
		}
		processed[src] = true
		if status < 200 || status > 299 {
			return // the raw exchange reaches the raw layer below
		}
		data, err := os.ReadFile(src)
		if err != nil {
			// Stored source already consumed by an earlier pass: keep the
			// previously organized file when it still exists.
			if rel, ok := prevIndex[rawURL]; ok {
				abs := filepath.Join(cfg.Corpus(), rel)
				if info, serr := os.Stat(abs); serr == nil && info.Size() > 0 {
					taken[abs] = rawURL
					kept = append(kept, indexed{path: abs, url: rawURL})
				}
			}
			return
		}
		body, warn := decodeStoredBody(data, rawURL, tool.ResponseSizeToSave)
		if warn != "" {
			tool.Warnf("corpus: %s: %v", src, warn)
		}
		peek := body
		if len(peek) > 512 {
			peek = peek[:512]
		}
		target := tool.URLTarget(cfg.Corpus(), rawURL, tool.ExtFor(contentType, rawURL, peek), taken)
		if target == "" {
			return
		}
		if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
			tool.Warnf("corpus: could not create %s: %v", filepath.Dir(target), err)
			return
		}
		if info, serr := os.Stat(target); serr != nil || info.Size() == 0 {
			if err := os.WriteFile(target, body, 0o644); err != nil {
				tool.Warnf("corpus: could not organize %s: %v", src, err)
				return
			}
		} // else: already organized (resume) — keep the existing file
		taken[target] = rawURL
		kept = append(kept, indexed{path: target, url: rawURL})
	}

	// 1. Authoritative source: this run's JSONL metadata.
	if jsonl, err := os.ReadFile(cfg.DownloadsJSONL()); err == nil {
		for _, line := range strings.Split(strings.TrimSuffix(string(jsonl), "\n"), "\n") {
			line = strings.TrimSpace(line)
			if line == "" {
				continue
			}
			var e corpusEntry
			if err := json.Unmarshal([]byte(line), &e); err != nil {
				continue // tolerate malformed lines
			}
			handle(e.StoredResponsePath, e.URL, e.StatusCode, e.ContentType)
		}
	}

	// 2. Recover from httpx's own index.txt (covers interrupted runs whose
	// JSONL is partial): "<file> <url> (<status text>)". A raw copy is kept
	// in meta/ for traceability before the file is replaced.
	httpxIndex := filepath.Join(cfg.Corpus(), "response", "index.txt")
	if idx, err := os.ReadFile(httpxIndex); err == nil {
		_ = os.WriteFile(cfg.RawStoreIndex(), idx, 0o644)
		for _, line := range strings.Split(string(idx), "\n") {
			line = strings.TrimSpace(line)
			if line == "" || !strings.Contains(line, " ") {
				continue
			}
			fields := strings.Fields(line)
			src := fields[0]
			if !filepath.IsAbs(src) {
				src = filepath.Join(cfg.Corpus(), "response", src)
			}
			if processed[src] {
				continue
			}
			handle(src, middleURL(line), statusFromParens(line), "")
		}
	}

	// 3. Relocate every stored exchange — 2xx raw copy, non-2xx, and
	// orphaned hash-named leftovers — to the raw layer untouched. Nothing
	// is deleted; httpx's response/ layer is then dropped. Exchanges are
	// full HTTP messages, so they are named .http on the way in; the
	// relocated index keeps its name (it is an index, not an exchange).
	rawDir := cfg.RawResponsesDir()
	rawKept := 0
	respLayer := filepath.Join(cfg.Corpus(), "response")
	filepath.WalkDir(respLayer, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return nil
		}
		rel, rerr := filepath.Rel(respLayer, path)
		if rerr != nil {
			rel = d.Name()
		}
		dst := filepath.Join(rawDir, rel)
		if d.Name() != "index.txt" && strings.HasSuffix(dst, ".txt") {
			dst = strings.TrimSuffix(dst, ".txt") + ".http"
		}
		if merr := os.MkdirAll(filepath.Dir(dst), 0o755); merr == nil {
			if rerr := os.Rename(path, dst); rerr == nil {
				rawKept++
			}
		}
		return nil
	})
	_ = os.RemoveAll(respLayer)

	// The raw layer's own index keeps pointing at the renamed files.
	rawIndex := filepath.Join(rawDir, "index.txt")
	if b, err := os.ReadFile(rawIndex); err == nil && strings.Contains(string(b), ".txt") {
		var isb strings.Builder
		for _, line := range strings.Split(strings.TrimSuffix(string(b), "\n"), "\n") {
			line = strings.TrimSpace(line)
			if line == "" {
				continue
			}
			if first, rest, ok := strings.Cut(line, " "); ok && strings.HasSuffix(first, ".txt") {
				line = strings.TrimSuffix(first, ".txt") + ".http " + rest
			}
			isb.WriteString(line)
			isb.WriteString("\n")
		}
		_ = os.WriteFile(rawIndex, []byte(isb.String()), 0o644)
	}

	// Rewrite corpus/index.txt as a human-readable file→URL index.
	respDir := cfg.Corpus()
	if err := os.MkdirAll(respDir, 0o755); err != nil {
		return fmt.Errorf("failed to create corpus dir: %w", err)
	}
	var sb strings.Builder
	for _, k := range kept {
		rel, err := filepath.Rel(cfg.Corpus(), k.path)
		if err != nil {
			rel = k.path
		}
		fmt.Fprintf(&sb, "%s\t%s\n", rel, k.url)
	}
	if err := os.WriteFile(filepath.Join(respDir, "index.txt"), []byte(sb.String()), 0o644); err != nil {
		return fmt.Errorf("failed to rewrite corpus index: %w", err)
	}
	if rawKept > 0 || len(kept) > 0 {
		tool.Logf("  Corpus: %d readable file(s), %d raw exchange(s) retained in meta/responses", len(kept), rawKept)
	}
	return nil
}

// middleURL extracts the URL from an httpx index line: file URL (status).
// URLs may contain spaces, so everything between the file path and the
// trailing parenthesized status is the URL.
func middleURL(line string) string {
	open := strings.LastIndex(line, " (")
	if open < 0 {
		return ""
	}
	rest := strings.TrimSpace(line[len(firstField(line)):open])
	return rest
}

func firstField(line string) string {
	if i := strings.IndexAny(line, " \t"); i >= 0 {
		return line[:i]
	}
	return line
}

func statusFromParens(line string) int {
	open := strings.LastIndex(line, "(")
	close := strings.LastIndex(line, ")")
	if open < 0 || close <= open {
		return 0
	}
	fields := strings.Fields(line[open+1 : close])
	if len(fields) == 0 {
		return 0
	}
	code, err := strconv.Atoi(fields[0])
	if err != nil {
		return 0
	}
	return code
}
