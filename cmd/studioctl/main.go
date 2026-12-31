package main

import (
	"os"

	"github.com/yuzhiqiang1993/antigravity-studio/internal/control/cli"
)

func main() {
	os.Exit(cli.RunCLI(os.Args[1:], os.Stdout, os.Stderr, os.Stdin))
}
