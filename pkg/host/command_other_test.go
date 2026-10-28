//go:build !windows

package host

import (
	"os/exec"
	"testing"
)

func TestHideWindowOtherNoOp(t *testing.T) {
	cmd := exec.Command("echo", "1")
	hideWindow(cmd)
	hideWindow(nil)
}
