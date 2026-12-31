package output

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/dkadev/topo/pkg/tool"
)

// WriteContext renders the run's orientation file, CONTEXT.md, at the run
// root: a plain-Markdown, human- and agent-readable description of what this
// run is, what was enforced, what was found, and where everything lives.
// It is a whole-file rewrite on every call — a rendering of current state,
// never a source — so a completed run can always be understood by opening
// the folder. Dry runs must not reach this function.
func WriteContext(data SummaryData, cfg tool.Config, roots []string, runAt time.Time) error {
	var sb strings.Builder
	fmt.Fprintf(&sb, "# topo run — %s\n\n", filepath.Base(cfg.RunDir))

	sb.WriteString("## Run\n\n")
	fmt.Fprintf(&sb, "- Started: %s (UTC)\n", runAt.Format("2006-01-02 15:04:05"))
	fmt.Fprintf(&sb, "- Input: %s (%d domains)\n", cfg.Input, data.TotalInput)
	fmt.Fprintf(&sb, "- Batch size: %d\n\n", cfg.BatchSize)

	if len(roots) == 0 {
		sb.WriteString("## Scope\n\n- (no root domains resolved)\n\n")
	} else {
		fmt.Fprintf(&sb, "## Scope enforced (%d root domains)\n\n", len(roots))
		for _, r := range roots {
			fmt.Fprintf(&sb, "- %s\n", r)
		}
		sb.WriteString("\n")
	}

	sb.WriteString("## Counts\n\n")
	sb.WriteString("| Phase | Count |\n|---|---|\n")
	fmt.Fprintf(&sb, "| Alive hosts | %d |\n", data.Alive)
	fmt.Fprintf(&sb, "| Passive URLs | %d |\n", data.Passive)
	fmt.Fprintf(&sb, "| Fast crawl URLs | %d |\n", data.Fast)
	fmt.Fprintf(&sb, "| SPA candidates | %d |\n", data.SPACandidates)
	fmt.Fprintf(&sb, "| Headless URLs | %d |\n", data.Headless)
	fmt.Fprintf(&sb, "| Total merged URLs | %d |\n", data.All)
	fmt.Fprintf(&sb, "| JS in scope | %d |\n", data.JSInScope)
	fmt.Fprintf(&sb, "| JS downloaded | %d |\n\n", data.JSDownloaded)

	sb.WriteString("## Layout\n\n")
	sb.WriteString("- `lists/` — processed URL lists, one per source (scope- and noise-filtered)\n")
	sb.WriteString("- `findings/` — analysis results (`js.jsonl`: extracted JS URLs)\n")
	sb.WriteString("- `meta/` — raw, unfiltered tool output (traceability)\n")
	sb.WriteString("- `meta/responses/` — raw HTTP exchange layer: every fetch (2xx and errors alike) kept byte-identical as `.http` files; disposable when disk is tight\n")
	sb.WriteString("- `corpus/` — decoded 2xx response bodies mirroring the URL tree; extensions resolved from the server Content-Type (honest naming)\n")

	sb.WriteString("## Pointers\n\n")
	sb.WriteString("- `corpus/index.txt` — corpus file → source URL\n")
	sb.WriteString("- `meta/responses/index.txt` — raw exchange → URL\n")
	sb.WriteString("- `meta/fetches.jsonl` — per-URL fetch metadata (JSONL)\n")
	sb.WriteString("- `findings/js.jsonl` — JS URLs extracted from the bundles (jsluice urls)\n\n")
	sb.WriteString("Resume: `--resume` (latest run) or `--run-id " + filepath.Base(cfg.RunDir) + "`; `--force` re-runs phases.\n")

	return os.WriteFile(filepath.Join(cfg.RunDir, "CONTEXT.md"), []byte(sb.String()), 0o644)
}
