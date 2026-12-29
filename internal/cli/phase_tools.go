package cli

import (
	"context"
	"fmt"

	"github.com/dkadev/topo/pkg/tool"
	"github.com/dkadev/topo/pkg/tools/gau"
	"github.com/dkadev/topo/pkg/tools/httpx"
	"github.com/dkadev/topo/pkg/tools/katana"
)

// Phase 1: alive host detection. the shell aborted the run when no host is
// alive, so this phase carries that abort.
type alivePhase struct{}

func (alivePhase) Name() string      { return "alive" }
func (alivePhase) IsInstalled() bool { return tool.LookPathOK("httpx") }
func (alivePhase) Run(ctx context.Context, in tool.Input) (*tool.PhaseResult, error) {
	res, err := httpx.Alive(ctx, in)
	if err != nil {
		return nil, err
	}
	if !in.Cfg.DryRun && !tool.FileNonEmpty(in.Cfg.Alive()) {
		tool.Errorf("No alive hosts found")
		return nil, fmt.Errorf("no alive hosts found")
	}
	if !in.Cfg.DryRun {
		tool.Logf("Alive hosts: %d", res.Count)
	}
	return res, nil
}

// Phase 2: passive URL discovery.
type passivePhase struct{}

func (passivePhase) Name() string      { return "passive" }
func (passivePhase) IsInstalled() bool { return gau.Installed() }
func (passivePhase) Run(ctx context.Context, in tool.Input) (*tool.PhaseResult, error) {
	return gau.Passive(ctx, in)
}

// Phase 3: non-headless crawl.
type crawlPhase struct{}

func (crawlPhase) Name() string      { return "crawl" }
func (crawlPhase) IsInstalled() bool { return tool.LookPathOK("katana") }
func (crawlPhase) Run(ctx context.Context, in tool.Input) (*tool.PhaseResult, error) {
	res, err := katana.Fast(ctx, in)
	if err != nil {
		return nil, err
	}
	if !in.Cfg.DryRun && !tool.FileNonEmpty(in.Cfg.DiscoveredFast()) {
		tool.Warnf("Fast crawl produced no results")
		if err := tool.Touch(in.Cfg.DiscoveredFast()); err != nil {
			return nil, err
		}
	} else if !in.Cfg.DryRun {
		tool.Logf("Fast crawl URLs: %d", res.Count)
	}
	return res, nil
}

// Phase 5: headless crawl on SPA candidates.
type headlessPhase struct{}

func (headlessPhase) Name() string      { return "headless" }
func (headlessPhase) IsInstalled() bool { return tool.LookPathOK("katana") }
func (headlessPhase) Run(ctx context.Context, in tool.Input) (*tool.PhaseResult, error) {
	return runHeadless(ctx, in)
}

// Phase 7: response storage.
type responsesPhase struct{}

func (responsesPhase) Name() string      { return "responses" }
func (responsesPhase) IsInstalled() bool { return tool.LookPathOK("httpx") }
func (responsesPhase) Run(ctx context.Context, in tool.Input) (*tool.PhaseResult, error) {
	return httpx.StoreResponses(ctx, in)
}

// Phase 8: JS extraction and analysis.
type jsPhase struct{}

func (jsPhase) Name() string      { return "js-analysis" }
func (jsPhase) IsInstalled() bool { return tool.LookPathOK("curl") }
func (jsPhase) Run(ctx context.Context, in tool.Input) (*tool.PhaseResult, error) {
	return runJSAnalysis(ctx, in)
}
