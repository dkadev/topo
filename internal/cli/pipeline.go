package cli

import (
	"context"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/dkadev/topo/internal/source"
	"github.com/dkadev/topo/pkg/output"
	"github.com/dkadev/topo/pkg/scope"
	"github.com/dkadev/topo/pkg/tool"
	"github.com/dkadev/topo/pkg/tools/httpx"
)

// registry returns the eight pipeline phases in shell execution order.
func registry() []tool.Tool {
	return []tool.Tool{
		alivePhase{},
		passivePhase{},
		crawlPhase{},
		spaPhase{},
		headlessPhase{},
		mergePhase{},
		responsesPhase{},
		jsPhase{},
	}
}

// phaseStages maps each phase's machine ID to its T.O.P.O. stage. Display
// only — phase IDs stay the resume-sentinel keys.
var phaseStages = map[string]string{
	"alive":       "TARGET",
	"passive":     "OBSERVE",
	"crawl":       "PROBE",
	"spa-detect":  "PROBE",
	"headless":    "PROBE",
	"merge":       "OBTAIN",
	"responses":   "OBTAIN",
	"js-analysis": "OBTAIN",
}

var phaseTitles = map[string]string{
	"alive":       "Alive host detection (httpx)",
	"passive":     "Passive URL discovery (gau)",
	"crawl":       "Non-headless crawl (katana)",
	"spa-detect":  "SPA candidate detection",
	"headless":    "Headless crawl (katana -headless)",
	"merge":       "Merging all URLs",
	"responses":   "Fetching and storing responses (httpx)",
	"js-analysis": "JS file extraction and jsluice analysis",
}

// sentinelOf returns the resume-sentinel file for a phase, or "" when the
// phase re-runs on every invocation (merge, js-analysis — shell parity).
func sentinelOf(name string) string {
	switch name {
	case "alive":
		return "meta/alive-httpx.txt"
	case "passive":
		return "meta/gau-raw.txt"
	case "crawl":
		return "meta/katana-crawl-raw.txt"
	case "spa-detect":
		return "lists/spa-candidates.txt"
	case "headless":
		return "meta/katana-headless-raw.txt"
	case "responses":
		return "meta/fetches.jsonl"
	}
	return ""
}

// runPipeline executes the 8-phase pipeline.
func runPipeline(ctx context.Context, cfg tool.Config) error {
	cfg, err := resolveRunDir(cfg)
	if err != nil {
		return err
	}
	return runPipelineWith(ctx, cfg, registry())
}

// resolveRunDir picks the run directory: --run-id, --resume (latest
// existing), or a fresh UTC timestamp. Each launch stores its results in
// its own directory — no run is ever overwritten.
func resolveRunDir(cfg tool.Config) (tool.Config, error) {
	switch {
	case cfg.RunID != "":
		cfg.RunDir = filepath.Join(cfg.OutDir, cfg.RunID)
	case cfg.Resume:
		latest, err := latestRun(cfg.OutDir)
		if err != nil {
			return cfg, err
		}
		cfg.RunDir = latest
	default:
		cfg.RunDir = filepath.Join(cfg.OutDir, time.Now().UTC().Format("20060102-150405"))
		for i := 2; tool.DirExists(cfg.RunDir); i++ {
			cfg.RunDir = filepath.Join(cfg.OutDir, fmt.Sprintf("%s-%d", time.Now().UTC().Format("20060102-150405"), i))
		}
	}
	return cfg, nil
}

// reservedRunNames are artifact-group directories at the outdir root that
// can never be run directories.
var reservedRunNames = map[string]bool{"corpus": true, "lists": true, "findings": true, "meta": true}

func latestRun(outDir string) (string, error) {
	entries, err := os.ReadDir(outDir)
	if err != nil || len(entries) == 0 {
		return "", fmt.Errorf("--resume: no run directory found in %s", outDir)
	}
	latest := ""
	for _, e := range entries {
		if e.IsDir() && !reservedRunNames[e.Name()] && e.Name() > latest {
			latest = e.Name()
		}
	}
	if latest == "" {
		return "", fmt.Errorf("--resume: no run directory found in %s", outDir)
	}
	return filepath.Join(outDir, latest), nil
}

// runPipelineWith is the testable core: it runs the given phases in order
// over the run directory, in the shell's sequence.
func runPipelineWith(ctx context.Context, cfg tool.Config, phases []tool.Tool) error {
	if _, err := os.Stat(cfg.Input); err != nil {
		return fmt.Errorf("input file not found: %s", cfg.Input)
	}
	if cfg.BatchSize <= 0 {
		cfg.BatchSize = defaultBatchSize
	}
	if cfg.RunDir == "" {
		var err error
		if cfg, err = resolveRunDir(cfg); err != nil {
			return err
		}
	}

	file, err := source.Read(cfg.Input)
	if err != nil {
		return err
	}
	var domains []string
	for _, d := range file.Lines {
		if d = strings.TrimSpace(d); d != "" {
			domains = append(domains, d)
		}
	}

	in := tool.Input{
		Cfg:        cfg,
		Domains:    domains,
		TotalInput: len(domains),
		Exec:       &tool.Executor{DryRun: cfg.DryRun, Verbose: cfg.Verbose},
		Scope:      scope.NewEngine(domains),
	}
	var roots []string
	if eng, ok := in.Scope.(*scope.Engine); ok {
		roots = eng.Roots()
	}
	runAt := time.Now().UTC()

	for _, d := range []string{cfg.RunDir, filepath.Join(cfg.RunDir, "lists"), filepath.Join(cfg.RunDir, "findings"), filepath.Join(cfg.RunDir, "meta"), cfg.Corpus()} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			return fmt.Errorf("failed to create run directory %s: %w", d, err)
		}
	}

	tool.Logf("Input: %s (%d domains)", cfg.Input, len(domains))
	tool.Logf("Run: %s", cfg.RunDir)
	tool.Logf("Batch size: %d", cfg.BatchSize)
	if cfg.Threads > 0 {
		tool.Logf("Threads: %d (override for every phase)", cfg.Threads)
	}
	if eng, ok := in.Scope.(*scope.Engine); ok {
		tool.Logf("Scope: %d root domains from %s", eng.Len(), cfg.Input)
	}
	if cfg.DryRun {
		tool.Logf("DRY-RUN mode — no commands will execute")
	}

	// Required-tool preflight (httpx, katana, curl). Skipped under dry-run:
	// nothing executes, so missing binaries must not block a preview.
	if !cfg.DryRun {
		for _, name := range []string{"httpx", "katana", "curl"} {
			if _, err := lookPath(name); err != nil {
				return fmt.Errorf("required tool %q not found on PATH", name)
			}
		}
	}

	for i, p := range phases {
		tool.Stepf(phaseStages[p.Name()], i+1, phaseTitles[p.Name()])

		if p.Name() == "passive" && cfg.SkipPassive {
			tool.Logf("Skipping passive phase (--skip-passive)")
			if !cfg.DryRun {
				if err := tool.Touch(cfg.PassiveURLs()); err != nil {
					return err
				}
			}
			continue
		}
		if p.Name() == "headless" && cfg.SkipHeadless {
			tool.Logf("Skipping headless phase (--skip-headless)")
			if !cfg.DryRun {
				if err := tool.Touch(cfg.DiscoveredHeadless()); err != nil {
					return err
				}
				if err := tool.Touch(cfg.RawHeadless()); err != nil {
					return err
				}
			}
			continue
		}

		if sentinel := sentinelOf(p.Name()); sentinel != "" {
			path := filepath.Join(cfg.RunDir, sentinel)
			if !cfg.Force && tool.FileNonEmpty(path) {
				tool.Logf("Phase %d output exists (%s), skipping (--force to re-run)", i+1, sentinel)
				if p.Name() == "responses" && !cfg.DryRun {
					// Organize even on skip: interrupted fetches leave
					// hash-named bodies that still need cleanup/recovery.
					if err := httpx.OrganizeCorpus(cfg); err != nil {
						return err
					}
				}
				continue
			}
		}

		if _, err := p.Run(ctx, in); err != nil {
			return err
		}

		if p.Name() == "responses" && !cfg.DryRun {
			if err := httpx.OrganizeCorpus(cfg); err != nil {
				return err
			}
		}
	}

	data := collectSummary(cfg, len(domains))
	if !cfg.DryRun {
		if err := output.WriteContext(data, cfg, roots, runAt); err != nil {
			return fmt.Errorf("failed to write run context: %w", err)
		}
	}
	return output.Summary(os.Stderr, data, cfg)
}

// collectSummary derives the summary counts from the output files.
func collectSummary(cfg tool.Config, totalInput int) output.SummaryData {
	return output.SummaryData{
		TotalInput:    totalInput,
		Alive:         countLines(cfg.Alive()),
		Passive:       countLines(cfg.PassiveURLs()),
		Fast:          countLines(cfg.DiscoveredFast()),
		SPACandidates: countLines(cfg.SpaCandidates()),
		Headless:      countLines(cfg.DiscoveredHeadless()),
		All:           countLines(cfg.DiscoveredAll()),
		JSInScope:     countLines(cfg.JSURLs()),
		JSDownloaded:  countCorpusJS(cfg.Corpus()),
	}
}

func countLines(path string) int {
	lines, err := tool.ReadLines(path)
	if err != nil {
		return 0
	}
	return len(lines)
}

// countCorpusJS counts downloaded JS bundles under the corpus.
func countCorpusJS(corpus string) int {
	n := 0
	filepath.WalkDir(corpus, func(path string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() && strings.HasSuffix(d.Name(), ".js") {
			n++
		}
		return nil
	})
	return n
}
