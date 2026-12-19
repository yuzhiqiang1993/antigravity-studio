package syncmgr

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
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
	s := &Coordinator{}
	request := model.EncryptedBackupInspectRequest{FilePath: path}
	b.ReportAllocs()
	b.SetBytes(int64(len(raw)))
	for b.Loop() {
		res, err := s.InspectEncryptedBackup(request)
		if err != nil || res.AccountsAdded != count || res.Encrypted {
			b.Fatalf("预览失败，新增 %d 个账号，错误 %v", res.AccountsAdded, err)
		}
	}
}
