// Package gau wraps the gau binary for phase 2 (passive URL discovery).
package gau

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/dkadev/topo/pkg/tool"
)

// Installed reports whether gau is on PATH.
func Installed() bool { return tool.LookPathOK("gau") }

// PassiveCmd builds the phase 2 invocation; input arrives on stdin.
func PassiveCmd() tool.Cmd {
	return tool.Cmd{Name: "gau", Args: []string{"--threads", fmt.Sprint(tool.GAUThreads)}}
}

// Passive runs passive URL discovery over the input domains. gau reads the
// domain list on stdin; raw output goes to meta/gau-raw.txt, the
// scope-filtered list to lists/passive.txt.
func Passive(ctx context.Context, in tool.Input) (*tool.PhaseResult, error) {
	cfg := in.Cfg
	raw := cfg.RawGau()
	out := cfg.PassiveURLs()

	if cfg.DryRun {
		logPlan(in)
		return nil, nil
	}

	if !Installed() {
		tool.Warnf("gau not installed — skipping passive discovery")
		tool.Warnf("Install: go install github.com/lc/gau/v2/cmd/gau@latest")
		if err := tool.Touch(raw); err != nil {
			return nil, err
		}
		if err := tool.Touch(out); err != nil {
			return nil, err
		}
		return &tool.PhaseResult{Count: 0}, nil
	}

	if len(in.Domains) > cfg.BatchSize {
		tool.Logf("Splitting gau into batches of %d...", cfg.BatchSize)
		if err := tool.WriteLines(raw, nil); err != nil {
			return nil, err
		}
		for i, batch := range tool.SplitBatches(in.Domains, cfg.BatchSize) {
			tool.Logf("  gau batch %d: %d domains", i+1, len(batch))
			res, err := runBatch(ctx, in, batch)
			if err != nil {
				tool.Warnf("gau failed — check network: %v", err)
			}
			if err := tool.AppendBytes(raw, res); err != nil {
				return nil, err
			}
			time.Sleep(tool.SleepAlive * time.Second)
		}
	} else {
		res, err := runBatch(ctx, in, in.Domains)
		if err != nil {
			tool.Warnf("gau failed — check network: %v", err)
		}
		if err := tool.WriteLines(raw, splitLines(res)); err != nil {
			return nil, err
		}
	}

	// Scope filter into the processed list; JS URLs are derived in memory
	// during phase 8.
	lines := tool.ReadLinesOrEmpty(raw)
	kept, _ := in.Scope.Filter(lines)
	if err := tool.WriteLines(out, kept); err != nil {
		return nil, err
	}
	tool.Logf("Passive URLs: %d (raw: %d)", len(kept), len(lines))
	return &tool.PhaseResult{Count: len(kept)}, nil
}

func runBatch(ctx context.Context, in tool.Input, batch []string) ([]byte, error) {
	return in.Exec.ExecStdin(ctx, PassiveCmd(), []byte(strings.Join(batch, "\n")+"\n"), tool.GAUProcessTimeout)
}

func logPlan(in tool.Input) {
	if len(in.Domains) > in.Cfg.BatchSize {
		batches := tool.SplitBatches(in.Domains, in.Cfg.BatchSize)
		tool.Logf("Splitting gau into batches of %d...", in.Cfg.BatchSize)
		for i := range batches {
			tool.Logf("DRY-RUN: %s < domains (batch %d/%d)", PassiveCmd(), i+1, len(batches))
		}
		return
	}
	in.Exec.Exec(context.Background(), PassiveCmd(), 0)
}

func splitLines(data []byte) []string {
	var lines []string
	for _, l := range strings.Split(strings.TrimSuffix(string(data), "\n"), "\n") {
		if l = strings.TrimSpace(l); l != "" {
			lines = append(lines, l)
		}
	}
	return lines
}
