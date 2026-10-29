package main

import (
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
		{"packaged app", []string{"build", "-trimpath", "-ldflags", "-s -w -X github.com/egoist/mygo.production=1", "."}, "0", "garble\n-literals\nbuild\n"},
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
