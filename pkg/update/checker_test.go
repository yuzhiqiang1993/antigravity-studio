package update

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"encoding/pem"
	"errors"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

var (
	testSigningPubPEM  string
	testSigningPrivKey ed25519.PrivateKey
)

func init() {
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		panic(err)
	}
	der, err := x509.MarshalPKIXPublicKey(pub)
	if err != nil {
		panic(err)
	}
	testSigningPubPEM = string(pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: der}))
	testSigningPrivKey = priv
}

type fakeTransport func(*http.Request) (*http.Response, error)

func (f fakeTransport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func fakeResponse(r *http.Request, code int, body []byte) *http.Response {
	return &http.Response{StatusCode: code, Body: io.NopCloser(bytes.NewReader(body)), Header: make(http.Header), Request: r}
}

func releaseAsset(name string) model.ReleaseAsset {
	return model.ReleaseAsset{Name: name, DownloadURL: "https://github.com/example/releases/download/v1.2.0/" + url.PathEscape(name), SizeBytes: 42}
}

func signEmbeddedRelease(version string, privKey ed25519.PrivateKey, rm model.ReleaseManifest, assets ...model.ReleaseAsset) *model.ReleaseInfo {
	raw, err := json.Marshal(rm)
	if err != nil {
		panic(err)
	}
	return &model.ReleaseInfo{
		TagName:      "v" + version,
		HTMLURL:      "https://github.com/example/releases/tag/v" + version,
		Assets:       assets,
		ManifestB64:  base64.StdEncoding.EncodeToString(raw),
		SignatureB64: base64.StdEncoding.EncodeToString(ed25519.Sign(privKey, raw)),
	}
}

func signedReleaseWithVersion(version string, names ...string) *model.ReleaseInfo {
	assets := make([]model.ReleaseAsset, 0, len(names))
	items := make([]model.ReleaseManifestAsset, 0, len(names))
	dummySHA := strings.Repeat("ab", sha256.Size)
	for _, name := range names {
		a := releaseAsset(name)
		assets = append(assets, a)
		items = append(items, model.ReleaseManifestAsset{AssetName: name, SHA256: dummySHA, Size: a.SizeBytes})
	}
	return signEmbeddedRelease(version, testSigningPrivKey, model.ReleaseManifest{Version: version, Assets: items}, assets...)
}

func signedRelease(names ...string) *model.ReleaseInfo {
	return signedReleaseWithVersion("1.2.0", names...)
}

func TestUpdateCheckSelectsPlatformAsset(t *testing.T) {
	release := signedRelease("Antigravity Studio Setup 1.2.0 amd64.exe")
	checker := &Checker{client: &http.Client{Transport: fakeTransport(func(r *http.Request) (*http.Response, error) {
		if !strings.HasPrefix(r.Header.Get("User-Agent"), "AntigravityStudio/") {
			t.Errorf("unexpected User-Agent: %q", r.Header.Get("User-Agent"))
		}
		raw, _ := json.Marshal(release)
		return fakeResponse(r, 200, raw), nil
	})}}
	got, err := checker.Check(context.Background(), "1.1.0", "https://example.invalid/latest.json")
	if err != nil {
		t.Fatal(err)
	}
	result := buildResultResolvedWithKey(got, "1.1.0", "windows", "amd64", testSigningPubPEM)
	if !result.HasUpdate || result.LatestVersion != "1.2.0" || result.AssetSize != 42 || result.DownloadURL == "" {
		t.Fatalf("unexpected result: %+v", result)
	}
	if got := resolvePlatformAssetWithKey(got, "windows", "arm64", testSigningPubPEM); got != nil {
		t.Fatalf("must not fall back to amd64: %+v", got)
	}
}

func TestUpdateAssetSelectionMatchesMyGoProductAndPlatform(t *testing.T) {
	for _, tc := range []struct{ os, arch, name string }{
		{"windows", "amd64", "Antigravity Studio Setup 1.2.0 amd64.exe"},
		{"windows", "arm64", "Antigravity Studio Setup 1.2.0 arm64.exe"},
		{"windows", "amd64", "antigravity-studio-setup-1.2.0-amd64.exe"},
		{"windows", "arm64", "antigravity-studio-setup-1.2.0-arm64.exe"},
		{"darwin", "amd64", "Antigravity Studio 1.2.0 amd64.dmg"},
		{"darwin", "arm64", "Antigravity Studio 1.2.0 arm64.dmg"},
		{"darwin", "arm64", "Antigravity Studio 1.2.0.dmg"},
		{"darwin", "amd64", "antigravity-studio-1.2.0-amd64.dmg"},
		{"darwin", "arm64", "antigravity-studio-1.2.0-arm64.dmg"},
		{"linux", "amd64", "antigravity-studio_1.2.0_amd64.deb"},
		{"linux", "arm64", "antigravity-studio_1.2.0_arm64.deb"},
		{"linux", "amd64", "antigravity-studio-1.2.0-linux-amd64.tar.gz"},
		{"linux", "arm64", "antigravity-studio-1.2.0-linux-arm64.tar.gz"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := signedRelease("Antigravity-Studio-1.2.0-windows-x64.exe", "Antigravity-Studio-1.2.0-macos-arm64.dmg", tc.name)
			got := buildResultResolvedWithKey(r, "1.1.0", tc.os, tc.arch, testSigningPubPEM)
			if got.AssetName != tc.name || got.DownloadURL == "" {
				t.Fatalf("unexpected selection: %+v", got)
			}
		})
	}
	for _, name := range []string{
		"Antigravity-Studio-1.2.0-windows-x64.exe", "Antigravity-Studio-1.2.0-windows-amd64.exe",
		"Antigravity-Studio-1.2.0-macos-arm64.dmg", "Antigravity-Studio-1.2.0-linux-x64.deb",
		"Antigravity Studio.exe", "Antigravity Studio Setup 1.2.0 x64.exe",
		"Other Setup 1.2.0 amd64.exe", "Antigravity Studio Setup 1.3.0 amd64.exe",
		"Antigravity Studio Setup 1.2.0 amd64.exe.bak", "antigravity-studio-1.2.0-linux-amd64.AppImage",
	} {
		for _, os := range []string{"windows", "darwin", "linux"} {
			if got := resolvePlatformAssetWithKey(signedRelease(name), os, "amd64", testSigningPubPEM); got != nil {
				t.Errorf("accepted unproven product/format/version %s: %+v", name, got)
			}
		}
	}
	r := signedRelease("Antigravity Studio Setup 1.2.0 amd64.exe")
	for _, target := range [][2]string{{"not-windows", "amd64"}, {"windows", "x64"}, {"windows", "386"}} {
		if resolvePlatformAssetWithKey(r, target[0], target[1], testSigningPubPEM) != nil {
			t.Errorf("accepted unsupported target %v", target)
		}
	}
	r.Assets = append(r.Assets, r.Assets[0])
	if resolvePlatformAssetWithKey(r, "windows", "amd64", testSigningPubPEM) != nil {
		t.Fatal("ambiguous duplicate accepted")
	}
	pre := signedReleaseWithVersion("1.2.0-rc-1+build", "antigravity-studio_1.2.0~rc.1~build_amd64.deb")
	if resolvePlatformAssetWithKey(pre, "linux", "amd64", testSigningPubPEM) == nil {
		t.Fatal("MyGo Debian prerelease naming not recognized")
	}
}

func TestPublishedReleaseNamingBoundary(t *testing.T) {
	for _, tc := range []struct {
		os, arch, suffix string
		canLaunch        bool
	}{
		{"darwin", "arm64", "macos-arm64.dmg", true},
		{"darwin", "amd64", "macos-x64.dmg", true},
		{"windows", "amd64", "windows-x64.exe", true},
		{"linux", "amd64", "linux-x64.tar.gz", false},
		{"linux", "amd64", "linux-x64.deb", false},
		{"linux", "arm64", "linux-arm64.tar.gz", false},
		{"linux", "arm64", "linux-arm64.deb", false},
	} {
		for _, version := range []string{"1.11.0", "1.12.0", "1.13.0"} {
			name := "Antigravity-Studio-" + version + "-" + tc.suffix
			r := signedReleaseWithVersion(version, name)
			want := version != "1.11.0"
			if got := resolvePlatformAssetWithKey(r, tc.os, tc.arch, testSigningPubPEM); (got != nil) != want {
				t.Errorf("unexpected selection for %s: %+v", name, got)
			}
			wantLaunch := want && tc.canLaunch
			if canLaunchInstaller(tc.os, tc.arch, name) != wantLaunch {
				t.Errorf("unexpected installer eligibility: %s", name)
			}
			otherArch := "arm64"
			if tc.arch == "arm64" {
				otherArch = "amd64"
			}
			if resolvePlatformAssetWithKey(r, tc.os, otherArch, testSigningPubPEM) != nil || canLaunchInstaller(tc.os, otherArch, name) {
				t.Errorf("accepted wrong architecture: %s", name)
			}
			r.SignatureB64 = ""
			if resolvePlatformAssetWithKey(r, tc.os, tc.arch, testSigningPubPEM) != nil {
				t.Errorf("accepted unsigned installer: %s", name)
			}
		}
	}
}

func TestUpdateResultRequiresSignatureMetadata(t *testing.T) {
	name := "Antigravity Studio Setup 1.2.0 amd64.exe"
	dummySHA := strings.Repeat("ab", sha256.Size)
	for _, mutate := range []func(*model.ReleaseInfo){
		func(r *model.ReleaseInfo) { r.ManifestB64 = "" },
		func(r *model.ReleaseInfo) { r.SignatureB64 = "" },
		func(r *model.ReleaseInfo) {
			r.SignatureB64 = base64.StdEncoding.EncodeToString(make([]byte, ed25519.SignatureSize))
		},
		func(r *model.ReleaseInfo) {
			*r = *signEmbeddedRelease("1.2.0", testSigningPrivKey, model.ReleaseManifest{
				Version: "1.3.0",
				Assets:  []model.ReleaseManifestAsset{{AssetName: name, SHA256: dummySHA, Size: 42}},
			}, r.Assets...)
		},
		func(r *model.ReleaseInfo) {
			*r = *signEmbeddedRelease("1.2.0", testSigningPrivKey, model.ReleaseManifest{
				Version: "1.2.0",
				Assets:  []model.ReleaseManifestAsset{{AssetName: "other.exe", SHA256: dummySHA, Size: 42}},
			}, r.Assets...)
		},
		func(r *model.ReleaseInfo) {
			*r = *signEmbeddedRelease("1.2.0", testSigningPrivKey, model.ReleaseManifest{
				Version: "1.2.0",
				Assets: []model.ReleaseManifestAsset{
					{AssetName: name, SHA256: dummySHA, Size: 42},
					{AssetName: name, SHA256: dummySHA, Size: 42},
				},
			}, r.Assets...)
		},
		func(r *model.ReleaseInfo) {
			*r = *signEmbeddedRelease("1.2.0", testSigningPrivKey, model.ReleaseManifest{
				Version: "1.2.0",
				Assets:  []model.ReleaseManifestAsset{{AssetName: name, SHA256: dummySHA, Size: 43}},
			}, r.Assets...)
		},
	} {
		r := signedRelease(name)
		mutate(r)
		if resolvePlatformAssetWithKey(r, "windows", "amd64", testSigningPubPEM) != nil {
			t.Fatal("service must not cache an asset without complete signing metadata")
		}
		got := buildResultResolvedWithKey(r, "1.1.0", "windows", "amd64", testSigningPubPEM)
		if !got.HasUpdate || got.AssetName != name || got.DownloadURL != "" || got.ReleaseURL == "" {
			t.Fatalf("missing metadata must retain release/asset but disable download: %+v", got)
		}
	}
	r := signedRelease("Antigravity-Studio-1.2.0-windows-x64.exe")
	got := buildResultResolvedWithKey(r, "1.1.0", "windows", "amd64", testSigningPubPEM)
	if !got.HasUpdate || got.AssetName != "" || got.DownloadURL != "" || got.ReleaseURL == "" {
		t.Fatalf("unsafe product must retain only release information: %+v", got)
	}
}

func TestLinuxSignedManualFallback(t *testing.T) {
	archive := "antigravity-studio-1.2.0-linux-amd64.tar.gz"
	deb := "antigravity-studio_1.2.0_amd64.deb"
	r := signedRelease(deb)
	r.Assets = append(r.Assets, releaseAsset(archive))
	if got := resolvePlatformAssetWithKey(r, "linux", "amd64", testSigningPubPEM); got == nil || got.Name != deb {
		t.Fatalf("unsigned archive must not hide signed deb: %+v", got)
	}
	r = signedRelease(deb, archive)
	if got := resolvePlatformAssetWithKey(r, "linux", "amd64", testSigningPubPEM); got == nil || got.Name != archive {
		t.Fatalf("prefer signed distro-neutral archive: %+v", got)
	}
}

func TestInstallerLaunchIsNotInstallation(t *testing.T) {
	for _, tc := range []struct {
		os, arch, name string
		launch         bool
	}{
		{"windows", "amd64", "Antigravity Studio Setup 1.2.0 amd64.exe", true},
		{"windows", "amd64", "Antigravity-Studio-1.12.0-windows-x64.exe", true},
		{"darwin", "amd64", "Antigravity-Studio-1.12.0-macos-x64.dmg", true},
		{"darwin", "arm64", "Antigravity-Studio-1.12.0-macos-arm64.dmg", true},
		{"windows", "arm64", "Antigravity Studio Setup 1.2.0 amd64.exe", false},
		{"windows", "amd64", "Antigravity Studio.exe", false},
		{"darwin", "arm64", "Antigravity Studio 1.2.0 arm64.dmg", true},
		{"darwin", "arm64", "Antigravity Studio 1.2.0.dmg", true},
		{"darwin", "arm64", "antigravity-studio-1.2.0-arm64.dmg", true},
		{"darwin", "arm64", "antigravity-studio-1.2.0.dmg", true},
		{"darwin", "amd64", "antigravity-studio-1.2.0-arm64.dmg", false},
		{"windows", "amd64", "antigravity-studio-setup-1.2.0-amd64.exe", true},
		{"windows", "arm64", "antigravity-studio-setup-1.2.0-amd64.exe", false},
		{"darwin", "arm64", "unknown.pkg", false},
		{"linux", "amd64", "antigravity-studio_1.2.0_amd64.deb", false},
		{"linux", "amd64", "antigravity-studio-1.2.0-linux-amd64.tar.gz", false},
		{"linux", "amd64", "update.AppImage", false},
	} {
		t.Run(tc.os+tc.name+tc.arch, func(t *testing.T) {
			dir := filepath.Join(t.TempDir(), "更新 空格 & % ! '")
			if err := os.Mkdir(dir, 0o700); err != nil {
				t.Fatal(err)
			}
			path := filepath.Join(dir, tc.name)
			if err := os.WriteFile(path, []byte("fixture"), 0o600); err != nil {
				t.Fatal(err)
			}
			calls := 0
			failure := errors.New("fake launch refused")
			err := launchInstaller(path, tc.os, tc.arch, func(command string, args ...string) error {
				calls++
				if tc.os == "windows" && (command != path || len(args) != 0) {
					t.Fatalf("path interpreted by shell: %s %v", command, args)
				}
				if tc.os == "darwin" && (command != "open" || !reflect.DeepEqual(args, []string{path})) {
					t.Fatalf("bad open command: %s %v", command, args)
				}
				return failure
			})
			if tc.launch {
				if calls != 1 || !errors.Is(err, failure) {
					t.Fatalf("launch error lost: calls=%d err=%v", calls, err)
				}
			} else if calls != 0 || err == nil || !strings.Contains(err.Error(), "手动安装") {
				t.Fatalf("manual artifact executed: calls=%d err=%v", calls, err)
			}
		})
	}
}

func TestDownloadCancellationRemovesPartialArtifact(t *testing.T) {
	asset := releaseAsset("Antigravity Studio 1.2.0 arm64.dmg")
	payload := make([]byte, 128<<10)
	asset.SizeBytes = int64(len(payload))
	digest := sha256.Sum256(payload)
	release := signEmbeddedRelease("1.2.0", testSigningPrivKey, model.ReleaseManifest{
		Version: "1.2.0",
		Assets:  []model.ReleaseManifestAsset{{AssetName: asset.Name, SHA256: hex.EncodeToString(digest[:]), Size: asset.SizeBytes}},
	}, asset)

	dir := t.TempDir()
	d := NewDownloaderWithTransport(dir, fakeTransport(func(r *http.Request) (*http.Response, error) {
		return fakeResponse(r, http.StatusOK, payload), nil
	}))
	d.signingKey = testSigningPubPEM
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	artifact, err := d.Download(ctx, release, asset, func(p model.UpdateDownloadProgress) {
		if p.Done || p.BytesDownloaded <= 0 || p.BytesDownloaded >= asset.SizeBytes {
			t.Errorf("expected partial progress before cancellation, got %+v", p)
		}
		cancel()
	})
	if artifact != nil || !errors.Is(err, context.Canceled) {
		t.Fatalf("expected cancellation without an artifact, got %+v, %v", artifact, err)
	}
	if files, err := os.ReadDir(dir); err != nil || len(files) != 0 {
		t.Fatalf("cancelled download left files: %v, %v", files, err)
	}
}

func TestUpdateArtifactTrustLifecycle(t *testing.T) {
	key, privateKey := testKeyPair(t)
	payload := []byte("trusted-update")
	digest := sha256.Sum256(payload)
	asset := releaseAsset("Antigravity Studio 1.2.0 arm64.dmg")
	asset.SizeBytes = int64(len(payload))
	validRM := model.ReleaseManifest{
		Version: "1.2.0",
		Assets:  []model.ReleaseManifestAsset{{AssetName: asset.Name, SHA256: hex.EncodeToString(digest[:]), Size: asset.SizeBytes}},
	}
	for _, scenario := range []string{"trusted", "bad-signature", "bad-digest", "wrong-name", "wrong-version", "missing-signature"} {
		t.Run(scenario, func(t *testing.T) {
			rm := validRM
			if scenario == "wrong-name" {
				rm.Assets = []model.ReleaseManifestAsset{{AssetName: "Antigravity-Studio-1.2.0-macos-arm64.dmg", SHA256: hex.EncodeToString(digest[:]), Size: asset.SizeBytes}}
			}
			if scenario == "wrong-version" {
				rm.Version = "1.3.0"
			}
			rel := signEmbeddedRelease("1.2.0", privateKey, rm, asset)
			if scenario == "missing-signature" {
				rel.SignatureB64 = ""
			}
			if scenario == "bad-signature" {
				rel.SignatureB64 = base64.StdEncoding.EncodeToString(make([]byte, ed25519.SignatureSize))
			}

			d := NewDownloaderWithTransport(t.TempDir(), nil)
			d.signingKey = key
			bodyRequests := 0
			d.client.Transport = fakeTransport(func(r *http.Request) (*http.Response, error) {
				bodyRequests++
				body := append([]byte(nil), payload...)
				if scenario == "bad-digest" {
					body[0] ^= 0xff
				}
				return fakeResponse(r, 200, body), nil
			})
			artifact, err := d.Download(context.Background(), rel, asset, nil)
			if scenario != "trusted" {
				if err == nil {
					t.Fatal("accepted untrusted artifact")
				}
				if scenario != "bad-digest" && bodyRequests != 0 {
					t.Fatal("downloaded payload before trust verification")
				}
				if _, err := os.Stat(filepath.Join(d.downloadDir, asset.Name)); !os.IsNotExist(err) {
					t.Fatal("published untrusted artifact")
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if err := verifyDownloadedArtifact(*artifact, key); err != nil {
				t.Fatalf("valid artifact failed revalidation: %v", err)
			}
			if _, err := d.Download(context.Background(), rel, asset, nil); err != nil {
				t.Fatalf("cache: %v", err)
			}
			if bodyRequests != 1 {
				t.Fatal("cache downloaded payload again")
			}
			changed := *artifact.Manifest
			changed.AssetName = "different.dmg"
			forged := *artifact
			forged.Manifest = &changed
			if verifyDownloadedArtifact(forged, key) == nil {
				t.Fatal("trusted unsigned manifest fields")
			}
			renamed := filepath.Join(d.downloadDir, "renamed.dmg")
			if err := os.Rename(artifact.FilePath, renamed); err != nil {
				t.Fatal(err)
			}
			artifact.FilePath = renamed
			if verifyDownloadedArtifact(*artifact, key) == nil {
				t.Fatal("accepted renamed signed asset")
			}
			if err := os.WriteFile(renamed, []byte("tampered"), 0o600); err != nil {
				t.Fatal(err)
			}
			if verifyDownloadedArtifact(*artifact, key) == nil {
				t.Fatal("accepted tampered downloaded asset")
			}
		})
	}
}

func TestDownloaderCleansOnlyKnownOldAssets(t *testing.T) {
	dir := t.TempDir()
	current := "Antigravity-Studio-1.13.0-macos-arm64.dmg"
	files := map[string]bool{
		current:                                                 true,
		"." + current + ".123.part":                             true,
		"Antigravity Studio 1.2.0 arm64.dmg":                    false,
		"Antigravity Studio Setup 1.2.0 amd64.exe":              false,
		"Antigravity-Studio-1.12.0-windows-x64.exe":             false,
		"Antigravity-Studio-1.19.2-linux-x64.deb":               false,
		"Antigravity-Studio-1.19.2-linux-x64.tar.gz":            false,
		"Antigravity-Studio-1.19.2-linux-arm64.deb":             false,
		".Antigravity-Studio-1.19.2-linux-x64.deb.123.part":     false,
		"antigravity-studio-setup-1.12.0-amd64.exe":             false,
		"antigravity-studio-1.12.0-arm64.dmg":                   false,
		"antigravity-studio-1.2.0-linux-arm64.tar.gz":           false,
		"antigravity-studio_1.2.0~rc.1~build_amd64.deb":         false,
		".Antigravity Studio 1.2.0 arm64.dmg.123.part":          false,
		".antigravity-studio-1.2.0-linux-arm64.tar.gz.123.part": false,
		"Antigravity Studio notes.txt":                          true,
		"Antigravity-Studio-backup.zip":                         true,
		"antigravity-studio-notes.txt":                          true,
		"Antigravity Studio 1.2.0 arm64.dmg.bak":                true,
		".Antigravity notes.123.part":                           true,
		".Antigravity Studio 1.2.0 arm64.dmg.notes.part":        true,
	}
	for name := range files {
		if err := os.WriteFile(filepath.Join(dir, name), []byte("fixture"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	NewDownloaderWithTransport(dir, nil).CleanOldUpdateFiles(current)
	for name, keep := range files {
		_, err := os.Stat(filepath.Join(dir, name))
		if (keep && err != nil) || (!keep && !errors.Is(err, os.ErrNotExist)) {
			t.Errorf("cleanup %q: keep=%v err=%v", name, keep, err)
		}
	}
}

func TestDownloaderRejectsUntrustedRedirect(t *testing.T) {
	d := NewDownloaderWithTransport(t.TempDir(), nil)
	calls := 0
	d.client.Transport = fakeTransport(func(r *http.Request) (*http.Response, error) {
		calls++
		response := fakeResponse(r, http.StatusFound, nil)
		response.Header.Set("Location", "https://untrusted.invalid/update")
		return response, nil
	})
	if _, err := d.open(context.Background(), "https://github.com/example/asset"); err == nil || calls != 1 {
		t.Fatalf("untrusted redirect reached: calls=%d err=%v", calls, err)
	}
}

func TestDownloadCorruptedCacheReplacesWithoutSidecarRequests(t *testing.T) {
	key, privateKey := testKeyPair(t)
	payload := []byte("fresh-valid-installer-payload")
	digest := sha256.Sum256(payload)
	asset := releaseAsset("Antigravity Studio 1.2.0 arm64.dmg")
	asset.SizeBytes = int64(len(payload))
	rel := signEmbeddedRelease("1.2.0", privateKey, model.ReleaseManifest{
		Version: "1.2.0",
		Assets:  []model.ReleaseManifestAsset{{AssetName: asset.Name, SHA256: hex.EncodeToString(digest[:]), Size: asset.SizeBytes}},
	}, asset)

	dir := t.TempDir()
	// 预先放一个同名但内容残缺的旧文件
	if err := os.WriteFile(filepath.Join(dir, asset.Name), []byte("corrupted"), 0o600); err != nil {
		t.Fatal(err)
	}
	sidecarCalls, bodyCalls := 0, 0
	d := NewDownloaderWithTransport(dir, nil)
	d.signingKey = key
	d.client.Transport = fakeTransport(func(r *http.Request) (*http.Response, error) {
		if strings.HasSuffix(r.URL.Path, ".manifest.json") || strings.HasSuffix(r.URL.Path, ".manifest.json.sig") {
			sidecarCalls++
			return fakeResponse(r, 404, nil), nil
		}
		bodyCalls++
		return fakeResponse(r, 200, payload), nil
	})
	artifact, err := d.Download(context.Background(), rel, asset, nil)
	if err != nil || artifact == nil {
		t.Fatalf("expected corrupted cache to fall back to fresh download, err=%v", err)
	}
	if sidecarCalls != 0 || bodyCalls != 1 {
		t.Fatalf("expected 0 sidecar requests and 1 body request, got sidecar=%d body=%d", sidecarCalls, bodyCalls)
	}
}

func TestDownloadOpenHeaderTimeout(t *testing.T) {
	asset := releaseAsset("Antigravity Studio 1.2.0 arm64.dmg")
	asset.SizeBytes = 1024
	rel := signEmbeddedRelease("1.2.0", testSigningPrivKey, model.ReleaseManifest{
		Version: "1.2.0",
		Assets:  []model.ReleaseManifestAsset{{AssetName: asset.Name, SHA256: strings.Repeat("ab", sha256.Size), Size: asset.SizeBytes}},
	}, asset)
	d := NewDownloaderWithTransport(t.TempDir(), nil)
	d.signingKey = testSigningPubPEM
	d.readIdleTimeout = 80 * time.Millisecond
	d.client.Transport = fakeTransport(func(r *http.Request) (*http.Response, error) {
		<-r.Context().Done()
		return nil, r.Context().Err()
	})
	_, err := d.Download(context.Background(), rel, asset, nil)
	if !errors.Is(err, errDownloadReadIdleTimeout) {
		t.Fatalf("expected errDownloadReadIdleTimeout when response header stalls, got: %v", err)
	}
}

func testKeyPair(t *testing.T) (string, ed25519.PrivateKey) {
	t.Helper()
	publicKey, privateKey, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	der, err := x509.MarshalPKIXPublicKey(publicKey)
	if err != nil {
		t.Fatal(err)
	}
	return string(pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: der})), privateKey
}

func embeddedReleaseFixture(t *testing.T, privKey ed25519.PrivateKey, version string, rm model.ReleaseManifest, assets ...model.ReleaseAsset) *model.ReleaseInfo {
	t.Helper()
	raw, err := json.Marshal(rm)
	if err != nil {
		t.Fatal(err)
	}
	return &model.ReleaseInfo{
		TagName:      "v" + version,
		HTMLURL:      "https://github.com/example/releases/tag/v" + version,
		Assets:       assets,
		ManifestB64:  base64.StdEncoding.EncodeToString(raw),
		SignatureB64: base64.StdEncoding.EncodeToString(ed25519.Sign(privKey, raw)),
	}
}

func TestEmbeddedManifestResolutionAndRejection(t *testing.T) {
	pubKey, privKey := testKeyPair(t)
	dmgName := "Antigravity-Studio-1.22.0-macos-arm64.dmg"
	exeName := "Antigravity-Studio-1.22.0-windows-x64.exe"
	dmgPayload := []byte("macos-dmg-payload")
	exePayload := []byte("windows-exe-payload")
	dmgHash := sha256.Sum256(dmgPayload)
	exeHash := sha256.Sum256(exePayload)

	dmgAsset := model.ReleaseAsset{Name: dmgName, DownloadURL: "https://github.com/example/releases/download/v1.22.0/" + dmgName, SizeBytes: int64(len(dmgPayload))}
	exeAsset := model.ReleaseAsset{Name: exeName, DownloadURL: "https://github.com/example/releases/download/v1.22.0/" + exeName, SizeBytes: int64(len(exePayload))}
	validRM := model.ReleaseManifest{
		Version: "1.22.0",
		Assets: []model.ReleaseManifestAsset{
			{AssetName: dmgName, SHA256: hex.EncodeToString(dmgHash[:]), Size: dmgAsset.SizeBytes},
			{AssetName: exeName, SHA256: hex.EncodeToString(exeHash[:]), Size: exeAsset.SizeBytes},
		},
	}

	r := embeddedReleaseFixture(t, privKey, "1.22.0", validRM, dmgAsset, exeAsset)
	if got := resolvePlatformAssetWithKey(r, "darwin", "arm64", pubKey); got == nil || got.Name != dmgName {
		t.Fatalf("expected embedded manifest to select %s, got %+v", dmgName, got)
	}
	res := buildResultResolvedWithKey(r, "1.21.0", "windows", "amd64", pubKey)
	if !res.HasUpdate || res.DownloadURL != exeAsset.DownloadURL || res.AssetName != exeName {
		t.Fatalf("expected embedded manifest DownloadURL, got %+v", res)
	}

	// 内嵌字段存在但失效时，即便资产列表里混有同名侧车名也绝不放行。
	rWithSidecarNoise := func() *model.ReleaseInfo {
		rel := embeddedReleaseFixture(t, privKey, "1.22.0", validRM,
			dmgAsset, releaseAsset(dmgName+".manifest.json"), releaseAsset(dmgName+".manifest.json.sig"),
		)
		return rel
	}

	cases := []struct {
		name   string
		mutate func(*model.ReleaseInfo)
	}{
		{"forged signature", func(rel *model.ReleaseInfo) {
			rel.SignatureB64 = base64.StdEncoding.EncodeToString(make([]byte, ed25519.SignatureSize))
		}},
		{"missing signature", func(rel *model.ReleaseInfo) { rel.SignatureB64 = "" }},
		{"version mismatch", func(rel *model.ReleaseInfo) {
			bad := validRM
			bad.Version = "1.23.0"
			*rel = *embeddedReleaseFixture(t, privKey, "1.22.0", bad, rel.Assets...)
		}},
		{"missing target asset in manifest", func(rel *model.ReleaseInfo) {
			bad := model.ReleaseManifest{Version: "1.22.0", Assets: validRM.Assets[1:]}
			*rel = *embeddedReleaseFixture(t, privKey, "1.22.0", bad, rel.Assets...)
		}},
		{"duplicate asset in manifest", func(rel *model.ReleaseInfo) {
			bad := model.ReleaseManifest{Version: "1.22.0", Assets: []model.ReleaseManifestAsset{validRM.Assets[0], validRM.Assets[0]}}
			*rel = *embeddedReleaseFixture(t, privKey, "1.22.0", bad, rel.Assets...)
		}},
		{"size mismatch", func(rel *model.ReleaseInfo) {
			bad := validRM
			bad.Assets = []model.ReleaseManifestAsset{{AssetName: dmgName, SHA256: validRM.Assets[0].SHA256, Size: dmgAsset.SizeBytes + 1}, validRM.Assets[1]}
			*rel = *embeddedReleaseFixture(t, privKey, "1.22.0", bad, rel.Assets...)
		}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			rel := rWithSidecarNoise()
			tc.mutate(rel)
			if got := resolvePlatformAssetWithKey(rel, "darwin", "arm64", pubKey); got != nil {
				t.Fatalf("expected invalid embedded manifest %q to be rejected without fallback, got %+v", tc.name, got)
			}
			res := buildResultResolvedWithKey(rel, "1.21.0", "darwin", "arm64", pubKey)
			if !res.HasUpdate || res.AssetName != dmgName || res.DownloadURL != "" {
				t.Fatalf("invalid embedded manifest %q must keep display metadata but block download: %+v", tc.name, res)
			}
		})
	}
}

func TestDownloadEmbeddedManifestAndCacheReuse(t *testing.T) {
	pubKey, privKey := testKeyPair(t)
	dmgName := "Antigravity-Studio-1.22.0-macos-arm64.dmg"
	payload := []byte("embedded-trusted-installer")
	digest := sha256.Sum256(payload)
	asset := model.ReleaseAsset{
		Name:        dmgName,
		DownloadURL: "https://github.com/example/releases/download/v1.22.0/" + dmgName,
		SizeBytes:   int64(len(payload)),
	}
	rm := model.ReleaseManifest{
		Version: "1.22.0",
		Assets:  []model.ReleaseManifestAsset{{AssetName: dmgName, SHA256: hex.EncodeToString(digest[:]), Size: asset.SizeBytes}},
	}
	release := embeddedReleaseFixture(t, privKey, "1.22.0", rm, asset)

	dir := t.TempDir()
	d := NewDownloaderWithTransport(dir, nil)
	d.signingKey = pubKey
	sidecarCalls, bodyCalls := 0, 0
	d.client.Transport = fakeTransport(func(r *http.Request) (*http.Response, error) {
		if strings.HasSuffix(r.URL.Path, ".manifest.json") || strings.HasSuffix(r.URL.Path, ".manifest.json.sig") {
			sidecarCalls++
			return fakeResponse(r, 404, nil), nil
		}
		bodyCalls++
		return fakeResponse(r, 200, payload), nil
	})

	artifact, err := d.Download(context.Background(), release, asset, nil)
	if err != nil {
		t.Fatalf("Download failed: %v", err)
	}
	if sidecarCalls != 0 || bodyCalls != 1 {
		t.Fatalf("expected 0 sidecar requests and 1 body request, got sidecar=%d body=%d", sidecarCalls, bodyCalls)
	}
	if err := verifyDownloadedArtifact(*artifact, pubKey); err != nil {
		t.Fatalf("verifyDownloadedArtifact failed: %v", err)
	}

	// 二次调用应直接命中本地缓存，不再请求网络。
	cached, err := d.Download(context.Background(), release, asset, nil)
	if err != nil || cached == nil {
		t.Fatalf("expected cached artifact on second Download, got err=%v", err)
	}
	if bodyCalls != 1 {
		t.Fatalf("expected cache hit without extra body fetch, got bodyCalls=%d", bodyCalls)
	}

	// 篡改本地缓存后应拒绝验签。
	if err := os.WriteFile(artifact.FilePath, []byte("tampered"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := verifyDownloadedArtifact(*artifact, pubKey); err == nil {
		t.Fatal("expected verifyDownloadedArtifact to reject tampered file")
	}
}

func TestSignedUpdatePolicyEvaluation(t *testing.T) {
	pubKey, privKey := testKeyPair(t)
	dmgName := "Antigravity-Studio-1.29.0-macos-arm64.dmg"
	dummySHA := strings.Repeat("cd", sha256.Size)
	dmgAsset := model.ReleaseAsset{
		Name:        dmgName,
		DownloadURL: "https://github.com/example/releases/download/v1.29.0/" + dmgName,
		SizeBytes:   128,
	}
	rm := model.ReleaseManifest{
		Version:               "1.29.0",
		Assets:                []model.ReleaseManifestAsset{{AssetName: dmgName, SHA256: dummySHA, Size: 128}},
		MinSupportedVersion:   "1.25.0",
		MinRecommendedVersion: "1.28.0",
		PolicyNotice:          "核心协议已升级，请及时更新。",
		PolicyNoticeEn:        "Protocol upgraded; please update.",
	}
	rel := embeddedReleaseFixture(t, privKey, "1.29.0", rm, dmgAsset)

	// 低于最低兼容版本触发 required（即使平台无直链资产也必须保留强更策略）
	reqMac := buildResultResolvedWithKey(rel, "1.24.9", "darwin", "arm64", pubKey)
	if reqMac.Enforcement != model.UpdateEnforcementRequired || reqMac.MinSupportedVersion != "1.25.0" || reqMac.PolicyNotice != rm.PolicyNotice {
		t.Fatalf("expected required enforcement for 1.24.9, got %+v", reqMac)
	}
	reqLinux := buildResultResolvedWithKey(rel, "1.24.9", "linux", "amd64", pubKey)
	if reqLinux.Enforcement != model.UpdateEnforcementRequired || reqLinux.DownloadURL != "" {
		t.Fatalf("expected required enforcement without direct download on unmatched platform, got %+v", reqLinux)
	}

	// 介于最低兼容版本与建议版本之间触发 recommended
	rec := buildResultResolvedWithKey(rel, "1.25.0", "darwin", "arm64", pubKey)
	if rec.Enforcement != model.UpdateEnforcementRecommended || rec.MinRecommendedVersion != "1.28.0" {
		t.Fatalf("expected recommended enforcement for 1.25.0, got %+v", rec)
	}

	// 达到建议版本但落后最新版时按普通可选更新处理，不误带策略提示
	opt := buildResultResolvedWithKey(rel, "1.28.0", "darwin", "arm64", pubKey)
	if opt.Enforcement != "" || opt.PolicyNotice != "" {
		t.Fatalf("expected optional update without enforcement for 1.28.0, got %+v", opt)
	}

	// 签名无效时绝不采信策略
	forged := *rel
	forged.SignatureB64 = base64.StdEncoding.EncodeToString(make([]byte, ed25519.SignatureSize))
	untrusted := buildResultResolvedWithKey(&forged, "1.20.0", "darwin", "arm64", pubKey)
	if untrusted.Enforcement != "" || untrusted.DownloadURL != "" {
		t.Fatalf("forged signature must never trigger enforcement or download: %+v", untrusted)
	}

	// 误配置高于发布版本本身的 minSupportedVersion 应被忽略，避免死循环强更
	badRM := rm
	badRM.MinSupportedVersion = "1.30.0"
	badRM.MinRecommendedVersion = ""
	badRel := embeddedReleaseFixture(t, privKey, "1.29.0", badRM, dmgAsset)
	safe := buildResultResolvedWithKey(badRel, "1.20.0", "darwin", "arm64", pubKey)
	if safe.Enforcement != "" {
		t.Fatalf("boundary above release version must be ignored, got %+v", safe)
	}
}
