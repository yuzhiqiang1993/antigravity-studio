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
		name     string
		args     []string
		inner    string
		extraEnv []string
		want     string
	}{
		{"bindings generator", []string{"build", "-v", "-o", "generator", "."}, "0", nil, "go\nbuild\n"},
		{"packaged app", []string{"build", "-trimpath", "-tags", "mygo_noinspector", "-ldflags", "-s -w -X github.com/egoist/mygo.production=1", "."}, "0", []string{"GOOS=darwin"}, "garble\n-tiny\n-literals\n-seed=random\nbuild\n-tags\nmygo_noinspector,studio_release\n"},
		{"packaged windows app skips literals", []string{"build", "-trimpath", "-tags", "mygo_noinspector", "-ldflags", "-s -w -X github.com/egoist/mygo.production=1", "."}, "0", []string{"GOOS=windows"}, "garble\n-tiny\n-seed=random\nbuild\n-tags\nmygo_noinspector,studio_release\n"},
		{"packaged windows app explicit literals override", []string{"build", "-trimpath", "-tags", "mygo_noinspector", "-ldflags", "-s -w -X github.com/egoist/mygo.production=1", "."}, "0", []string{"GOOS=windows", "STUDIO_GARBLE_LITERALS=1"}, "garble\n-tiny\n-literals\n-seed=random\nbuild\n-tags\nmygo_noinspector,studio_release\n"},
		{"other command", []string{"env", "GOROOT"}, "0", nil, "go\nenv\n"},
		{"inner build", []string{"build", "-ldflags=-X github.com/egoist/mygo.production=1", "."}, "1", nil, "go\nbuild\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cmd := exec.Command("sh", append([]string{"garble-go"}, tc.args...)...)
			cmd.Env = append(os.Environ(), "STUDIO_GARBLE=1", "STUDIO_GARBLE_INNER="+tc.inner,
				"STUDIO_REAL_GO="+filepath.Join(dir, "go"), "STUDIO_GARBLE_BIN="+filepath.Join(dir, "garble"))
			cmd.Env = append(cmd.Env, tc.extraEnv...)
			out, err := cmd.CombinedOutput()
			if err != nil {
				t.Fatalf("shim failed: %v\n%s", err, out)
			}
			if !strings.HasPrefix(string(out), tc.want) {
				t.Fatalf("wrong compiler route:\ngot:  %q\nwant: %q", out, tc.want)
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

	cmd := exec.Command("sh", "garble-go", "build", "-trimpath", "-tags", "mygo_noinspector", "-ldflags", "-s -w -X github.com/egoist/mygo.production=1", "-overlay", existingOverlay, ".")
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
	wantPrefix := "garble\n-tiny\n-literals\n-seed=random\nbuild\n-overlay\n" + mergedOverlay + "\n-tags\nmygo_noinspector,studio_release\n-trimpath\n-ldflags\n-s -w -X github.com/egoist/mygo.production=1\n.\n"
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

func TestGarbleShimInvokesReleaseObfTool(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("release shim requires a POSIX host")
	}
	dir := t.TempDir()
	for _, name := range []string{"go", "garble"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte("#!/bin/sh\nprintf '%s\\n' '"+name+"' \"$@\"\n"), 0700); err != nil {
			t.Fatal(err)
		}
	}
	releaseObfStub := filepath.Join(dir, "releaseobf")
	stubScript := "#!/bin/sh\nwhile [ $# -gt 0 ]; do\n  if [ \"$1\" = \"-out-overlay\" ]; then\n    printf '{\"Replace\":{\"/encrypted\":\"/pack\"}}' > \"$2\"\n    shift 2\n    continue\n  fi\n  shift\ndone\n"
	if err := os.WriteFile(releaseObfStub, []byte(stubScript), 0700); err != nil {
		t.Fatal(err)
	}
	mergedOverlay := filepath.Join(dir, "studio-overlay.json")
	workDir := filepath.Join(dir, "obfwork")

	cmd := exec.Command("sh", "garble-go", "build", "-trimpath", "-tags=mygo_noinspector", "-ldflags", "-s -w -X github.com/egoist/mygo.production=1", ".")
	cmd.Env = append(os.Environ(),
		"STUDIO_GARBLE=1",
		"STUDIO_GARBLE_INNER=0",
		"STUDIO_REAL_GO="+filepath.Join(dir, "go"),
		"STUDIO_GARBLE_BIN="+filepath.Join(dir, "garble"),
		"STUDIO_RELEASEOBF_BIN="+releaseObfStub,
		"STUDIO_MERGED_OVERLAY="+mergedOverlay,
		"STUDIO_OBF_WORKDIR="+workDir,
	)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("shim failed: %v\n%s", err, out)
	}
	want := "garble\n-tiny\n-literals\n-seed=random\nbuild\n-overlay\n" + mergedOverlay + "\n-tags\nmygo_noinspector,studio_release\n-trimpath\n-ldflags\n-s -w -X github.com/egoist/mygo.production=1\n.\n"
	if string(out) != want {
		t.Fatalf("unexpected args:\ngot:  %q\nwant: %q", string(out), want)
	}
}
