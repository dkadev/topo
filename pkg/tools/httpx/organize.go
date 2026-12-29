package httpx

import (
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	"github.com/dkadev/topo/pkg/tool"
)

// corpusEntry is one httpx_downloads.jsonl record we care about.
type corpusEntry struct {
	URL                string `json:"url"`
	StatusCode         int    `json:"status_code"`
	StoredResponsePath string `json:"stored_response_path"`
}

// hashBodyName matches httpx's body-hash filenames (sha1 hex, optional _N
// before the extension) so orphaned leftovers can be swept.
var hashBodyName = regexp.MustCompile(`^[0-9a-f]{64}(_\d+)?\.txt$`)

// OrganizeCorpus turns httpx's hash-named store into a human-navigable
// corpus: non-2xx bodies are deleted (403/404/redirect/5xx noise), 2xx
// bodies move to their URL-mirrored path with readable names, and
// corpus/response/index.txt becomes a file→URL index. It is idempotent and
// safe to run after an interrupted fetch: bodies are also recovered from
// httpx's own index.txt, and unmapped hash-named leftovers are swept.
func OrganizeCorpus(cfg tool.Config) error {
	taken := map[string]string{} // target path → source URL
	type indexed struct{ path, url string }
	var kept []indexed
	removed := 0
	processed := map[string]bool{} // stored paths already handled

	handle := func(src, rawURL string, status int) {
		if src == "" || processed[src] {
			return
		}
		processed[src] = true
		if status < 200 || status > 299 {
			if err := os.Remove(src); err == nil {
				removed++
			}
			return
		}
		target := tool.URLTarget(cfg.Corpus(), rawURL, ".txt", taken)
		if target == "" {
			return
		}
		if err := moveStored(src, target); err != nil {
			tool.Warnf("corpus: could not organize %s: %v", src, err)
			return
		}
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
			handle(e.StoredResponsePath, e.URL, e.StatusCode)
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
			if processed[src] {
				continue
			}
			handle(src, middleURL(line), statusFromParens(line))
		}
	}

	// 3. Sweep unmapped hash-named leftovers (orphans whose URL is unknown)
	// and drop httpx's response/ layer — organized bodies live directly
	// under corpus/.
	filepath.WalkDir(cfg.Corpus(), func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || processed[path] {
			return nil
		}
		if hashBodyName.MatchString(d.Name()) {
			if err := os.Remove(path); err == nil {
				removed++
			}
		}
		return nil
	})
	_ = os.RemoveAll(filepath.Join(cfg.Corpus(), "response"))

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
	if removed > 0 || len(kept) > 0 {
		tool.Logf("  Corpus: %d readable file(s), %d noise file(s) removed", len(kept), removed)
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

func moveStored(src, dst string) error {
	if _, err := os.Stat(src); err != nil {
		return nil // already organized (duplicate entry)
	}
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return err
	}
	return os.Rename(src, dst)
}
