// Package scope implements the pipeline's core safety property: only the
// input root domains and their subdomains may appear in any output.
package scope

import (
	"sort"
	"strings"

	"github.com/dkadev/topo/pkg/tool"
)

// Engine holds the scope root set derived from the input domains.
type Engine struct {
	roots map[string]struct{}
}

// RootOf reduces a host to its last two labels (shell scope_build:
// email.example.com → example.com).
func RootOf(host string) string {
	host = strings.TrimSuffix(host, ".")
	parts := strings.Split(host, ".")
	if len(parts) < 2 {
		return host
	}
	return parts[len(parts)-2] + "." + parts[len(parts)-1]
}

// NewEngine derives deduplicated roots from raw input lines. Empty lines are
// skipped; carriage returns are already stripped by the source reader.
func NewEngine(domains []string) *Engine {
	roots := make(map[string]struct{})
	for _, d := range domains {
		d = strings.TrimSpace(d)
		if d == "" {
			continue
		}
		roots[RootOf(d)] = struct{}{}
	}
	return &Engine{roots: roots}
}

// Len returns the number of distinct scope roots.
func (e *Engine) Len() int { return len(e.roots) }

// Roots returns the enforced root domains, sorted for stable output.
func (e *Engine) Roots() []string {
	out := make([]string, 0, len(e.roots))
	for r := range e.roots {
		out = append(out, r)
	}
	sort.Strings(out)
	return out
}

// Filter keeps only URLs whose host root is in scope. Lines that are not
// http(s) URLs are dropped, matching the shell awk filter. It returns the
// kept lines and the number removed.
func (e *Engine) Filter(urls []string) (kept []string, removed int) {
	for _, u := range urls {
		if !strings.HasPrefix(u, "http://") && !strings.HasPrefix(u, "https://") {
			removed++
			continue
		}
		host := tool.HostOf(u)
		root := RootOf(host)
		if _, ok := e.roots[root]; ok {
			kept = append(kept, u)
		} else {
			removed++
		}
	}
	return kept, removed
}

// ApplyToFile filters the URL file at path in place. A missing or empty
// file is a no-op (shell `-s` guard). When the filter would remove
// every URL it warns loudly and leaves the original file untouched
// (possible scope misconfiguration). Returns the kept URL count.
func (e *Engine) ApplyToFile(path string) (int, error) {
	lines := tool.ReadLinesOrEmpty(path)
	if len(lines) == 0 || len(e.roots) == 0 {
		return len(lines), nil
	}
	kept, removed := e.Filter(lines)
	if len(kept) == 0 {
		tool.Warnf("Scope filter removed ALL URLs from %s — check scope_roots", path)
		return 0, nil
	}
	if removed > 0 {
		tool.Logf("  Scope filter: %d → %d URLs (removed %d out-of-scope)", len(lines), len(kept), removed)
	}
	return len(kept), tool.WriteLines(path, kept)
}
