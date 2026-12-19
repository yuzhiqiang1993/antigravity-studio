package nodecheck

import (
	"crypto/md5"
	"encoding/hex"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func flClashCacheFixture(t *testing.T, profiles, id, identity, nodeName string) string {
	t.Helper()
	dir := filepath.Join(profiles, "providers", id, "proxies")
	if err := os.MkdirAll(dir, 0700); err != nil {
		t.Fatal(err)
	}
	digest := md5.Sum([]byte(identity))
	proxy := strings.Replace(sampleProxy, "Japan 01", nodeName, 1)
	return writeProfileFixture(t, dir, hex.EncodeToString(digest[:]), "proxies:\n  - "+strings.ReplaceAll(proxy, "\n", "\n    "))
}

func TestProfileFlClashResolvesOnlyDeclaredProfileProviderCache(t *testing.T) {
	profiles := filepath.Join(t.TempDir(), "profiles")
	if err := os.Mkdir(profiles, 0700); err != nil {
		t.Fatal(err)
	}
	url := "https://never-request.example.invalid/sub?token=private"
	flClashCacheFixture(t, profiles, "123", "Airport A@"+url, "Japan Current")
	flClashCacheFixture(t, profiles, "123", url, "Japan Old")
	flClashCacheFixture(t, profiles, "456", "Airport B@"+url, "Wrong Profile")
	flClashCacheFixture(t, profiles, "123", "proxy-providers/Local", "Japan Local")
	path := writeProfileFixture(t, profiles, "123.yaml", `proxy-providers:
  Airport A:
    type: http
    url: `+url+`
    path: stale.yaml
  Airport B:
    type: http
    url: `+url+`
  Local:
    type: file
    path: ignored.yaml
`)
	nodes, skipped, _, err := LoadProfile(Source{Path: path, Label: "My Airport", Client: "FlClash"})
	if err != nil || len(nodes) != 2 || skipped != 1 {
		t.Fatalf("nodes=%d skipped=%d err=%v", len(nodes), skipped, err)
	}
	if nodes[0].Name != "Japan Current" || nodes[1].Name != "Japan Local" || nodes[0].Provider != "My Airport · Airport A" {
		t.Fatal("wrong cache or provider identity selected")
	}
	if _, ok := flClashProviderCachePath(Source{Path: filepath.Join(profiles, "unknown.yaml")}, "Airport A", profileFields{"url": newTextField(url)}, nil); ok {
		t.Fatal("accepted unknown profile ID")
	}
}

func TestProfileFlClashLegacyCacheAndSiblingSymlink(t *testing.T) {
	profiles := filepath.Join(t.TempDir(), "profiles")
	if err := os.Mkdir(profiles, 0700); err != nil {
		t.Fatal(err)
	}
	url := "https://never-request.example.invalid/sub"
	legacy := flClashCacheFixture(t, profiles, "123", url, "Japan Legacy")
	path := writeProfileFixture(t, profiles, "123.yaml", "proxy-providers:\n  Airport:\n    type: http\n    url: "+url+"\n")
	source := Source{Path: path, Label: "Airport", Client: "FlClash"}
	nodes, skipped, _, err := LoadProfile(source)
	if err != nil || len(nodes) != 1 || skipped != 0 || nodes[0].Name != "Japan Legacy" {
		t.Fatalf("nodes=%d skipped=%d err=%v", len(nodes), skipped, err)
	}
	if err := os.Remove(legacy); err != nil {
		t.Fatal(err)
	}
	sibling := flClashCacheFixture(t, profiles, "456", url, "Wrong Profile")
	if err := os.Symlink(sibling, legacy); err != nil {
		t.Skip("symlink unsupported")
	}
	nodes, skipped, _, err = LoadProfile(source)
	if err != nil || len(nodes) != 0 || skipped != 1 {
		t.Fatal("read another profile through provider symlink")
	}
}
