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
	"strings"
	"testing"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
)

func TestValidateAssetURL(t *testing.T) {
	valid := []string{
		"https://github.com/o/r/releases/download/v1/app.dmg",
		"https://objects.githubusercontent.com/file?x=1",
	}
	for _, raw := range valid {
		if err := validateAssetURL(raw); err != nil {
			t.Errorf("valid URL rejected %q: %v", raw, err)
		}
	}
	invalid := []string{
		"http://github.com/file",
		"https://evil.example/file",
		"https://github.com:8443/file",
		"https://user@github.com/file",
	}
	for _, raw := range invalid {
		if err := validateAssetURL(raw); err == nil {
			t.Errorf("invalid URL accepted %q", raw)
		}
	}
}

func TestDownloaderVerifiesAndCachesArtifact(t *testing.T) {
	publicKey, privateKey, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	der, err := x509.MarshalPKIXPublicKey(publicKey)
	if err != nil {
		t.Fatal(err)
	}
	pemBytes := pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: der})
	setReleaseSigningKey(t, string(pemBytes))

	payload := []byte("update-payload")
	digest := sha256.Sum256(payload)
	assetName := "Antigravity-Studio-1.2.0-macos-arm64.dmg"
	manifest := model.UpdateManifest{
		Version: "1.2.0", AssetName: assetName,
		SHA256: hex.EncodeToString(digest[:]), Size: int64(len(payload)),
	}
	manifestBytes, _ := json.Marshal(manifest)
	signature := ed25519.Sign(privateKey, manifestBytes)

	isSidecar := false
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case strings.HasSuffix(r.URL.Path, manifestSuffix):
			w.Write(manifestBytes)
		case strings.HasSuffix(r.URL.Path, signatureSuffix):
			_, _ = w.Write([]byte(base64.StdEncoding.EncodeToString(signature)))
		default:
			isSidecar = false
			w.Header().Set("Content-Length", "14")
			_, _ = w.Write(payload)
		}
	}))
	defer server.Close()

	downloader := NewDownloaderForTest(t.TempDir(), server.Client())
	asset := model.ReleaseAsset{Name: assetName, DownloadURL: server.URL + "/" + assetName, SizeBytes: int64(len(payload))}

	var progress []model.UpdateDownloadProgress
	artifact, err := downloader.Download(context.Background(), asset, "1.2.0", func(p model.UpdateDownloadProgress) {
		progress = append(progress, p)
	})
	if err != nil {
		t.Fatalf("Download: %v", err)
	}
	if artifact == nil || artifact.DownloadSHA != manifest.SHA256 {
		t.Fatalf("artifact mismatch: %+v", artifact)
	}
	if len(progress) == 0 || !progress[len(progress)-1].Done {
		t.Fatalf("missing completion progress: %+v", progress)
	}
	if isSidecar {
		t.Fatal("unexpected sidecar flag")
	}

	cached, err := downloader.FindCached(context.Background(), asset, "1.2.0")
	if err != nil || cached == nil || cached.FilePath != artifact.FilePath {
		t.Fatalf("cached artifact mismatch: %+v, %v", cached, err)
	}
}

func TestDownloaderRejectsChecksumMismatch(t *testing.T) {
	publicKey, privateKey, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	der, err := x509.MarshalPKIXPublicKey(publicKey)
	if err != nil {
		t.Fatal(err)
	}
	setReleaseSigningKey(t, string(pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: der})))

	payload := []byte("actual-payload")
	manifest := model.UpdateManifest{
		Version: "1.2.0", AssetName: "app.dmg",
		SHA256: strings.Repeat("0", 64), Size: int64(len(payload)),
	}
	manifestBytes, _ := json.Marshal(manifest)
	signature := ed25519.Sign(privateKey, manifestBytes)
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, manifestSuffix) {
			w.Write(manifestBytes)
			return
		}
		if strings.HasSuffix(r.URL.Path, signatureSuffix) {
			w.Write([]byte(base64.StdEncoding.EncodeToString(signature)))
			return
		}
		w.Write(payload)
	}))
	defer server.Close()

	downloader := NewDownloaderForTest(t.TempDir(), server.Client())
	asset := model.ReleaseAsset{Name: "app.dmg", DownloadURL: server.URL + "/app.dmg", SizeBytes: int64(len(payload))}
	if _, err := downloader.Download(context.Background(), asset, "1.2.0", nil); err == nil {
		t.Fatal("expected checksum failure")
	}
}

func TestDownloaderCancellationCleansPartFile(t *testing.T) {
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, manifestSuffix) || strings.HasSuffix(r.URL.Path, signatureSuffix) {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Length", "1048576")
		for i := 0; i < 1024; i++ {
			select {
			case <-r.Context().Done():
				return
			default:
				_, _ = w.Write(make([]byte, 1024))
			}
			time.Sleep(time.Millisecond)
		}
	}))
	defer server.Close()

	dir := t.TempDir()
	downloader := NewDownloaderForTest(dir, server.Client())
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, err := downloader.Download(ctx, model.ReleaseAsset{
		Name: "app.dmg", DownloadURL: server.URL + "/app.dmg", SizeBytes: 1048576,
	}, "1.2.0", nil)
	if err == nil {
		t.Fatal("expected cancellation error")
	}
	entries, _ := os.ReadDir(dir)
	if len(entries) != 0 {
		t.Fatalf("part file was not cleaned: %v", entries)
	}
}

func setReleaseSigningKey(t *testing.T, key string) {
	t.Helper()
	releaseSigningPublicKeyOverride = key
}
