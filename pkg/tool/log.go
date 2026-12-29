package tool

import (
	"fmt"
	"io"
	"os"
)

// Out is the log destination; tests swap it. the shell logged to stderr with
// the same prefixes.
var Out io.Writer = os.Stderr

// Logf logs an informational line ("[*] ").
func Logf(format string, a ...any) { fmt.Fprintf(Out, "[*] "+format+"\n", a...) }

// Warnf logs a warning line ("[!] ").
func Warnf(format string, a ...any) { fmt.Fprintf(Out, "[!] "+format+"\n", a...) }

// Errorf logs an error line ("[ERROR] ").
func Errorf(format string, a ...any) { fmt.Fprintf(Out, "[ERROR] "+format+"\n", a...) }

// Stepf prints a phase banner.
func Stepf(n int, title string) {
	fmt.Fprintf(Out, "\n=== Phase %d: %s ===\n", n, title)
}
