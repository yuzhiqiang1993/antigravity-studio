package syncmgr

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/service/internal/lifecycle"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/store"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/syncvault"
)

// 基准覆盖实际预览的文件读取、容器解析与账号差异计算，使用明文包隔离密钥派生成本。
func BenchmarkBackupPreview(b *testing.B) {
	const count = 128
	payload := syncvault.ArchivePayload{Scope: model.DefaultSyncScopeConfig()}
	for i := range count {
		email := fmt.Sprintf("account-%03d@example.invalid", i)
		payload.Accounts = append(payload.Accounts, syncvault.AccountShard{
			AccountKey: syncvault.AccountKeyForEmail(email), Email: email, Name: "Benchmark",
			RefreshToken: strings.Repeat("x", 256), Tags: []string{"studio", "backup"}, UpdatedAt: 1_000_000,
		})
	}
	raw, err := syncvault.EncodeArchive(payload, false, "")
	if err != nil {
		b.Fatal(err)
	}
	path := filepath.Join(b.TempDir(), "test.agysync")
	if err := os.WriteFile(path, raw, 0600); err != nil {
		b.Fatal(err)
	}
	s := newPreviewCoordinator(b)
	request := model.EncryptedBackupInspectRequest{FilePath: path}
	b.ReportAllocs()
	b.SetBytes(int64(len(raw)))
	for b.Loop() {
		res, err := s.InspectEncryptedBackup(request, nil)
		if err != nil || res.AccountsAdded != count || res.Encrypted {
			b.Fatalf("预览失败，新增 %d 个账号，错误 %v", res.AccountsAdded, err)
		}
	}
}

func newPreviewCoordinator(t testing.TB) *Coordinator {
	t.Helper()
	p := store.NewAppDataPaths(t.TempDir())
	accounts, err := store.NewAccountStore(p)
	if err != nil {
		t.Fatal(err)
	}
	return &Coordinator{Paths: p, Tasks: &lifecycle.Group{}, Accounts: accounts, AccountsChanged: func([]string) {},
		Store: syncvault.NewLocalStore(syncvault.LocalStorePaths{
			RootDir: p.RootDir(), ConfigPath: p.SyncVaultConfigFile(), SecretsPath: p.SyncVaultSecretsFile(),
			StatePath: p.SyncStateFile(), BackupsDir: p.SyncBackupsDir(),
		}, store.WriteFileAtomically)}
}

// 替换相同长度的凭据，账号、时间和界面上的差异摘要都不变。
func TestConfirmedPreviewRejectsChangedInput(t *testing.T) {
	assertUnchanged := func(t *testing.T, s *Coordinator) {
		t.Helper()
		if _, err := os.Stat(s.Paths.SyncBackupsDir()); !os.IsNotExist(err) || len(s.Accounts.GetAccounts()) != 0 {
			t.Fatal("旧预览进入了写入阶段")
		}
	}
	scope := model.SyncScopeConfig{Accounts: true}
	const email = "test@example.invalid"
	shard := syncvault.AccountShard{Email: email, AccountKey: syncvault.AccountKeyForEmail(email), RefreshToken: "before", UpdatedAt: 123}
	changed := func(raw []byte) []byte { return bytes.Replace(raw, []byte("before"), []byte("edited"), 1) }
	t.Run("archive", func(t *testing.T) {
		s := newPreviewCoordinator(t)
		file := filepath.Join(t.TempDir(), "test.agysync")
		raw, err := syncvault.EncodeArchive(syncvault.ArchivePayload{Scope: scope, Accounts: []syncvault.AccountShard{shard}}, false, "")
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(file, raw, 0600); err != nil {
			t.Fatal(err)
		}
		var v PreviewVersion
		inspect := model.EncryptedBackupInspectRequest{FilePath: file}
		if _, err := s.InspectEncryptedBackup(inspect, &v); err != nil {
			t.Fatal(err)
		}
		if err := store.WriteFileAtomically(file, changed(raw), true); err != nil {
			t.Fatal(err)
		}
		req := model.EncryptedBackupImportRequest{FilePath: file, ImportAccounts: true}
		if _, err := s.ImportEncryptedBackup(req, &v); !errors.Is(err, errPreviewChanged) {
			t.Fatalf("未拒绝同路径替换的备份，错误 %v", err)
		}
		assertUnchanged(t, s)
		if _, err := s.InspectEncryptedBackup(inspect, &v); err != nil {
			t.Fatal(err)
		}
		if result, err := s.ImportEncryptedBackup(req, &v); err != nil || result.AccountsAdded != 1 {
			t.Fatalf("重新预览后恢复失败，新增 %d，错误 %v", result.AccountsAdded, err)
		}
		if _, err := s.InspectEncryptedBackup(inspect, &v); err != nil {
			t.Fatal(err)
		}
		account := s.Accounts.GetAccounts()[0]
		if err := s.Accounts.UpdateAccountNote(account.ID, "changed after preview"); err != nil {
			t.Fatal(err)
		}
		if _, err := s.ImportEncryptedBackup(req, &v); !errors.Is(err, errPreviewChanged) {
			t.Fatalf("本机账号在预览后已修改，应拒绝按旧预览恢复，得到 %v", err)
		}
		if got := s.Accounts.GetAccounts()[0]; model.StringOrEmpty(got.CustomNote) != "changed after preview" {
			t.Fatal("旧预览覆盖了最新备注")
		}
	})
	t.Run("remote", func(t *testing.T) {
		s := newPreviewCoordinator(t)
		cfg := model.SyncTargetConfig{Backend: model.SyncBackendLocal, LocalPath: t.TempDir(), EncryptionMode: model.SyncEncryptionNone, Scope: scope}
		if err := s.Store.SaveTargetConfig(cfg); err != nil {
			t.Fatal(err)
		}
		backend, _, _, err := s.openConfiguredBackend()
		if err != nil {
			t.Fatal(err)
		}
		header, _, err := syncvault.CreatePlainVault()
		if err != nil {
			t.Fatal(err)
		}
		if err := syncvault.SaveVaultHeader(t.Context(), backend, header); err != nil {
			t.Fatal(err)
		}
		key := syncvault.AccountObjectKeyForMode(shard.AccountKey, false)
		raw, err := json.Marshal(shard)
		if err != nil {
			t.Fatal(err)
		}
		if err := backend.Put(t.Context(), key, raw); err != nil {
			t.Fatal(err)
		}
		var v PreviewVersion
		if _, err := s.PreviewSyncPlan(scope, &v); err != nil {
			t.Fatal(err)
		}
		if err := backend.Put(t.Context(), key, changed(raw)); err != nil {
			t.Fatal(err)
		}
		req := model.SyncExecuteRequest{Scope: scope}
		if _, err := s.ExecuteSync(req, &v); !errors.Is(err, errPreviewChanged) {
			t.Fatalf("未拒绝远端分片变更，错误 %v", err)
		}
		if marks, err := backend.List(t.Context(), syncvault.MachinesPrefix); err != nil || len(marks) != 0 {
			t.Fatalf("预览失效仍写入水印，错误 %v", err)
		}
		assertUnchanged(t, s)
		if _, err := s.PreviewSyncPlan(scope, &v); err != nil {
			t.Fatal(err)
		}
		if result, err := s.ExecuteSync(req, &v); err != nil || result.AccountsAdded != 1 {
			t.Fatalf("重新预览后同步失败，新增 %d，错误 %v", result.AccountsAdded, err)
		}
	})
}

func TestReuseTargetSecretChecksLiveDestination(t *testing.T) {
	s := newPreviewCoordinator(t)
	base := model.SyncTargetConfig{Backend: model.SyncBackendWebDAV, Endpoint: "https://dav.example.invalid/a", Username: "a"}
	if err := s.Store.SaveTargetConfig(base); err != nil {
		t.Fatal(err)
	}
	if err := s.Store.SaveSecrets(syncvault.LocalSecrets{Secret: "test-only"}); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		endpoint, user string
		ok             bool
	}{
		{"https://DAV.example.invalid/b", "a", true},
		{"https://other.example.invalid/a", "a", false},
		{"http://dav.example.invalid/a", "a", false},
		{"https://dav.example.invalid:123/a", "a", false},
		{"https://dav.example.invalid/a", "other", false},
	} {
		next := base
		next.Endpoint, next.Username = tc.endpoint, tc.user
		key, _, _, err := s.resolveTargetSecrets(model.SyncTargetSaveRequest{Config: next, KeepExistingSecret: true})
		if (err == nil) != tc.ok || (key != "") != tc.ok {
			t.Fatalf("目标 %s 的凭据复用判断错误", tc.endpoint)
		}
	}
}
