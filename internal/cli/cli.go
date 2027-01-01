package cli

import (
	"fmt"
	"os/exec"
	"runtime/debug"
	"strconv"

	"github.com/spf13/cobra"

	"github.com/dkadev/topo/pkg/tool"
)

const (
	defaultInput     = "domains.txt"
	defaultOutDir    = "out"
	defaultMaxJSSize = 5000000
	defaultBatchSize = 500
)

// version reports the build version: the module version stamped by
// `go install module@version`, or "dev" for unstamped builds.
func version() string {
	if bi, ok := debug.ReadBuildInfo(); ok && bi.Main.Version != "" && bi.Main.Version != "(devel)" {
		return bi.Main.Version
	}
	return "dev"
}

// Execute builds the topo command tree and runs it.
func Execute() error {
	var cfg tool.Config

	var threadsFlag string
	var proxyFlag string
	var showVersion bool

	rootCmd := &cobra.Command{
		Use:     "topo",
		Short:   "TOPO — Targets → Observe → Probe → Obtain: multi-phase web reconnaissance",
		Version: version(),
		RunE: func(cmd *cobra.Command, args []string) error {
			if showVersion {
				_, _ = fmt.Fprintf(cmd.OutOrStdout(), "topo %s\n", version())
				return nil
			}
			if cmd.Flags().Changed("proxy") {
				cfg.Proxy, cfg.ProxySet = proxyFlag, true
			}
			if threadsFlag != "" {
				n, err := strconv.Atoi(threadsFlag)
				if err != nil || n < 1 {
					return fmt.Errorf("invalid -t: must be an integer >= 1")
				}
				cfg.Threads = n
			}
			return runPipeline(cmd.Context(), cfg)
		},
	}
	rootCmd.SilenceUsage = true

	f := rootCmd.Flags()
	f.BoolVarP(&showVersion, "version", "v", false, "print the build version and exit")
	f.StringVarP(&cfg.Input, "input", "i", defaultInput, "input domains file")
	f.StringVarP(&cfg.OutDir, "output", "o", defaultOutDir, "output directory")
	f.BoolVarP(&cfg.Verbose, "verbose", "V", false, "verbose output (echo every executed command)")
	f.StringVarP(&threadsFlag, "threads", "t", "", "worker count override for every phase (default: per-tool constants)")
	f.StringVarP(&cfg.UserAgent, "user-agent", "U", tool.DefaultUserAgent, "user agent override for active tools")
	f.StringVar(&proxyFlag, "proxy", "", "route all tool traffic through this proxy (e.g. http://127.0.0.1:8080); pass empty to force direct")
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
