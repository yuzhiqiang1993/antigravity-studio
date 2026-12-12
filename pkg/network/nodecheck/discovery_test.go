package nodecheck

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"runtime/debug"
	"strings"
	"testing"
)

func discoveryWrite(t *testing.T, path, data string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(data), 0600); err != nil {
		t.Fatal(err)
	}
}

func TestDiscoveryUsesExplicitClientLabels(t *testing.T) {
	home := t.TempDir()
	data := filepath.Join(home, ".local", "share")
	config := filepath.Join(home, ".config")
	fl := filepath.Join(data, "com.follow.clash")
	verge := filepath.Join(data, "io.github.clash-verge-rev.clash-verge-rev")
	party := filepath.Join(config, "mihomo-party")
	discoveryWrite(t, filepath.Join(fl, "profiles", "123.yaml"), "proxies: []")
	discoveryWrite(t, filepath.Join(fl, "database.sqlite"), "fake")
	discoveryWrite(t, filepath.Join(verge, "profiles", "R1.yaml"), "proxies: []")
	discoveryWrite(t, filepath.Join(verge, "profiles", "merge.yaml"), "rules: []")
	discoveryWrite(t, filepath.Join(verge, "profiles.yaml"), "items:\n- file: R1.yaml\n  name: 机场乙\n  type: remote\n- file: merge.yaml\n  name: Merge\n  type: merge\n")
	discoveryWrite(t, filepath.Join(party, "profiles", "sub1.yaml"), "proxies: []")
	discoveryWrite(t, filepath.Join(party, "profile.yaml"), "items:\n- id: sub1\n  name: 机场丙\n  type: remote\n")
	reads := 0
	expectedDB, _ := filepath.EvalSymlinks(filepath.Join(fl, "database.sqlite"))
	sources, _ := discoverAt(context.Background(), home, "linux", func(string) string { return "" }, func(ctx context.Context, path string) map[string]string {
		reads++
		if path != expectedDB {
			t.Fatal("unexpected metadata path")
		}
		return map[string]string{"123": "机场甲"}
	})
	if reads != 1 || len(sources) != 3 {
		t.Fatalf("got %d sources and %d metadata reads", len(sources), reads)
	}
	for i, want := range []string{"机场甲", "机场乙", "机场丙"} {
		if sources[i].Label != want || !filepath.IsAbs(sources[i].Path) {
			t.Fatalf("incorrect source %#v", sources[i])
		}
	}
}

func TestDiscoveryExcludesEscapingLinksAndUnsafeNames(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("symbolic link privileges vary")
	}
	root, external := t.TempDir(), t.TempDir()
	discoveryWrite(t, filepath.Join(external, "private.yaml"), "proxies: []")
	discoveryWrite(t, filepath.Join(root, "profiles", "local.yaml"), "proxies: []")
	if err := os.Symlink(filepath.Join(external, "private.yaml"), filepath.Join(root, "profiles", "escape.yaml")); err != nil {
		t.Fatal(err)
	}
	if insideFile(root, filepath.Join("profiles", "escape.yaml")) != "" {
		t.Fatal("allowed profile link outside known directory")
	}
	discoveryWrite(t, filepath.Join(root, "profiles.yaml"), "items:\n- file: local.yaml\n  name: https://secret.invalid/token\n  type: remote\n- file: ../escape.yaml\n  name: Escaped\n")
	labels, _ := profileIndex(sourceRoot{root, "Clash Verge Rev", "profiles.yaml"})
	if labels["local.yaml"] != "" || len(labels) != 1 {
		t.Fatalf("unsafe metadata accepted: %#v", labels)
	}
	got := ManualSource(filepath.Join(root, "https:secret.com.yaml"))
	if got.Label != "Local configuration" {
		t.Fatal("unsafe filename exposed")
	}
}

func TestKernelDiscoveryDoesNotExecuteFiles(t *testing.T) {
	dir := t.TempDir()
	name := "mihomo"
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	path := filepath.Join(dir, name)
	discoveryWrite(t, path, "not executable machine code")
	if runtime.GOOS != "windows" {
		if ValidKernel(path) {
			t.Fatal("non executable accepted")
		}
		if err := os.Chmod(path, 0700); err != nil {
			t.Fatal(err)
		}
	}
	if !ValidKernel(path) || ValidKernel(filepath.Join(dir, "FlClashCore")) || ValidKernel("mihomo") {
		t.Fatal("incorrect kernel file validation")
	}
	if AutomaticKernel(path) {
		t.Fatal("an arbitrary PATH executable cannot be auto-selected")
	}
	paths, _ := kernelCandidates(dir, runtime.GOOS, func(key string) string {
		if key == "PATH" {
			return dir
		}
		return ""
	})
	found := false
	for _, candidate := range paths {
		found = found || candidate == path
		if strings.Contains(candidate, "FlClashCore") {
			t.Fatal("FlClashCore offered as Mihomo CLI")
		}
	}
	if !found {
		t.Fatal("PATH kernel missing")
	}
}

func TestUserKernelCandidatesAndBuildIdentity(t *testing.T) {
	home := t.TempDir()
	for _, platform := range []string{"darwin", "linux"} {
		candidates, _ := kernelCandidates(home, platform, func(string) string { return "" })
		for _, expected := range userKernelCandidates(home) {
			found := false
			for _, candidate := range candidates {
				found = found || candidate == expected
			}
			if !found {
				t.Fatalf("missing user installation for %s", platform)
			}
		}
	}
	base := debug.BuildInfo{Path: "github.com/metacubex/mihomo", Main: debug.Module{Path: "github.com/metacubex/mihomo"}, Settings: []debug.BuildSetting{{Key: "GOOS", Value: runtime.GOOS}, {Key: "GOARCH", Value: runtime.GOARCH}}}
	if !compatibleKernelBuild(&base) {
		t.Fatal("matching build rejected")
	}
	for _, change := range []func(*debug.BuildInfo){
		func(info *debug.BuildInfo) { info.Path = "unrelated/main" },
		func(info *debug.BuildInfo) { info.Main.Path = "unrelated/module" },
		func(info *debug.BuildInfo) { info.Settings = nil },
		func(info *debug.BuildInfo) {
			info.Settings = []debug.BuildSetting{{Key: "GOOS", Value: "different"}, {Key: "GOARCH", Value: runtime.GOARCH}}
		},
		func(info *debug.BuildInfo) {
			info.Settings = []debug.BuildSetting{{Key: "GOOS", Value: runtime.GOOS}, {Key: "GOARCH", Value: "different"}}
		},
	} {
		info := base
		change(&info)
		if compatibleKernelBuild(&info) {
			t.Fatal("mismatched build accepted")
		}
	}
}

func TestUserKernelRequiresControlledPath(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Unix ownership and mode restrictions")
	}
	home, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	path := userKernelCandidates(home)[1]
	discoveryWrite(t, path, "this file is never executed")
	if err = os.Chmod(path, 0700); err != nil {
		t.Fatal(err)
	}
	if !secureUserKernelPath(path, home) {
		t.Fatal("private path rejected")
	}
	if automaticUserKernel(path, home) {
		t.Fatal("program without Mihomo build identity accepted")
	}
	parent := filepath.Dir(path)
	for _, mode := range []os.FileMode{0720, 0702} {
		if err = os.Chmod(parent, mode); err != nil {
			t.Fatal(err)
		}
		if secureUserKernelPath(path, home) {
			t.Fatal("writable ancestor accepted")
		}
	}
	if err = os.Chmod(parent, 0700); err != nil {
		t.Fatal(err)
	}
	if err = os.Rename(parent, parent+"-actual"); err != nil {
		t.Fatal(err)
	}
	if err = os.Symlink(parent+"-actual", parent); err != nil {
		t.Fatal(err)
	}
	if secureUserKernelPath(path, home) || automaticUserKernel(path, home) {
		t.Fatal("installation directory symlink accepted")
	}
}
