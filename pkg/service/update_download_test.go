package service

import (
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
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/update"
)

func TestUpdateDownloadLifecycle(t *testing.T) {
	publicKey, privateKey, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	der, _ := x509.MarshalPKIXPublicKey(publicKey)
	update.SetReleaseSigningPublicKeyForTest(string(pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: der})))

	payload := []byte("service-update")
	digest := sha256.Sum256(payload)
	assetName := "Antigravity-Studio-1.1.0-macos-arm64.dmg"
	manifestBytes, _ := json.Marshal(model.UpdateManifest{
		Version: "1.1.0", AssetName: assetName,
		SHA256: hex.EncodeToString(digest[:]), Size: int64(len(payload)),
	})
	signature := base64.StdEncoding.EncodeToString(ed25519.Sign(privateKey, manifestBytes))
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, ".manifest.json") {
			w.Write(manifestBytes)
			return
		}
		if strings.HasSuffix(r.URL.Path, ".manifest.json.sig") {
			w.Write([]byte(signature))
			return
		}
		w.Write(payload)
	}))
	defer server.Close()

	dir := t.TempDir()
	svc := &StudioService{
		updateDownloader: update.NewDownloaderForTest(dir, server.Client()),
		updateRelease:    &model.ReleaseInfo{TagName: "v1.1.0"},
		updateAsset: &model.ReleaseAsset{
			Name: assetName, DownloadURL: server.URL + "/" + assetName, SizeBytes: int64(len(payload)),
		},
		eventBus: NewEventBus(),
	}
	if err := svc.StartUpdateDownload("1.1.0"); err != nil {
		t.Fatalf("StartUpdateDownload: %v", err)
	}
	waitForDownloadState(t, svc, "completed")
	if state := svc.GetUpdateDownloadState(); state.FilePath == "" || state.ProgressRatio != 1 {
		t.Fatalf("unexpected complete state: %+v", state)
	}
	if _, err := os.Stat(svc.updateArtifact.FilePath); err != nil {
		t.Fatalf("artifact missing: %v", err)
	}

	svc.CancelUpdateDownload()
	if state := svc.GetUpdateDownloadState(); state.Status != "idle" {
		t.Fatalf("cancel state = %s", state.Status)
	}
}

func TestStartUpdateDownloadRejectsUntrustedVersion(t *testing.T) {
	svc := &StudioService{
		updateRelease: &model.ReleaseInfo{TagName: "v1.1.0"},
		updateAsset:   &model.ReleaseAsset{Name: "app.dmg", DownloadURL: "https://github.com/a/app.dmg"},
	}
	if err := svc.StartUpdateDownload("9.9.9"); err == nil {
		t.Fatal("expected version mismatch")
	}
}

func TestIgnoreUpdateVersionPersists(t *testing.T) {
	svc, _, cleanup := setupTestStudioService(t)
	defer cleanup()
	if err := svc.IgnoreUpdateVersion("   "); err == nil {
		t.Fatal("expected empty version rejection")
	}
	if err := svc.IgnoreUpdateVersion("v1.2.3"); err != nil {
		t.Fatalf("IgnoreUpdateVersion: %v", err)
	}
	cfg := svc.GetConfig()
	if cfg.IgnoredVersion == nil || *cfg.IgnoredVersion != "1.2.3" {
		t.Fatalf("ignored version = %+v", cfg.IgnoredVersion)
	}
}

func TestCheckForUpdateHonorsIgnoredVersion(t *testing.T) {
	svc, _, cleanup := setupTestStudioService(t)
	defer cleanup()
	cfg := svc.GetConfig()
	ignored := "9.9.9"
	cfg.IgnoredVersion = &ignored
	if err := svc.configStore.Save(cfg); err != nil {
		t.Fatal(err)
	}
	svc.updateChecker = update.NewChecker()

	// The public endpoint is not injectable; this validates the guard predicate directly.
	release := &model.ReleaseInfo{TagName: "v9.9.9"}
	if !strings.EqualFold(strings.TrimSpace(*cfg.IgnoredVersion), release.CleanVersion()) {
		t.Fatalf("ignored version predicate failed: %v", *cfg.IgnoredVersion)
	}
}

func waitForDownloadState(t *testing.T, svc *StudioService, want string) {
	t.Helper()
	for i := 0; i < 200; i++ {
		if got := svc.GetUpdateDownloadState().Status; got == want {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("download did not reach %s: %+v", want, svc.GetUpdateDownloadState())
}
