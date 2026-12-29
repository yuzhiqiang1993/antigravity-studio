//go:build !windows

package syslocale

import "os/exec"

func hideCommandWindow(_ *exec.Cmd) {}
