package update

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"encoding/pem"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
)

func TestUpdateCheckSelectsPlatformAsset(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.HasPrefix(r.Header.Get("User-Agent"), "AntigravityStudio/") {
			t.Errorf("unexpected User-Agent: %q", r.Header.Get("User-Agent"))
		}
		_ = json.NewEncoder(w).Encode(model.ReleaseInfo{
			TagName: "v1.2.0",
			Assets: []model.ReleaseAsset{
				{Name: "Antigravity-Studio-1.2.0-macos-arm64.dmg", DownloadURL: "https://github.com/example/macos.dmg"},
				{Name: "Antigravity-Studio-1.2.0-windows-x64.exe", DownloadURL: "https://github.com/example/windows.exe", SizeBytes: 42},
			},
		})
	}))
	defer server.Close()

	release, err := NewChecker().Check(context.Background(), "1.1.0", server.URL)
	if err != nil {
		t.Fatalf("Check: %v", err)
	}
	result := BuildResultResolved(release, "1.1.0", "windows", "arm64")
	if !result.HasUpdate || result.LatestVersion != "1.2.0" || result.AssetName != "Antigravity-Studio-1.2.0-windows-x64.exe" || result.AssetSize != 42 {
		t.Fatalf("unexpected update selection: %+v", result)
	}
}

func TestUpdateAssetSelectionMatchesInstallerCapability(t *testing.T) {
	release := &model.ReleaseInfo{Assets: []model.ReleaseAsset{
		{Name: "Antigravity-Studio-1.2.0-linux-x64.deb", DownloadURL: "https://github.com/example/app.deb"},
		{Name: "Antigravity-Studio-1.2.0-linux-x64.rpm", DownloadURL: "https://github.com/example/app.rpm"},
		{Name: "Antigravity-Studio-1.2.0-linux-x64.tar.gz", DownloadURL: "https://github.com/example/app.tar.gz"},
		{Name: "Antigravity-Studio-1.2.0-linux-x64.AppImage", DownloadURL: "https://github.com/example/app.AppImage"},
	}}

	asset := ResolvePlatformAsset(release, "linux", "amd64")
	if asset == nil || !strings.HasSuffix(strings.ToLower(asset.Name), ".appimage") {
		t.Fatalf("linux asset = %+v, want AppImage", asset)
	}
	for _, manual := range release.Assets[:3] {
		if canLaunchInstaller("linux", manual.Name) {
			t.Fatalf("manual package reported as launchable: %s", manual.Name)
		}
	}
	if got := ResolvePlatformAsset(&model.ReleaseInfo{Assets: release.Assets[:3]}, "linux", "amd64"); got != nil {
		t.Fatalf("manual-only release selected %+v", got)
	}

	manualPath := filepath.Join(t.TempDir(), "update.deb")
	if err := os.WriteFile(manualPath, []byte("deb"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := LaunchInstaller(manualPath); err == nil || !strings.Contains(err.Error(), "手动安装") {
		t.Fatalf("LaunchInstaller error = %v, want manual-install guidance", err)
	}
}

func TestDownloaderSignaturePolicy(t *testing.T) {
	payload := []byte("legacy-update")
	digest := sha256.Sum256(payload)
	assetName := "Antigravity-Studio-1.2.0-macos-arm64.dmg"
	manifestBytes, err := json.Marshal(model.UpdateManifest{
		Version:   "1.2.0",
		AssetName: assetName,
		SHA256:    hex.EncodeToString(digest[:]),
		Size:      int64(len(payload)),
	})
	if err != nil {
		t.Fatal(err)
	}

	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case strings.HasSuffix(r.URL.Path, signatureSuffix):
			http.NotFound(w, r)
		case strings.HasSuffix(r.URL.Path, manifestSuffix):
			if strings.Contains(r.URL.Path, "/missing-signature/") {
				_, _ = w.Write(manifestBytes)
				return
			}
			http.NotFound(w, r)
		default:
			_, _ = w.Write(payload)
		}
	}))
	defer server.Close()

	asset := func(scenario string) model.ReleaseAsset {
		return model.ReleaseAsset{
			Name:        assetName,
			DownloadURL: server.URL + "/" + scenario + "/" + assetName,
			SizeBytes:   int64(len(payload)),
		}
	}
	newCompatibilityDownloader := func(dir string, client *http.Client) *Downloader {
		downloader := NewDownloaderWithSignaturePolicy(dir, UnsignedAllowed)
		downloader.client = client
		downloader.allowTest = true
		return downloader
	}

	t.Run("default is strict", func(t *testing.T) {
		if _, err := NewDownloaderForTest(t.TempDir(), server.Client()).Download(context.Background(), asset("unsigned"), "1.2.0", nil); err == nil {
			t.Fatal("strict downloader accepted a release without a manifest")
		}
	})

	t.Run("explicit compatibility accepts absent manifest", func(t *testing.T) {
		artifact, err := newCompatibilityDownloader(t.TempDir(), server.Client()).Download(context.Background(), asset("unsigned"), "1.2.0", nil)
		if err != nil {
			t.Fatalf("Download: %v", err)
		}
		if artifact.Manifest != nil || artifact.DownloadSHA != hex.EncodeToString(digest[:]) {
			t.Fatalf("unexpected unsigned artifact: %+v", artifact)
		}
	})

	t.Run("compatibility rejects missing signature", func(t *testing.T) {
		if _, err := newCompatibilityDownloader(t.TempDir(), server.Client()).Download(context.Background(), asset("missing-signature"), "1.2.0", nil); err == nil {
			t.Fatal("compatibility downloader accepted a manifest without its signature")
		}
	})

	t.Run("compatibility does not hide network errors", func(t *testing.T) {
		closedServer := httptest.NewTLSServer(http.NotFoundHandler())
		client := closedServer.Client()
		url := closedServer.URL
		closedServer.Close()
		downloader := newCompatibilityDownloader(t.TempDir(), client)
		brokenAsset := asset("network-error")
		brokenAsset.DownloadURL = url + "/" + assetName
		if _, err := downloader.Download(context.Background(), brokenAsset, "1.2.0", nil); err == nil {
			t.Fatal("compatibility downloader hid a network failure")
		}
	})
}

func TestUpdateArtifactTrustLifecycle(t *testing.T) {
	publicKey, privateKey, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	der, err := x509.MarshalPKIXPublicKey(publicKey)
	if err != nil {
		t.Fatal(err)
	}
	previousKey := releaseSigningPublicKeyOverride
	SetReleaseSigningPublicKeyForTest(string(pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: der})))
	t.Cleanup(func() { SetReleaseSigningPublicKeyForTest(previousKey) })

	payload := []byte("trusted-update")
	tampered := append([]byte(nil), payload...)
	tampered[0] ^= 0xff
	digest := sha256.Sum256(payload)
	assetName := "Antigravity-Studio-1.2.0-macos-arm64.dmg"
	manifest := model.UpdateManifest{
		Version:   "1.2.0",
		AssetName: assetName,
		SHA256:    hex.EncodeToString(digest[:]),
		Size:      int64(len(payload)),
	}
	manifestBytes, err := json.Marshal(manifest)
	if err != nil {
		t.Fatal(err)
	}
	signature := base64.StdEncoding.EncodeToString(ed25519.Sign(privateKey, manifestBytes))

	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case strings.HasSuffix(r.URL.Path, signatureSuffix):
			if strings.Contains(r.URL.Path, "/bad-signature/") {
				_, _ = w.Write([]byte(base64.StdEncoding.EncodeToString([]byte("forged"))))
				return
			}
			_, _ = w.Write([]byte(signature))
		case strings.HasSuffix(r.URL.Path, manifestSuffix):
			_, _ = w.Write(manifestBytes)
		case strings.Contains(r.URL.Path, "/bad-digest/"):
			_, _ = w.Write(tampered)
		default:
			_, _ = w.Write(payload)
		}
	}))
	defer server.Close()

	download := func(t *testing.T, scenario string) (*model.DownloadedUpdateArtifact, error) {
		t.Helper()
		downloader := NewDownloaderForTest(t.TempDir(), server.Client())
		return downloader.Download(context.Background(), model.ReleaseAsset{
			Name:        assetName,
			DownloadURL: server.URL + "/" + scenario + "/" + assetName,
			SizeBytes:   int64(len(payload)),
		}, "1.2.0", nil)
	}

	t.Run("rejects forged signature", func(t *testing.T) {
		if _, err := download(t, "bad-signature"); err == nil {
			t.Fatal("expected signature verification failure")
		}
	})

	t.Run("rejects digest mismatch", func(t *testing.T) {
		if _, err := download(t, "bad-digest"); err == nil {
			t.Fatal("expected digest verification failure")
		}
	})

	t.Run("reverifies before install", func(t *testing.T) {
		artifact, err := download(t, "trusted")
		if err != nil {
			t.Fatalf("Download: %v", err)
		}
		if artifact.DownloadSHA != manifest.SHA256 {
			t.Fatalf("download digest = %q, want %q", artifact.DownloadSHA, manifest.SHA256)
		}
		if err := os.WriteFile(artifact.FilePath, tampered, 0o644); err != nil {
			t.Fatal(err)
		}
		if err := VerifyDownloadedArtifact(*artifact); err == nil {
			t.Fatal("expected pre-install verification to reject the modified artifact")
		}
	})
}
