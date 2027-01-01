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
// threads is the resolved worker count (see tool.Config.Workers).
func PassiveCmd(threads int, proxy string) tool.Cmd {
	args := []string{"--threads", fmt.Sprint(threads)}
	if proxy != "" {
		args = append(args, "-p", proxy)
	}
	return tool.Cmd{Name: "gau", Args: args}
}

// Passive runs passive URL discovery over the input domains. gau reads the
// domain list on stdin; raw output goes to meta/gau-raw.txt, the
// scope-filtered list to lists/passive.txt.
func Passive(ctx context.Context, in tool.Input) (*tool.PhaseResult, error) {
	cfg := in.Cfg
	raw := cfg.RawGau()
	out := cfg.PassiveURLs()
	threads := cfg.Workers(tool.GAUThreads)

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
			res, err := runBatch(ctx, in, batch, threads)
			if err != nil {
				tool.Warnf("gau failed — check network: %v", err)
			}
			if err := tool.AppendBytes(raw, res); err != nil {
				return nil, err
			}
			time.Sleep(tool.SleepAlive * time.Second)
		}
	} else {
		res, err := runBatch(ctx, in, in.Domains, threads)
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

func runBatch(ctx context.Context, in tool.Input, batch []string, threads int) ([]byte, error) {
	proxy := in.Cfg.ProxyAddr()
	return in.Exec.ExecStdin(ctx, PassiveCmd(threads, proxy), []byte(strings.Join(batch, "\n")+"\n"), tool.GAUProcessTimeout)
}

func logPlan(in tool.Input) {
	threads := in.Cfg.Workers(tool.GAUThreads)
	proxy := in.Cfg.ProxyAddr()
	if len(in.Domains) > in.Cfg.BatchSize {
		batches := tool.SplitBatches(in.Domains, in.Cfg.BatchSize)
		tool.Logf("Splitting gau into batches of %d...", in.Cfg.BatchSize)
		for i := range batches {
			tool.Logf("DRY-RUN: %s < domains (batch %d/%d)", PassiveCmd(threads, proxy), i+1, len(batches))
		}
		return
	}
	in.Exec.Exec(context.Background(), PassiveCmd(threads, proxy), 0)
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
