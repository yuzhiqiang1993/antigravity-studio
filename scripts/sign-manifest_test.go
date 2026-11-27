package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
)

func TestAppVersionMatchesPackagingConfig(t *testing.T) {
	config, err := os.ReadFile("../mygo.config.ts")
	if err != nil {
		t.Fatal(err)
	}
	match := regexp.MustCompile(`(?m)^\s*version:\s*"([^"]+)"`).FindSubmatch(config)
	if len(match) != 2 {
		t.Fatal("mygo.config.ts: application version not found")
	}
	if version := string(match[1]); version != model.AppVersion {
		t.Fatalf("runtime AppVersion %q differs from mygo.config.ts %q; update both before release", model.AppVersion, version)
	}
	nsh, err := os.ReadFile("../build/installer.nsh")
	if err != nil {
		t.Fatal(err)
	}
	coreVer := strings.SplitN(strings.SplitN(model.AppVersion, "-", 2)[0], "+", 2)[0]
	wantVI := `VIProductVersion "` + coreVer + `.0"`
	if !strings.Contains(string(nsh), wantVI) || !strings.Contains(string(nsh), `"FileVersion" "`+model.AppVersion+`"`) || !strings.Contains(string(nsh), `Antigravity-Studio-`+model.AppVersion+`-windows-x64.exe`) {
		t.Fatalf("build/installer.nsh version metadata is out of sync with AppVersion %q (want %s)", model.AppVersion, wantVI)
	}
}

func TestVerifyRejectsInvalidRelease(t *testing.T) {
	for _, tc := range []struct {
		name   string
		mutate func(t *testing.T, file string)
		want   string
	}{
		{"version", func(t *testing.T, file string) {
			rewriteManifest(t, file, func(m *UpdateManifest) { m.Version = "1.11.0" })
		}, "版本不匹配"},
		{"assetName", func(t *testing.T, file string) {
			rewriteManifest(t, file, func(m *UpdateManifest) { m.AssetName = "other.dmg" })
		}, "assetName 不匹配"},
		{"digest", func(t *testing.T, file string) { writeTestFile(t, file, []byte("tampered")) }, "SHA256 与清单不匹配"},
		{"size", func(t *testing.T, file string) { rewriteManifest(t, file, func(m *UpdateManifest) { m.Size++ }) }, "文件大小与清单不匹配"},
		{"missing manifest", func(t *testing.T, file string) { removeTestFile(t, file+".manifest.json") }, "缺少清单"},
		{"missing sha256", func(t *testing.T, file string) { removeTestFile(t, file+".sha256") }, "读取 SHA256 侧车失败"},
		{"wrong sha256", func(t *testing.T, file string) { writeTestFile(t, file+".sha256", []byte("wrong")) }, "SHA256 侧车摘要或文件名不匹配"},
		{"wrong checksum name", func(t *testing.T, file string) {
			hash, _, err := calcSHA256(file)
			if err != nil {
				t.Fatal(err)
			}
			writeTestFile(t, file+".sha256", []byte(hash+"  other.dmg\n"))
		}, "SHA256 侧车摘要或文件名不匹配"},
		{"missing signature", func(t *testing.T, file string) {}, "缺少签名侧车"},
		{"invalid signature", func(t *testing.T, file string) { writeTestFile(t, file+".manifest.json.sig", make([]byte, 64)) }, "公钥验签失败"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			file := filepath.Join(t.TempDir(), "Antigravity-Studio-1.12.0-macos-arm64.dmg")
			writeTestFile(t, file, []byte("installer fixture"))
			if err := cmdManifest("1.12.0", file); err != nil {
				t.Fatal(err)
			}
			tc.mutate(t, file)
			if err := cmdVerify(file, "v1.12.0"); err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("want %q, got %v", tc.want, err)
			}
		})
	}
}

func TestGenerateLatestGHAssets(t *testing.T) {
	out := filepath.Join(t.TempDir(), "latest.json")
	assets := []byte(`[{"name":"installer.dmg","url":"https://github.com/owner/repo/releases/download/untagged-draft/installer.dmg","size":42,"contentType":"application/x-apple-diskimage"},{"name":"latest.json"}]`)
	for _, prerelease := range []bool{false, true} {
		if err := cmdGenerateLatest("v1.12.0", "notes", "owner/repo", out, assets, prerelease); err != nil {
			t.Fatal(err)
		}
		data, err := os.ReadFile(out)
		if err != nil {
			t.Fatal(err)
		}
		var metadata LatestMetadata
		if err := json.Unmarshal(data, &metadata); err != nil {
			t.Fatal(err)
		}
		if metadata.Prerelease != prerelease || metadata.Draft || len(metadata.Assets) != 1 {
			t.Fatalf("unexpected metadata: %+v", metadata)
		}
		a := metadata.Assets[0]
		if a.DownloadURL != "https://github.com/owner/repo/releases/download/v1.12.0/installer.dmg" || a.SizeBytes != 42 || a.ContentType != "application/x-apple-diskimage" || !strings.Contains(string(data), `"browser_download_url"`) {
			t.Fatalf("gh fields were not converted to client REST metadata: %s", data)
		}
	}
	for _, input := range []string{
		`[]`,
		`[{"name":"installer.dmg","size":42,"contentType":"application/octet-stream"}]`,
		`[{"name":"installer.dmg","url":"not-a-url","size":42,"contentType":"application/octet-stream"}]`,
		`[{"name":"installer.dmg","url":"https://example.com/file","contentType":"application/octet-stream"}]`,
		`[{"name":"installer.dmg","url":"https://example.com/file","size":42}]`,
		`[{"name":"installer.dmg","browser_download_url":"https://example.com/file","size":42,"content_type":"application/octet-stream"}]`,
	} {
		if err := cmdGenerateLatest("v1.12.0", "notes", "owner/repo", out, []byte(input), false); err == nil {
			t.Fatalf("accepted incomplete gh metadata: %s", input)
		}
	}
}

func rewriteManifest(t *testing.T, file string, mutate func(*UpdateManifest)) {
	t.Helper()
	data, err := os.ReadFile(file + ".manifest.json")
	if err != nil {
		t.Fatal(err)
	}
	var m UpdateManifest
	if err := json.Unmarshal(data, &m); err != nil {
		t.Fatal(err)
	}
	mutate(&m)
	data, err = json.Marshal(m)
	if err != nil {
		t.Fatal(err)
	}
	writeTestFile(t, file+".manifest.json", data)
}

func writeTestFile(t *testing.T, path string, data []byte) {
	t.Helper()
	if err := os.WriteFile(path, data, 0600); err != nil {
		t.Fatal(err)
	}
}

func removeTestFile(t *testing.T, path string) {
	t.Helper()
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
}
