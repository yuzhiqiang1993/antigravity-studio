//go:build windows

package network

import (
	"os/exec"
	"testing"
)

func TestHideCommandWindowSetsCreationFlags(t *testing.T) {
	cmd := exec.Command("cmd.exe", "/c", "echo 1")
	HideCommandWindow(cmd)
	if cmd.SysProcAttr == nil {
		t.Fatal("expected SysProcAttr to be set")
	}
	if !cmd.SysProcAttr.HideWindow {
		t.Fatal("expected HideWindow to be true")
	}
	if cmd.SysProcAttr.CreationFlags&0x08000000 == 0 {
		t.Fatalf("expected CREATE_NO_WINDOW (0x08000000) flag to be set, got 0x%X", cmd.SysProcAttr.CreationFlags)
	}
}
