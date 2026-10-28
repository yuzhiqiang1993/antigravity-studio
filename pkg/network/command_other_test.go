//go:build !windows

package network

import (
	"os/exec"
	"testing"
)

func TestHideCommandWindowOtherNoOp(t *testing.T) {
	cmd := exec.Command("echo", "1")
	hideCommandWindow(cmd)
	hideCommandWindow(nil)
}
