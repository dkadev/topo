// Package tool defines the component contract every pipeline phase
// implements (the sstk Scanner schema, specialized to recon tools), plus the
// shared config, constants, and execution/file helpers.
package tool

import "context"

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
