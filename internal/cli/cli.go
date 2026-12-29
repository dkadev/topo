package cli

import (
	"fmt"
	"os/exec"

	"github.com/spf13/cobra"

	"github.com/dkadev/topo/pkg/tool"
)

const (
	defaultInput     = "domains.txt"
	defaultOutDir    = "out"
	defaultMaxJSSize = 5000000
	defaultBatchSize = 500
)

// Execute builds the topo command tree and runs it.
func Execute() error {
	var cfg tool.Config

	rootCmd := &cobra.Command{
		Use:   "topo",
		Short: "TOPO — Targets → Observe → Probe → Obtain: multi-phase web reconnaissance",
		RunE: func(cmd *cobra.Command, args []string) error {
			return runPipeline(cmd.Context(), cfg)
		},
	}
	rootCmd.SilenceUsage = true

	f := rootCmd.Flags()
	f.StringVarP(&cfg.Input, "input", "i", defaultInput, "input domains file")
	f.StringVarP(&cfg.OutDir, "output", "o", defaultOutDir, "output directory")
	f.BoolVarP(&cfg.Verbose, "verbose", "v", false, "verbose output")
	f.BoolVar(&cfg.DryRun, "dry-run", false, "log commands without executing them")
	f.BoolVar(&cfg.Force, "force", false, "re-run phases even when outputs exist")
	f.BoolVar(&cfg.SkipHeadless, "skip-headless", false, "skip phase 5 (headless crawl)")
	f.BoolVar(&cfg.SkipPassive, "skip-passive", false, "skip phase 2 (passive discovery)")
	f.BoolVar(&cfg.HeadlessAll, "headless-all", false, "headless crawl ALL alive hosts, not just SPA candidates")
	f.Int64Var(&cfg.MaxJSSize, "max-js", defaultMaxJSSize, "max JS download size in bytes")
	f.IntVar(&cfg.BatchSize, "batch-size", defaultBatchSize, "batch-split threshold")
	f.StringVar(&cfg.RunID, "run-id", "", "store results in <outdir>/<run-id> (resumable); default: a new timestamped run directory")
	f.BoolVar(&cfg.Resume, "resume", false, "resume the most recent run directory in <outdir>")

	toolsCmd := &cobra.Command{
		Use:   "tools",
		Short: "List recon tools and their installation status",
		RunE: func(cmd *cobra.Command, args []string) error {
			return runToolsList()
		},
	}
	rootCmd.AddCommand(toolsCmd)

	return rootCmd.Execute()
}

type toolStatus struct {
	name     string
	required bool
}

// runToolsList lists the recon tools topo wraps and their install status
// (sstk `list` analog).
func runToolsList() error {
	statuses := []toolStatus{
		{"httpx", true}, {"katana", true}, {"curl", true},
		{"gau", false}, {"jsluice", false},
	}
	fmt.Println("Recon Tools:")
	fmt.Println("------------")
	for _, ts := range statuses {
		installed := "NOT installed"
		if _, err := lookPath(ts.name); err == nil {
			installed = "installed"
		}
		tag := "optional"
		if ts.required {
			tag = "required"
		}
		fmt.Printf("%-10s %-10s %s\n", ts.name, tag, installed)
	}
	return nil
}

// lookPath is a var indirection so tests can stub tool discovery.
var lookPath = exec.LookPath
