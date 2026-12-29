package source

import (
	"fmt"
	"os"
	"strings"
)

// File is a text file split into lines with CRLF line endings normalized.
type File struct {
	Path  string
	Lines []string
}

// Read loads a text file and strips carriage returns from every line.
// Windows line endings in the input would otherwise silently defeat
// downstream domain matching.
func Read(path string) (File, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return File{}, fmt.Errorf("failed to read %s: %w", path, err)
	}
	content := strings.TrimSuffix(string(data), "\n")
	lines := strings.Split(content, "\n")
	for i := range lines {
		lines[i] = strings.TrimSuffix(lines[i], "\r")
	}
	return File{Path: path, Lines: lines}, nil
}
