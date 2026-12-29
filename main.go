package main

import (
	"os"

	"github.com/dkadev/topo/internal/cli"
)

func main() {
	if err := cli.Execute(); err != nil {
		os.Exit(1)
	}
}
