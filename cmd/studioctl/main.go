package main

import (
	"os"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/internal/control"
)

func main() {
	os.Exit(control.RunCLI(os.Args[1:], os.Stdout, os.Stderr, os.Stdin))
}
