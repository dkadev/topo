// Package httpx wraps the httpx binary for phase 1 (alive detection) and
// phase 7 (response storage).
package httpx

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/dkadev/topo/pkg/tool"
)

// AliveCmd builds the phase 1 invocation. An empty outputPath means batch
// mode: stdout is captured and appended by the caller (shell `>>` redirect).
func AliveCmd(inputPath, outputPath string, threads int, ua, proxy string) tool.Cmd {
	args := []string{
		"-l", inputPath,
		"-silent", "-follow-redirects", "-no-color",
		"-H", "User-Agent: " + ua,
		"-threads", fmt.Sprint(threads),
		"-rate-limit", fmt.Sprint(tool.HTTPXRate),
		"-title", "-tech-detect", "-status-code",
	}
	if proxy != "" {
		args = append(args, "-proxy", proxy)
	}
	if outputPath != "" {
		args = append(args, "-o", outputPath)
	}
	return tool.Cmd{Name: "httpx", Args: args}
}

// Alive runs alive detection over the input domains: raw httpx output goes
// to meta/alive-httpx.txt, the derived and scope-filtered URL list to
// lists/alive.txt.
func Alive(ctx context.Context, in tool.Input) (*tool.PhaseResult, error) {
	cfg := in.Cfg
	raw := cfg.AliveMeta()
	threads := cfg.Workers(tool.HTTPXThreads)
	ua := cfg.UA()
	proxy := cfg.ProxyAddr()

	if cfg.DryRun {
		logPlan(in, raw)
		return nil, nil
	}

	if len(in.Domains) > cfg.BatchSize {
		tool.Logf("Splitting alive detection into batches of %d...", cfg.BatchSize)
		if err := tool.WriteLines(raw, nil); err != nil {
			return nil, err
		}
		for i, batch := range tool.SplitBatches(in.Domains, cfg.BatchSize) {
			tool.Logf("  httpx batch %d: %d domains", i+1, len(batch))
			out, err := runBatch(ctx, in, batch, threads)
			if err != nil {
				tool.Warnf("httpx batch failed: %v", err)
			}
			if err := tool.AppendBytes(raw, out); err != nil {
				return nil, err
			}
			time.Sleep(tool.SleepAlive * time.Second)
		}
	} else {
		if _, err := in.Exec.Exec(ctx, AliveCmd(cfg.Input, raw, threads, ua, proxy), tool.HTTPXProcessTimeout); err != nil {
			tool.Warnf("httpx failed: %v", err)
		}
	}

	// Derive clean URLs for katana: first field of each raw metadata line.
	metaLines, err := tool.ReadLines(raw)
	if err != nil {
		return nil, err
	}
	var urls []string
	for _, l := range metaLines {
		fields := strings.Fields(l)
		if len(fields) > 0 {
			urls = append(urls, fields[0])
		}
	}
	if err := tool.WriteLines(cfg.Alive(), urls); err != nil {
		return nil, err
	}
	if _, err := in.Scope.ApplyToFile(cfg.Alive()); err != nil {
		return nil, err
	}
	alive, err := tool.ReadLines(cfg.Alive())
	if err != nil {
		return nil, err
	}
	return &tool.PhaseResult{Count: len(alive)}, nil
}

// StoreCmd builds the phase 7 invocation.
func StoreCmd(listPath, outputPath, corpusDir string, threads int, ua, proxy string) tool.Cmd {
	args := []string{
		"-l", listPath,
		"-silent", "-follow-redirects",
		"-H", "User-Agent: " + ua,
		"-json",
		"-store-response", "-store-response-dir", corpusDir,
		"-response-size-to-save", fmt.Sprint(tool.ResponseSizeToSave),
		"-threads", fmt.Sprint(threads),
		"-rate-limit", fmt.Sprint(tool.HTTPXRate),
		"-timeout", "15",
	}
	if proxy != "" {
		args = append(args, "-proxy", proxy)
	}
	if outputPath != "" {
		args = append(args, "-o", outputPath)
	}
	return tool.Cmd{Name: "httpx", Args: args}
}

// StoreResponses fetches every URL in discovered_all.txt and stores bodies
// into the corpus, writing metadata to httpx_downloads.jsonl.
func StoreResponses(ctx context.Context, in tool.Input) (*tool.PhaseResult, error) {
	cfg := in.Cfg
	threads := cfg.Workers(tool.HTTPXThreads)
	ua := cfg.UA()
	proxy := cfg.ProxyAddr()
	urls, err := tool.ReadLines(cfg.DiscoveredAll())
	if err != nil {
		return nil, err
	}
	if cfg.DryRun {
		logStorePlan(in, urls)
		return nil, nil
	}

	batchSize := cfg.BatchSize * 20
	if len(urls) > batchSize {
		tool.Logf("Splitting httpx into batches of %d URLs...", batchSize)
		if err := tool.WriteLines(cfg.DownloadsJSONL(), nil); err != nil {
			return nil, err
		}
		for i, batch := range tool.SplitBatches(urls, batchSize) {
			tool.Logf("  httpx batch %d/%d: %d URLs", i+1, len(tool.SplitBatches(urls, batchSize)), len(batch))
			out, err := runStoreBatch(ctx, in, batch, threads)
			if err != nil {
				tool.Warnf("httpx batch failed: %v", err)
			}
			if err := tool.AppendBytes(cfg.DownloadsJSONL(), out); err != nil {
				return nil, err
			}
			time.Sleep(tool.SleepResponses * time.Second)
		}
	} else {
		if _, err := in.Exec.Exec(ctx, StoreCmd(cfg.DiscoveredAll(), cfg.DownloadsJSONL(), cfg.Corpus(), threads, ua, proxy), tool.HTTPXProcessTimeout); err != nil {
			tool.Warnf("httpx failed: %v", err)
		}
	}
	tool.Logf("Responses stored in: %s", cfg.Corpus())
	return &tool.PhaseResult{Count: len(urls)}, nil
}

func runBatch(ctx context.Context, in tool.Input, batch []string, threads int) ([]byte, error) {
	ua := in.Cfg.UA()
	proxy := in.Cfg.ProxyAddr()
	path, cleanup, err := tool.TempBatch(batch)
	if err != nil {
		return nil, err
	}
	defer cleanup()
	return in.Exec.Exec(ctx, AliveCmd(path, "", threads, ua, proxy), tool.HTTPXProcessTimeout)
}

func runStoreBatch(ctx context.Context, in tool.Input, batch []string, threads int) ([]byte, error) {
	ua := in.Cfg.UA()
	proxy := in.Cfg.ProxyAddr()
	path, cleanup, err := tool.TempBatch(batch)
	if err != nil {
		return nil, err
	}
	defer cleanup()
	return in.Exec.Exec(ctx, StoreCmd(path, "", in.Cfg.Corpus(), threads, ua, proxy), tool.HTTPXProcessTimeout)
}

func logPlan(in tool.Input, meta string) {
	cfg := in.Cfg
	threads := cfg.Workers(tool.HTTPXThreads)
	ua := cfg.UA()
	proxy := cfg.ProxyAddr()
	if len(in.Domains) > cfg.BatchSize {
		batches := tool.SplitBatches(in.Domains, cfg.BatchSize)
		tool.Logf("Splitting alive detection into batches of %d...", cfg.BatchSize)
		for i := range batches {
			tool.Logf("DRY-RUN: %s (batch %d/%d)", AliveCmd(cfg.Input, meta, threads, ua, proxy), i+1, len(batches))
		}
		return
	}
	in.Exec.Exec(context.Background(), AliveCmd(cfg.Input, meta, threads, ua, proxy), 0)
}

func logStorePlan(in tool.Input, urls []string) {
	threads := in.Cfg.Workers(tool.HTTPXThreads)
	ua := in.Cfg.UA()
	proxy := in.Cfg.ProxyAddr()
	cfg := in.Cfg
	batchSize := cfg.BatchSize * 20
	if len(urls) > batchSize {
		batches := tool.SplitBatches(urls, batchSize)
		tool.Logf("Splitting httpx into batches of %d URLs...", batchSize)
		for i := range batches {
			tool.Logf("DRY-RUN: %s (batch %d/%d)", StoreCmd(cfg.DiscoveredAll(), cfg.DownloadsJSONL(), cfg.Corpus(), threads, ua, proxy), i+1, len(batches))
		}
		return
	}
	in.Exec.Exec(context.Background(), StoreCmd(cfg.DiscoveredAll(), cfg.DownloadsJSONL(), cfg.Corpus(), threads, ua, proxy), 0)
}
