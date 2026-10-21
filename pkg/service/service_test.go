package service

import (
	"os"
	"testing"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/pool"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/proxy"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/store"
)

func TestStudioService(t *testing.T) {
	tmpDir, err := os.MkdirTemp("", "studio_service_test")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(tmpDir)

	configStore, err := store.NewConfigStore()
	if err != nil {
		t.Fatal(err)
	}

	accountStore, err := store.NewAccountStore()
	if err != nil {
		t.Fatal(err)
	}

	activityStore, err := store.NewActivityStore()
	if err != nil {
		t.Fatal(err)
	}
	defer activityStore.Close()

	accountPool := pool.NewAccountPool(accountStore)
	proxyServer := proxy.NewServer(configStore, accountStore, activityStore, accountPool, nil)

	svc := NewStudioService(configStore, accountStore, activityStore, accountPool, proxyServer)

	// 1. 测试配置获取
	cfg := svc.GetConfig()
	if cfg.ProxyPort <= 0 {
		t.Errorf("expected positive proxy port, got %d", cfg.ProxyPort)
	}

	// 2. 测试账号存储
	accounts := svc.GetAccounts()
	initialLen := len(accounts)

	testAcc := model.AccountInfo{
		ID: "test_acc_999",
		Profile: model.AccountProfile{
			Email: "test@example.com",
			Tier:  "PRO",
		},
		Tokens:   model.OAuthTokens{AccessToken: "test-at", RefreshToken: "test-rt"},
		Status:   "ACTIVE",
		IsActive: true,
	}

	if err := svc.SaveAccount(testAcc); err != nil {
		t.Fatalf("SaveAccount failed: %v", err)
	}

	afterAccs := svc.GetAccounts()
	if len(afterAccs) != initialLen+1 {
		t.Errorf("expected %d accounts, got %d", initialLen+1, len(afterAccs))
	}

	// 3. 测试设置主账号
	if err := svc.SetPrimaryAccount("test_acc_999"); err != nil {
		t.Fatalf("SetPrimaryAccount failed: %v", err)
	}
	first := svc.GetAccounts()[0]
	if first.ID != "test_acc_999" {
		t.Errorf("expected first account to be test_acc_999, got %s", first.ID)
	}

	// 4. 清理删除测试账号
	if err := svc.DeleteAccount("test_acc_999"); err != nil {
		t.Fatalf("DeleteAccount failed: %v", err)
	}
	if len(svc.GetAccounts()) != initialLen {
		t.Errorf("expected %d accounts after delete, got %d", initialLen, len(svc.GetAccounts()))
	}

	// 5. 宿主探测
	hosts := svc.GetHosts()
	if len(hosts) == 0 {
		t.Errorf("expected at least 1 host detected")
	}

	// 6. 用量与汇总
	summary := svc.GetSummary()
	if summary == nil {
		t.Errorf("expected summary not nil")
	}
}
