package model

import (
	"errors"
	"testing"
)

func TestNormalizeGlobalShortcut(t *testing.T) {
	valid := map[string]string{
		"":                   "",
		"   ":                "",
		"alt+shift+a":        "Alt+Shift+A",
		"Cmd+Shift+k":        "Super+Shift+K",
		"control+alt+space":  "Ctrl+Alt+Space",
		"CmdOrCtrl+Shift+A":  "CmdOrCtrl+Shift+A",
		"f9":                 "F9",
		"Super+Ctrl+Alt+1":   "Super+Ctrl+Alt+1",
		"Ctrl+Alt++":         "Ctrl+Alt++",
		"Ctrl+Shift+num5":    "Ctrl+Shift+Num5",
		"Option+Shift+Slash": "", // unsupported key name "Slash" -> invalid below
	}
	delete(valid, "Option+Shift+Slash")
	for in, want := range valid {
		got, err := NormalizeGlobalShortcut(in)
		if err != nil {
			t.Fatalf("NormalizeGlobalShortcut(%q) error = %v", in, err)
		}
		if got != want {
			t.Fatalf("NormalizeGlobalShortcut(%q) = %q, want %q", in, got, want)
		}
	}

	invalid := []struct {
		in   string
		want error
	}{
		{"A", ErrGlobalShortcutInvalid},
		{"Shift+A", ErrGlobalShortcutInvalid},
		{"Alt+Foo", ErrGlobalShortcutInvalid},
		{"Alt+F4", ErrGlobalShortcutReserved},
		{"Super+Q", ErrGlobalShortcutReserved},
		{"Ctrl+Space", ErrGlobalShortcutReserved},
		{"Cmd+C", ErrGlobalShortcutReserved},
		{"CmdOrCtrl+Shift+Z", ErrGlobalShortcutReserved},
	}
	for _, tc := range invalid {
		if _, err := NormalizeGlobalShortcut(tc.in); !errors.Is(err, tc.want) {
			t.Fatalf("NormalizeGlobalShortcut(%q) err = %v, want %v", tc.in, err, tc.want)
		}
	}
}

func TestValidateGlobalShortcutForPlatformAndPair(t *testing.T) {
	if _, err := ValidateGlobalShortcutForPlatform("Alt+A", "darwin"); !errors.Is(err, ErrGlobalShortcutMacOptionOnly) {
		t.Fatalf("darwin Alt+A err = %v, want ErrGlobalShortcutMacOptionOnly", err)
	}
	if _, err := ValidateGlobalShortcutForPlatform("Alt+Shift+A", "darwin"); err != nil {
		t.Fatalf("darwin Alt+Shift+A unexpected err = %v", err)
	}
	if _, err := ValidateGlobalShortcutForPlatform("Alt+A", "windows"); err != nil {
		t.Fatalf("windows Alt+A unexpected err = %v", err)
	}
	if _, err := ValidateGlobalShortcutForPlatform("F22", "darwin"); !errors.Is(err, ErrGlobalShortcutInvalid) {
		t.Fatalf("darwin F22 err = %v, want ErrGlobalShortcutInvalid", err)
	}
	if _, err := ValidateGlobalShortcutForPlatform("F22", "linux"); err != nil {
		t.Fatalf("linux F22 unexpected err = %v", err)
	}

	if _, _, err := NormalizeGlobalShortcutPair("Alt+Shift+A", "shift+alt+a", "linux"); !errors.Is(err, ErrGlobalShortcutDuplicate) {
		t.Fatalf("duplicate pair err = %v, want ErrGlobalShortcutDuplicate", err)
	}
	if _, _, err := NormalizeGlobalShortcutPair("CmdOrCtrl+Shift+A", "Super+Shift+A", "darwin"); !errors.Is(err, ErrGlobalShortcutDuplicate) {
		t.Fatalf("darwin CmdOrCtrl/Super duplicate err = %v, want ErrGlobalShortcutDuplicate", err)
	}
	w, tr, err := NormalizeGlobalShortcutPair("Alt+Shift+A", "Alt+Shift+T", "darwin")
	if err != nil || w != "Alt+Shift+A" || tr != "Alt+Shift+T" {
		t.Fatalf("valid pair = (%q, %q, %v)", w, tr, err)
	}
}
