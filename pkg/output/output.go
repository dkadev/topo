// Package output renders the run summary and result listings, the sstk
// output slot specialized to topo's text/JSONL files.
package output

import (
	"fmt"
	"io"
	"strings"

	"github.com/dkadev/topo/pkg/tool"
)

// SummaryData carries the per-phase counts for the final summary block.
type SummaryData struct {
	TotalInput    int
	Alive         int
	Passive       int
	Fast          int
	SPACandidates int
	Headless      int
	All           int
	JSInScope     int
	JSDownloaded  int
}

// Summary prints the RECON SUMMARY block and key output files, matching
// the shell's closing output.
func Summary(w io.Writer, data SummaryData, cfg tool.Config) error {
	corpus := cfg.Corpus()
	lines := []string{
		"",
		"============================================",
		"  RECON SUMMARY",
		"============================================",
		"  TARGET",
		fmt.Sprintf("    Domains input:      %d", data.TotalInput),
		fmt.Sprintf("    Alive hosts:        %d", data.Alive),
		"  OBSERVE",
		fmt.Sprintf("    Passive URLs:       %d", data.Passive),
		"  PROBE",
		fmt.Sprintf("    Fast crawl URLs:    %d", data.Fast),
		fmt.Sprintf("    SPA candidates:     %d", data.SPACandidates),
		fmt.Sprintf("    Headless URLs:      %d", data.Headless),
		fmt.Sprintf("    Total merged URLs:  %d", data.All),
		"  OBTAIN",
		fmt.Sprintf("    JS files (scope):   %d", data.JSInScope),
		fmt.Sprintf("    JS downloaded:      %d", data.JSDownloaded),
		"============================================",
		"",
		"Key files:",
		fmt.Sprintf("  %s          — alive hosts + metadata (raw)", cfg.AliveMeta()),
		fmt.Sprintf("  %s               — clean URLs (for katana)", cfg.Alive()),
		fmt.Sprintf("  %s      — all discovered URLs (filtered)", cfg.DiscoveredAll()),
		fmt.Sprintf("  %s   — all discovered URLs (unfiltered, debug)", cfg.DiscoveredAllUnfiltered()),
		fmt.Sprintf("  %s   — response metadata (JSONL)", cfg.DownloadsJSONL()),
		fmt.Sprintf("  %s             — JS file URLs (scoped)", cfg.JSURLs()),
		fmt.Sprintf("  %s       — jsluice findings", cfg.JSFindings()),
		fmt.Sprintf("  %s/{host}/        — HTTP responses + JS bundles per host", corpus),
	}
	_, err := fmt.Fprint(w, strings.Join(lines, "\n")+"\n")
	return err
}
