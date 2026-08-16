// Command canopy is a study tool for plantation inventory analysis.
package main

import (
	"os"

	"Canopy/internal/cli"
)

func main() {
	os.Exit(cli.Run(os.Args[1:], os.Stdout, os.Stderr))
}
