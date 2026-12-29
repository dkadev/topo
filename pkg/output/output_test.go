package output

import (
	"strings"
	"testing"

	"github.com/dkadev/topo/pkg/tool"
)

func TestSummaryListsCountsAndFiles(t *testing.T) {
	var buf strings.Builder
	cfg := tool.Config{RunDir: "out"}
	err := Summary(&buf, SummaryData{TotalInput: 10, Alive: 8, All: 100, JSDownloaded: 3}, cfg)
	if err != nil {
		t.Fatalf("Summary: %v", err)
	}
	out := buf.String()
	for _, want := range []string{
		"Domains input:      10",
		"Alive hosts:        8",
		"Total merged URLs:  100",
		"JS downloaded:      3",
		"out/meta/alive-httpx.txt",
		"out/lists/merged.txt",
		"out/corpus/{host}/",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("summary missing %q:\n%s", want, out)
		}
	}
}
