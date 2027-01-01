// Package katana wraps the katana binary for phase 3 (fast crawl) and
// phase 5 (headless crawl).
package katana

import (
	"context"
	"fmt"
	"time"

	"github.com/dkadev/topo/pkg/tool"
)

// FastCmd builds the phase 3 invocation. An empty outputPath means batch
// mode (stdout appended by the caller).
func FastCmd(listPath, outputPath string, concurrency, rate, depth int, ua, proxy string) tool.Cmd {
	args := []string{
		"-list", listPath,
		"-silent",
		"-known-files", "all",
		"-depth", fmt.Sprint(depth),
		"-field-scope", "fqdn",
		"-form-extraction",
		"-concurrency", fmt.Sprint(concurrency),
		"-rate-limit", fmt.Sprint(rate),
		"-timeout", fmt.Sprint(tool.KatanaTimeout),
		"-retry", "1",
	}
	if proxy != "" {
		args = append(args, "-proxy", proxy)
	}
	if outputPath != "" {
		args = append(args, "-o", outputPath)
	}
	return tool.Cmd{Name: "katana", Args: args}
}

// HeadlessCmd builds the phase 5 invocation.
func HeadlessCmd(listPath, outputPath string, threads int, ua, proxy string) tool.Cmd {
	args := []string{
		"-list", listPath,
		"-silent",
		"-headless",
		"-H", "User-Agent: " + ua,
		"-known-files", "all",
		"-depth", fmt.Sprint(tool.HeadlessDepth),
		"-field-scope", "fqdn",
		"-form-extraction",
		"-concurrency", fmt.Sprint(threads),
		"-rate-limit", fmt.Sprint(tool.KatanaHeadlessRate),
		"-timeout", fmt.Sprint(tool.HeadlessTimeout),
		"-system-chrome",
		"-headless-options", "-no-sandbox --disable-gpu --disable-dev-shm-usage",
	}
	if proxy != "" {
		args = append(args, "-proxy", proxy)
	}
	if outputPath != "" {
		args = append(args, "-o", outputPath)
	}
	return tool.Cmd{Name: "katana", Args: args}
}

// Fast crawls the alive hosts (non-headless). Raw output goes to
// meta/katana-crawl-raw.txt, the scope- and noise-filtered result to
// lists/crawl.txt. Large inputs auto-reduce aggressiveness.
func Fast(ctx context.Context, in tool.Input) (*tool.PhaseResult, error) {
	cfg := in.Cfg
	raw := cfg.RawCrawl()
	out := cfg.DiscoveredFast()
	ua := cfg.UA()
	proxy := cfg.ProxyAddr()

	reduced := in.TotalInput > cfg.BatchSize
	concurrency, rate := tool.KatanaConcurrency, tool.KatanaRate
	if reduced {
		concurrency, rate = tool.ReducedKatanaConcurrency, tool.ReducedKatanaRate
	}
	if threads := in.Cfg.Threads; threads > 0 {
		// Operator intent wins for worker counts; the reduced rate limit and
		// depth still apply on large inputs.
		concurrency = threads
	}
	if reduced {
		if in.Cfg.Threads > 0 {
			tool.Logf("Large input (%d > %d) — katana: concurrency=%d (operator -t), rate=%d, depth=%d (reduced)",
				in.TotalInput, cfg.BatchSize, concurrency, rate, tool.KatanaDepth)
		} else {
			tool.Logf("Large input (%d > %d) — katana: concurrency=%d, rate=%d, depth=%d",
				in.TotalInput, cfg.BatchSize, concurrency, rate, tool.KatanaDepth)
		}
	}

	if cfg.DryRun {
		logCrawlPlan(in, FastCmd(cfg.Alive(), raw, concurrency, rate, tool.KatanaDepth, ua, proxy))
		return nil, nil
	}

	hosts, err := tool.ReadLines(cfg.Alive())
	if err != nil {
		return nil, err
	}
	if err := crawl(ctx, in, hosts, FastCmd(cfg.Alive(), raw, concurrency, rate, tool.KatanaDepth, ua, proxy), raw); err != nil {
		return nil, err
	}
	return filteredResult(in, raw, out)
}

// Headless crawls the given host list with Chrome headless. Raw output goes
// to meta/katana-headless-raw.txt, the filtered result to lists/headless.txt.
func Headless(ctx context.Context, in tool.Input, listPath string) (*tool.PhaseResult, error) {
	cfg := in.Cfg
	raw := cfg.RawHeadless()
	out := cfg.DiscoveredHeadless()
	threads := cfg.Workers(tool.KatanaHeadlessConcurrency)
	ua := cfg.UA()
	proxy := cfg.ProxyAddr()

	if cfg.DryRun {
		logCrawlPlan(in, HeadlessCmd(listPath, raw, threads, ua, proxy))
		return nil, nil
	}

	hosts, err := tool.ReadLines(listPath)
	if err != nil {
		return nil, err
	}
	if err := crawl(ctx, in, hosts, HeadlessCmd(listPath, raw, threads, ua, proxy), raw); err != nil {
		return nil, err
	}
	return filteredResult(in, raw, out)
}

// filteredResult applies scope and noise filters to the raw tool output and
// writes the processed list.
func filteredResult(in tool.Input, raw, out string) (*tool.PhaseResult, error) {
	if _, err := in.Scope.ApplyToFile(raw); err != nil {
		return nil, err
	}
	if err := applyNoise(raw); err != nil {
		return nil, err
	}
	lines := tool.ReadLinesOrEmpty(raw)
	if err := tool.WriteLines(out, lines); err != nil {
		return nil, err
	}
	return &tool.PhaseResult{Count: len(lines)}, nil
}

func crawl(ctx context.Context, in tool.Input, hosts []string, single tool.Cmd, out string) error {
	if len(hosts) > in.Cfg.BatchSize {
		tool.Logf("Splitting katana crawl into batches of %d...", in.Cfg.BatchSize)
		if err := tool.WriteLines(out, nil); err != nil {
			return err
		}
		batches := tool.SplitBatches(hosts, in.Cfg.BatchSize)
		for i, batch := range batches {
			tool.Logf("  katana batch %d/%d: %d hosts", i+1, len(batches), len(batch))
			res, err := runBatch(ctx, in, batch, single)
			if err != nil {
				tool.Warnf("katana batch failed: %v", err)
			}
			if err := tool.AppendBytes(out, res); err != nil {
				return err
			}
			time.Sleep(tool.SleepCrawl * time.Second)
		}
		return nil
	}
	if _, err := in.Exec.Exec(ctx, single, tool.KatanaProcessTimeout); err != nil {
		tool.Warnf("katana failed: %v", err)
	}
	return nil
}

func runBatch(ctx context.Context, in tool.Input, batch []string, single tool.Cmd) ([]byte, error) {
	path, cleanup, err := tool.TempBatch(batch)
	if err != nil {
		return nil, err
	}
	defer cleanup()
	// Batch form: swap the list path for the temp file, drop -o.
	var args []string
	for i := 0; i < len(single.Args); i++ {
		switch single.Args[i] {
		case "-list":
			args = append(args, "-list", path)
			i++
		case "-o":
			i++ // drop -o and its value; stdout is appended by the caller
		default:
			args = append(args, single.Args[i])
		}
	}
	return in.Exec.Exec(ctx, tool.Cmd{Name: single.Name, Args: args}, tool.KatanaProcessTimeout)
}

func applyNoise(path string) error {
	return tool.WriteLines(path, tool.FilterNoise(tool.ReadLinesOrEmpty(path)))
}

func logCrawlPlan(in tool.Input, cmd tool.Cmd) {
	if in.TotalInput > in.Cfg.BatchSize {
		tool.Logf("DRY-RUN: %s (batched input)", cmd)
		return
	}
	in.Exec.Exec(context.Background(), cmd, 0)
}
