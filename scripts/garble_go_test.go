package main

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestGarbleShimOnlyObfuscatesPackagedApp(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("release shim requires a POSIX host")
	}
	dir := t.TempDir()
	for _, name := range []string{"go", "garble"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte("#!/bin/sh\nprintf '%s\\n' '"+name+"' \"$@\"\n"), 0700); err != nil {
			t.Fatal(err)
		}
	}
	for _, tc := range []struct {
		name  string
		args  []string
		inner string
		want  string
	}{
		{"bindings generator", []string{"build", "-v", "-o", "generator", "."}, "0", "go\nbuild\n"},
		{"packaged app", []string{"build", "-trimpath", "-ldflags", "-s -w -X github.com/egoist/mygo.production=1", "."}, "0", "garble\n-tiny\n-literals\n-seed=random\nbuild\n"},
		{"other command", []string{"env", "GOROOT"}, "0", "go\nenv\n"},
		{"inner build", []string{"build", "-ldflags=-X github.com/egoist/mygo.production=1", "."}, "1", "go\nbuild\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cmd := exec.Command("sh", append([]string{"garble-go"}, tc.args...)...)
			cmd.Env = append(os.Environ(), "STUDIO_GARBLE=1", "STUDIO_GARBLE_INNER="+tc.inner,
				"STUDIO_REAL_GO="+filepath.Join(dir, "go"), "STUDIO_GARBLE_BIN="+filepath.Join(dir, "garble"))
			out, err := cmd.CombinedOutput()
			if err != nil {
				t.Fatalf("shim failed: %v\n%s", err, out)
			}
			if !strings.HasPrefix(string(out), tc.want) {
				t.Fatalf("wrong compiler route: %q", out)
			}
		})
	}
}

func TestGarbleShimMergesHUDOverlay(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("release shim requires a POSIX host")
	}
	dir := t.TempDir()
	for _, name := range []string{"go", "garble"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte("#!/bin/sh\nprintf '%s\\n' '"+name+"' \"$@\"\n"), 0700); err != nil {
			t.Fatal(err)
		}
	}
	existingOverlay := filepath.Join(dir, "mygo-overlay.json")
	if err := os.WriteFile(existingOverlay, []byte(`{"Replace":{"/app/main_gen.go":"/tmp/gen.go"}}`), 0600); err != nil {
		t.Fatal(err)
	}
	hudObf := filepath.Join(dir, "hud.obf.js")
	if err := os.WriteFile(hudObf, []byte("/* obf */"), 0600); err != nil {
		t.Fatal(err)
	}
	mergedOverlay := filepath.Join(dir, "studio-overlay.json")

	cmd := exec.Command("sh", "garble-go", "build", "-trimpath", "-ldflags", "-s -w -X github.com/egoist/mygo.production=1", "-overlay", existingOverlay, ".")
	cmd.Env = append(os.Environ(),
		"STUDIO_GARBLE=1",
		"STUDIO_GARBLE_INNER=0",
		"STUDIO_REAL_GO="+filepath.Join(dir, "go"),
		"STUDIO_GARBLE_BIN="+filepath.Join(dir, "garble"),
		"STUDIO_REPO_ROOT=/repo/root",
		"STUDIO_HUD_OVERLAY="+hudObf,
		"STUDIO_MERGED_OVERLAY="+mergedOverlay,
	)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("shim failed: %v\n%s", err, out)
	}
	wantPrefix := "garble\n-tiny\n-literals\n-seed=random\nbuild\n-overlay\n" + mergedOverlay + "\n-trimpath\n-ldflags\n-s -w -X github.com/egoist/mygo.production=1\n.\n"
	if string(out) != wantPrefix {
		t.Fatalf("unexpected args:\ngot:  %q\nwant: %q", string(out), wantPrefix)
	}
	raw, err := os.ReadFile(mergedOverlay)
	if err != nil {
		t.Fatal(err)
	}
	var parsed struct {
		Replace map[string]string `json:"Replace"`
	}
	if err := json.Unmarshal(raw, &parsed); err != nil {
		t.Fatal(err)
	}
	if parsed.Replace["/app/main_gen.go"] != "/tmp/gen.go" || parsed.Replace["/repo/root/pkg/host/composer_hud.js"] != hudObf {
		t.Fatalf("unexpected merged overlay: %+v", parsed.Replace)
	}
}
