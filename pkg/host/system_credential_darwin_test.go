//go:build darwin

package host

import (
	"strings"
	"testing"
)

func TestDarwinCredentialInputIsBoundedAndDoesNotChangeAccessPolicy(t *testing.T) {
	for _, secret := range []string{"go-keyring-base64:Zml4dHVyZQ==", "quoted\"\nexit\n", ""} {
		command, err := darwinCredentialCommand([]byte(secret))
		if err != nil {
			t.Fatal(err)
		}
		if !strings.HasPrefix(command, "add-generic-password -U ") || strings.Count(command, "\n") != 1 || strings.Contains(command, " -A") || strings.Contains(command, " -T") {
			t.Fatal("credential input can execute extra commands or change access policy")
		}
	}
	if _, err := darwinCredentialCommand([]byte(strings.Repeat("a", 4096))); err == nil {
		t.Fatal("oversized input could be truncated by security interactive mode")
	}
}
