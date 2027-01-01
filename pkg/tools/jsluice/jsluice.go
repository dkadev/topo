// Package jsluice implements phase 8: JS URL collection, bundle download
// (via curl), and jsluice urls analysis.
package jsluice

import (
	"bytes"
	"context"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/dkadev/topo/pkg/aggregator"
	"github.com/dkadev/topo/pkg/tool"
)

// Installed reports whether jsluice is on PATH.
func Installed() bool { return tool.LookPathOK("jsluice") }

// Collect gathers JS URLs from the corpus response bodies, the passive
// list, and the unfiltered merged list (all extracted in memory); writes
// the scoped result to lists/js-urls.txt.
func Collect(ctx context.Context, in tool.Input) (int, error) {
	cfg := in.Cfg
	var urls []string

	if entries, err := walkCorpus(cfg.Corpus()); err == nil {
		urls = append(urls, entries...)
	}
	for _, src := range []string{cfg.PassiveURLs(), cfg.DiscoveredAllUnfiltered()} {
		urls = append(urls, aggregator.ExtractJS(tool.ReadLinesOrEmpty(src))...)
	}

	merged := aggregator.Merge(urls)
	if err := tool.WriteLines(cfg.JSURLs(), merged); err != nil {
		return 0, err
	}
	if _, err := in.Scope.ApplyToFile(cfg.JSURLs()); err != nil {
		return 0, err
	}
	kept, err := tool.ReadLines(cfg.JSURLs())
	if err != nil {
		return 0, err
	}
	return len(kept), nil
}

// walkCorpus extracts JS URLs mentioned in every stored response body.
func walkCorpus(corpus string) ([]string, error) {
	var urls []string
	err := filepath.WalkDir(corpus, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return nil //nolint — missing corpus is not fatal (first run)
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return nil // unreadable file: skip, shell `|| true`
		}
		urls = append(urls, tool.ExtractCorpusJSURLs(string(data))...)
		return nil
	})
	if os.IsNotExist(err) {
		return nil, nil
	}
	return urls, err
}

// DownloadAndAnalyze downloads each in-scope JS URL into the per-host corpus
// directory and, when jsluice is installed, appends extracted JS URLs (jsluice urls).
func DownloadAndAnalyze(ctx context.Context, in tool.Input) (int, error) {
	cfg := in.Cfg
	findings := cfg.JSFindings()

	if cfg.DryRun {
		urls, err := tool.ReadLines(cfg.JSURLs())
		if err != nil {
			return 0, err
		}
		tool.Logf("DRY-RUN: download %d JS file(s) (curl -s --fail --max-time %d -r 0-%d -w '\\n%%{content_type}' <url>)",
			len(urls), tool.CurlMaxTime, cfg.MaxJSSize)
		return 0, nil
	}

	urls, err := tool.ReadLines(cfg.JSURLs())
	if err != nil {
		return 0, err
	}
	if len(urls) == 0 {
		return 0, tool.Touch(findings)
	}

	downloaded := 0
	taken := map[string]string{} // corpus target → source URL
	for _, u := range urls {
		// Cache probe uses the .js name; a URL that turned out non-JS on a
		// previous run is re-fetched (harmless) and re-named honestly.
		cache := tool.URLTarget(cfg.Corpus(), u, ".js", taken)
		if cache == "" {
			continue
		}
		if _, err := os.Stat(cache); err == nil {
			downloaded++ // cached from a previous run
			continue
		}

		cmd := tool.Cmd{Name: "curl", Args: []string{
			"-A", in.Cfg.UA(),
			"-x", in.Cfg.ProxyAddr(),
			"-s", "--fail",
			"--max-time", fmt.Sprint(tool.CurlMaxTime),
			"-r", fmt.Sprintf("0-%d", cfg.MaxJSSize), u,
			"-w", "\n%{content_type}",
		}}
		out, err := in.Exec.Exec(ctx, cmd, tool.JSDownloadTimeout)
		if err != nil || len(out) == 0 {
			continue // HTTP error or empty download: no garbage saved
		}
		// curl -w appends "\n%{content_type}" after the body; split at the
		// last newline of the trailing-trimmed output (curl itself writes
		// no newline after the type, but tolerate one).
		trimmed := bytes.TrimSuffix(out, []byte("\n"))
		body, ct := trimmed, ""
		if i := bytes.LastIndexByte(trimmed, '\n'); i >= 0 {
			body, ct = trimmed[:i], string(trimmed[i+1:])
		}
		if len(body) == 0 {
			continue // HTTP error or empty download: no garbage saved
		}
		target := tool.URLTarget(cfg.Corpus(), u, tool.ExtFor(ct, u, body), taken)
		if target == "" {
			continue
		}
		if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
			return downloaded, fmt.Errorf("failed to create %s: %w", filepath.Dir(target), err)
		}
		if err := os.WriteFile(target, body, 0o644); err != nil {
			return downloaded, fmt.Errorf("failed to write %s: %w", target, err)
		}
		taken[target] = u
		downloaded++

		// Only genuinely-JavaScript saves feed jsluice.
		if !strings.EqualFold(filepath.Ext(target), ".js") {
			continue
		}
		if Installed() {
			res, err := in.Exec.Exec(ctx, tool.Cmd{Name: "jsluice", Args: []string{"urls", target}}, tool.GAUProcessTimeout)
			if err == nil && len(res) > 0 {
				if err := tool.AppendBytes(findings, res); err != nil {
					return downloaded, err
				}
			}
		}
	}

	if !Installed() {
		tool.Warnf("jsluice not installed — skipping JS analysis")
		tool.Warnf("Install: go install github.com/BishopFox/jsluice@latest")
	}
	if !tool.FileNonEmpty(findings) {
		if err := tool.Touch(findings); err != nil {
			return downloaded, err
		}
	}
	return downloaded, nil
}
