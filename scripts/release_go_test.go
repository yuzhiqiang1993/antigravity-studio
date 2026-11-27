package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func runReleaseGoShim(t *testing.T, extraEnv []string, args ...string) ([]string, error) {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("release-go is a POSIX sh wrapper")
	}
	tmp := t.TempDir()
	fakeGo := filepath.Join(tmp, "fake-go")
	logFile := filepath.Join(tmp, "args.log")
	script := "#!/bin/sh\nfor a in \"$@\"; do printf '%s\\n' \"$a\"; done > " + logFile + "\n"
	if err := os.WriteFile(fakeGo, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	shimPath, err := filepath.Abs("release-go")
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command("/bin/sh", append([]string{shimPath}, args...)...)
	env := []string{
		"PATH=" + os.Getenv("PATH"),
		"STUDIO_REAL_GO=" + fakeGo,
	}
	cmd.Env = append(env, extraEnv...)
	out, runErr := cmd.CombinedOutput()
	if runErr != nil {
		return []string{string(out)}, runErr
	}
	data, err := os.ReadFile(logFile)
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimRight(string(data), "\n"), "\n")
	return lines, nil
}

func TestReleaseGoShimPassthroughWhenUnconfiguredOrNonProduction(t *testing.T) {
	lines, err := runReleaseGoShim(t, nil, "build", "-ldflags", "-s -w -X github.com/egoist/mygo.production=1", ".")
	if err != nil {
		t.Fatalf("unexpected error: %v (%v)", err, lines)
	}
	got := strings.Join(lines, "|")
	want := "build|-ldflags|-s -w -X github.com/egoist/mygo.production=1|."
	if got != want {
		t.Fatalf("got %q, want %q", got, want)
	}

	lines, err = runReleaseGoShim(t, []string{"ANTIGRAVITY_GOOGLE_CLIENT_SECRET=test-secret"}, "build", "-o", "gen", ".")
	if err != nil {
		t.Fatalf("unexpected error: %v (%v)", err, lines)
	}
	if strings.Contains(strings.Join(lines, " "), "test-secret") {
		t.Fatalf("must not inject into non-production build: %v", lines)
	}
}

func TestReleaseGoShimInjectsOAuthLdflags(t *testing.T) {
	env := []string{
		"ANTIGRAVITY_GOOGLE_CLIENT_ID=example.desktop.invalid",
		"ANTIGRAVITY_GOOGLE_CLIENT_SECRET=sec-xyz-456",
	}
	lines, err := runReleaseGoShim(t, env,
		"build",
		"-ldflags", "-s -w -X github.com/egoist/mygo.production=1",
		"-o", "out/Antigravity Studio",
		".",
	)
	if err != nil {
		t.Fatalf("unexpected error: %v (%v)", err, lines)
	}
	if len(lines) != 6 || lines[0] != "build" || lines[1] != "-ldflags" || lines[4] != "out/Antigravity Studio" {
		t.Fatalf("unexpected arg structure: %#v", lines)
	}
	wantLd := "-s -w -X github.com/egoist/mygo.production=1 " +
		"-X github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/auth.GoogleClientID=example.desktop.invalid " +
		"-X github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/auth.GoogleClientSecret=sec-xyz-456"
	if lines[2] != wantLd {
		t.Fatalf("ldflags = %q, want %q", lines[2], wantLd)
	}
}

func TestReleaseGoShimSupportsEqualsLdflagsAndRejectsUnsafeValue(t *testing.T) {
	lines, err := runReleaseGoShim(t,
		[]string{"ANTIGRAVITY_GOOGLE_CLIENT_SECRET=sec-eq"},
		"build", "-ldflags=-s -w -X github.com/egoist/mygo.production=1", ".",
	)
	if err != nil {
		t.Fatalf("unexpected error: %v (%v)", err, lines)
	}
	if len(lines) != 3 || !strings.HasSuffix(lines[1], "-X github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/auth.GoogleClientSecret=sec-eq") {
		t.Fatalf("unexpected args for -ldflags=: %#v", lines)
	}

	if _, err := runReleaseGoShim(t,
		[]string{"ANTIGRAVITY_GOOGLE_CLIENT_SECRET=bad value"},
		"build", "-ldflags", "-X github.com/egoist/mygo.production=1", ".",
	); err == nil {
		t.Fatal("expected error for secret containing whitespace")
	}
}
