// Package tool defines the component contract every pipeline phase
// implements (the sstk Scanner schema, specialized to recon tools), plus the
// shared config, constants, and execution/file helpers.
package tool

import (
	"context"
	"os"
)

// Config mirrors the CLI flag surface plus run-directory handling.
type Config struct {
	Input        string
	OutDir       string
	RunDir       string // <OutDir>/<timestamp> or --run-id; set before phases run
	RunID        string
	Resume       bool
	Verbose      bool
	DryRun       bool
	Force        bool
	SkipHeadless bool
	SkipPassive  bool
	HeadlessAll  bool
	MaxJSSize    int64
	BatchSize    int
	Threads      int    // -t override; 0 = per-tool default
	UserAgent    string // -U override; default: DefaultUserAgent
	Proxy        string // --proxy value; empty = fall back to env
	ProxySet     bool   // --proxy was given ("" then means "force direct")
}

// DefaultUserAgent is the pipeline-wide UA: a current, plausible browser
// string, so no phase leaks a scanner-default header. Single point to refresh.
const DefaultUserAgent = "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) " +
	"AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 Safari/537.36"

// Proxy resolves the effective outbound proxy: the --proxy flag (an explicit
// empty value forces direct), then HTTPS_PROXY, then ALL_PROXY, then none.
func (c Config) ProxyAddr() string {
	if c.ProxySet {
		return c.Proxy
	}
	for _, key := range []string{"HTTPS_PROXY", "ALL_PROXY"} {
		if v := os.Getenv(key); v != "" {
			return v
		}
	}
	return ""
}

// UA resolves the effective User-Agent: the -ua override when set, otherwise
// the pipeline default.
func (c Config) UA() string {
	if c.UserAgent != "" {
		return c.UserAgent
	}
	return DefaultUserAgent
}

// Workers resolves the effective worker count for a phase: the -t override
// when set, otherwise the per-tool default.
func (c Config) Workers(def int) int {
	if c.Threads > 0 {
		return c.Threads
	}
	return def
}

// ScopeFilter is implemented by the scope engine; phases apply it to every
// URL list before the file is consumed further.
type ScopeFilter interface {
	// ApplyToFile filters the URL file in place and returns the kept count.
	ApplyToFile(path string) (int, error)
	// Filter scopes a URL slice in memory, returning kept URLs and the
	// number removed.
	Filter(urls []string) (kept []string, removed int)
}

// Input is the per-run context handed to every phase.
type Input struct {
	Cfg        Config
	Domains    []string
	TotalInput int
	Exec       *Executor
	Scope      ScopeFilter
}

// PhaseResult summarizes one phase's output.
type PhaseResult struct {
	Count int
}

// Tool is the component contract; the eight pipeline phases implement it.
type Tool interface {
	Name() string
	IsInstalled() bool
	Run(ctx context.Context, in Input) (*PhaseResult, error)
}
