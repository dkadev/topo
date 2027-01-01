package cli

import (
	"context"
	"fmt"
	"sort"
	"strings"

	"github.com/dkadev/topo/pkg/aggregator"
	"github.com/dkadev/topo/pkg/tool"
	"github.com/dkadev/topo/pkg/tools/jsluice"
	"github.com/dkadev/topo/pkg/tools/katana"
)

// Phase 4: SPA candidate detection (pure Go, no external tool).
type spaPhase struct{}

func (spaPhase) Name() string      { return "spa-detect" }
func (spaPhase) IsInstalled() bool { return true }
func (spaPhase) Run(ctx context.Context, in tool.Input) (*tool.PhaseResult, error) {
	cfg := in.Cfg
	if cfg.DryRun {
		tool.Logf("DRY-RUN: SPA candidate detection (local analysis)")
		return nil, nil
	}

	candidates := map[string]struct{}{}
	add := func(h string) {
		if h != "" {
			candidates[h] = struct{}{}
		}
	}

	// 4a: hosts with at most SPA_THRESHOLD discovered URLs.
	fast := tool.ReadLinesOrEmpty(cfg.DiscoveredFast())
	fastHosts := map[string]int{}
	for _, u := range fast {
		if h := tool.HostOf(u); h != "" {
			fastHosts[h]++
		}
	}
	for h, c := range fastHosts {
		if c <= tool.SPAThreshold {
			add(h)
		}
	}

	// 4b: alive hosts that produced zero discovered URLs.
	alive := tool.ReadLinesOrEmpty(cfg.Alive())
	var aliveHosts []string
	for _, u := range alive {
		if h := tool.HostOf(u); h != "" {
			aliveHosts = append(aliveHosts, h)
		}
	}
	if len(fast) > 0 {
		for _, h := range aliveHosts {
			if fastHosts[h] == 0 {
				add(h)
			}
		}
	} else if len(alive) > 0 {
		for _, h := range aliveHosts {
			add(h)
		}
	}

	// 4c: SPA frameworks reported by httpx tech-detect.
	meta := tool.ReadLinesOrEmpty(cfg.AliveMeta())
	for _, l := range meta {
		if tool.SPAFrameworks.MatchString(l) {
			if fields := strings.Fields(l); len(fields) > 0 {
				add(tool.HostOf(fields[0]))
			}
		}
	}

	list := make([]string, 0, len(candidates))
	for h := range candidates {
		list = append(list, h)
	}
	sort.Strings(list)
	if err := tool.WriteLines(cfg.SpaCandidates(), list); err != nil {
		return nil, err
	}
	tool.Logf("SPA candidates: %d", len(list))
	return &tool.PhaseResult{Count: len(list)}, nil
}

// runHeadless builds the headless host list (temp file) and runs katana
// -headless.
func runHeadless(ctx context.Context, in tool.Input) (*tool.PhaseResult, error) {
	cfg := in.Cfg

	if cfg.HeadlessAll {
		tool.Logf("Using all alive hosts for headless (--headless-all)")
		res, err := katana.Headless(ctx, in, cfg.Alive())
		if err != nil {
			return nil, err
		}
		if !cfg.DryRun {
			tool.Logf("Headless crawl URLs: %d", res.Count)
		}
		return res, nil
	}

	candidates := tool.ReadLinesOrEmpty(cfg.SpaCandidates())
	urls := make([]string, 0, len(candidates))
	for _, c := range candidates {
		urls = append(urls, "https://"+c)
	}
	tool.Logf("Using %d SPA candidates for headless", len(candidates))

	if cfg.DryRun {
		// Preview only; no host list file is materialized.
		tool.Logf("DRY-RUN: %s", katana.HeadlessCmd("<spa-candidates>", cfg.RawHeadless(), cfg.Workers(tool.KatanaHeadlessConcurrency), cfg.UA(), cfg.ProxyAddr()))
		return nil, nil
	}

	listPath, cleanup, err := tool.TempBatch(urls)
	if err != nil {
		return nil, err
	}
	defer cleanup()

	res, err := katana.Headless(ctx, in, listPath)
	if err != nil {
		return nil, err
	}
	tool.Logf("Headless crawl URLs: %d", res.Count)
	return res, nil
}

// Phase 6: merge all discovered URLs (pure Go, backed by pkg/aggregator).
// the shell aborted when nothing was discovered, so this phase carries that
// abort.
type mergePhase struct{}

func (mergePhase) Name() string      { return "merge" }
func (mergePhase) IsInstalled() bool { return true }
func (mergePhase) Run(ctx context.Context, in tool.Input) (*tool.PhaseResult, error) {
	cfg := in.Cfg
	if cfg.DryRun {
		tool.Logf("DRY-RUN: merge (local dedupe + filtering)")
		return nil, nil
	}

	var fast, headless, passive []string
	var err error
	if fast, err = tool.ReadLines(cfg.DiscoveredFast()); err != nil {
		return nil, err
	}
	if headless, err = tool.ReadLines(cfg.DiscoveredHeadless()); err != nil {
		return nil, err
	}
	if passive, err = tool.ReadLines(cfg.PassiveURLs()); err != nil {
		return nil, err
	}

	// Merge BEFORE noise filtering — JS URLs are extracted in memory from
	// the unfiltered list (kept on disk for debug).
	merged := aggregator.Merge(fast, headless, passive)
	if err := tool.WriteLines(cfg.DiscoveredAllUnfiltered(), merged); err != nil {
		return nil, err
	}

	js := aggregator.ExtractJS(merged)
	tool.Logf("JS URLs preserved for download: %d", len(js))

	filtered := tool.FilterNoise(merged)
	if err := tool.WriteLines(cfg.DiscoveredAll(), filtered); err != nil {
		return nil, err
	}
	if !tool.FileNonEmpty(cfg.DiscoveredAll()) {
		tool.Errorf("No URLs discovered across all phases")
		return nil, fmt.Errorf("no URLs discovered across all phases")
	}
	tool.Logf("Total merged URLs (filtered): %d", len(filtered))
	return &tool.PhaseResult{Count: len(filtered)}, nil
}

// runJSAnalysis implements phase 8 via pkg/tools/jsluice.
func runJSAnalysis(ctx context.Context, in tool.Input) (*tool.PhaseResult, error) {
	cfg := in.Cfg
	if cfg.DryRun {
		tool.Logf("DRY-RUN: JS URL collection + download + jsluice analysis")
		return nil, nil
	}
	n, err := jsluice.Collect(ctx, in)
	if err != nil {
		return nil, err
	}
	tool.Logf("JS files to download (in-scope): %d", n)
	downloaded, err := jsluice.DownloadAndAnalyze(ctx, in)
	if err != nil {
		return nil, err
	}
	tool.Logf("JS files downloaded: %d", downloaded)
	return &tool.PhaseResult{Count: n}, nil
}
