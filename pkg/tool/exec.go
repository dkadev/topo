package tool

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"time"
)

// Cmd is one external tool invocation.
type Cmd struct {
	Name string
	Args []string
}

func (c Cmd) String() string {
	return c.Name + " " + joinArgs(c.Args)
}

func joinArgs(args []string) string {
	out := ""
	for i, a := range args {
		if i > 0 {
			out += " "
		}
		out += a
	}
	return out
}

// Executor runs external tools, or logs them under --dry-run. Args are
// always string slices — no shell in the middle.
type Executor struct {
	DryRun bool
	// Verbose echoes the exact command line to stderr before every real
	// execution (-V). Pure-Go phases have no command to echo.
	Verbose bool
}

// Exec runs the command, capturing stdout. The process is bounded by
// timeoutSec so a hung tool cannot stall the run.
func (e *Executor) Exec(ctx context.Context, c Cmd, timeoutSec int) (stdout []byte, err error) {
	return e.ExecStdin(ctx, c, nil, timeoutSec)
}

// ExecStdin runs the command with stdin content and captured stdout.
func (e *Executor) ExecStdin(ctx context.Context, c Cmd, stdin []byte, timeoutSec int) (stdout []byte, err error) {
	if e.DryRun {
		Logf("DRY-RUN: %s", c.String())
		return nil, nil
	}
	if e.Verbose {
		Logf("EXEC: %s", c.String())
	}
	ctx, cancel := context.WithTimeout(ctx, time.Duration(timeoutSec)*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, c.Name, c.Args...)
	var buf bytes.Buffer
	cmd.Stdout = &buf
	cmd.Stderr = os.Stderr
	if stdin != nil {
		cmd.Stdin = bytes.NewReader(stdin)
	}
	if err := cmd.Run(); err != nil {
		return buf.Bytes(), fmt.Errorf("%s failed: %w", c.Name, err)
	}
	return buf.Bytes(), nil
}

// LookPathOK reports whether a tool binary is on PATH.
func LookPathOK(name string) bool {
	_, err := exec.LookPath(name)
	return err == nil
}

// SplitBatches cuts items into size-sized batches.
func SplitBatches(items []string, size int) [][]string {
	if size <= 0 {
		size = 500
	}
	var batches [][]string
	for len(items) > 0 {
		n := size
		if n > len(items) {
			n = len(items)
		}
		batches = append(batches, items[:n])
		items = items[n:]
	}
	return batches
}
