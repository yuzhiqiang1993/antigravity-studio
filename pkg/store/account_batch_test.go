package store_test

import (
	"fmt"
	"sync"
	"testing"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/store"
)

func TestAccountStoreBatchOperations(t *testing.T) {
	paths := store.NewAppDataPaths(t.TempDir())
	as, err := store.NewAccountStore(paths)
	if err != nil {
		t.Fatalf("NewAccountStore failed: %v", err)
	}

	// 1. 测试 SaveAccountsBatch
	batch := []model.AccountInfo{
		{
			ID: "acc_1",
			Profile: model.AccountProfile{
				Email: "test1@example.com",
				Name:  "Test 1",
			},
			Tokens: model.OAuthTokens{
				AccessToken: "token1",
			},
		},
		{
			ID: "acc_2",
			Profile: model.AccountProfile{
				Email: "test2@example.com",
				Name:  "Test 2",
			},
			Tokens: model.OAuthTokens{
				AccessToken: "token2",
			},
		},
	}

	count, err := as.SaveAccountsBatch(batch)
	if err != nil {
		t.Fatalf("SaveAccountsBatch failed: %v", err)
	}
	if count != 2 {
		t.Fatalf("expected 2 saved accounts, got %d", count)
	}

	accounts := as.GetAccounts()
	if len(accounts) != 2 {
		t.Fatalf("expected 2 accounts, got %d", len(accounts))
	}
	if as.GetActiveAccountID() != "acc_1" {
		t.Fatalf("expected active account to be acc_1, got %s", as.GetActiveAccountID())
	}

	// 2. 测试 ImportAuthenticatedAccountsBatch (更新资料并合并凭据)
	importBatch := []model.AccountInfo{
		{
			Profile: model.AccountProfile{
				Email: "test1@example.com",
				Name:  "Test 1 Updated",
			},
			Tokens: model.OAuthTokens{
				AccessToken:  "token1_new",
				RefreshToken: "refresh1",
			},
		},
		{
			Profile: model.AccountProfile{
				Email: "test3@example.com",
				Name:  "Test 3 New",
			},
			Tokens: model.OAuthTokens{
				AccessToken: "token3",
			},
		},
	}

	imported, err := as.ImportAuthenticatedAccountsBatch(importBatch)
	if err != nil {
		t.Fatalf("ImportAuthenticatedAccountsBatch failed: %v", err)
	}
	if len(imported) != 2 {
		t.Fatalf("expected 2 imported accounts, got %d", len(imported))
	}

	accounts = as.GetAccounts()
	if len(accounts) != 3 {
		t.Fatalf("expected 3 accounts total, got %d", len(accounts))
	}

	// 验证 acc_1 名字被更新且合并了 refresh_token
	foundAcc1 := false
	for _, acc := range accounts {
		if acc.Profile.Email == "test1@example.com" {
			foundAcc1 = true
			if acc.Profile.Name != "Test 1 Updated" {
				t.Errorf("expected updated name, got %s", acc.Profile.Name)
			}
			if acc.Tokens.RefreshToken != "refresh1" {
				t.Errorf("expected merged refresh token, got %s", acc.Tokens.RefreshToken)
			}
		}
	}
	if !foundAcc1 {
		t.Fatalf("acc_1 not found after batch import")
	}

	// 3. 测试 UpdateWakeStatuses (状态、错误与渠道一次性落盘)
	errStatus := model.AccountStatusError
	errMsg := "rate limited by upstream"
	geminiStatus := model.ProviderStatusRateLimited
	claudeStatus := model.ProviderStatusAvailable

	changed, err := as.UpdateWakeStatuses("acc_1", &errStatus, &errMsg, &geminiStatus, &claudeStatus)
	if err != nil {
		t.Fatalf("UpdateWakeStatuses failed: %v", err)
	}
	if !changed {
		t.Fatalf("expected status to change")
	}

	// 重新从磁盘读取以验证已原子落盘
	reloadedStore, err := store.NewAccountStore(paths)
	if err != nil {
		t.Fatalf("reload account store failed: %v", err)
	}
	reloadedAccs := reloadedStore.GetAccounts()
	for _, acc := range reloadedAccs {
		if acc.ID == "acc_1" {
			if acc.Status != model.AccountStatusError {
				t.Errorf("expected status error, got %s", acc.Status)
			}
			if acc.LastErrorMessage == nil || *acc.LastErrorMessage != errMsg {
				t.Errorf("expected last error message %s, got %v", errMsg, acc.LastErrorMessage)
			}
			if acc.GeminiStatus != model.ProviderStatusRateLimited {
				t.Errorf("expected gemini rate limited, got %s", acc.GeminiStatus)
			}
			if acc.ClaudeStatus != model.ProviderStatusAvailable {
				t.Errorf("expected claude available, got %s", acc.ClaudeStatus)
			}
		}
	}

	// 再次调用相同状态，验证无需写盘且 changed == false
	changed2, err := as.UpdateWakeStatuses("acc_1", &errStatus, &errMsg, &geminiStatus, &claudeStatus)
	if err != nil {
		t.Fatalf("second UpdateWakeStatuses failed: %v", err)
	}
	if changed2 {
		t.Errorf("expected changed == false when updating with identical status")
	}
}

func TestAccountStoreConcurrentWritesNoLostUpdate(t *testing.T) {
	paths := store.NewAppDataPaths(t.TempDir())
	as, err := store.NewAccountStore(paths)
	if err != nil {
		t.Fatalf("NewAccountStore failed: %v", err)
	}

	const numAccounts = 6
	initial := make([]model.AccountInfo, 0, numAccounts)
	for i := 0; i < numAccounts; i++ {
		initial = append(initial, model.AccountInfo{
			ID: fmt.Sprintf("acc_%d", i),
			Profile: model.AccountProfile{
				Email: fmt.Sprintf("user%d@example.com", i),
				Name:  fmt.Sprintf("User %d", i),
			},
			Tokens: model.OAuthTokens{
				AccessToken:  fmt.Sprintf("old_access_%d", i),
				RefreshToken: fmt.Sprintf("refresh_%d", i),
			},
		})
	}
	if _, err := as.SaveAccountsBatch(initial); err != nil {
		t.Fatalf("SaveAccountsBatch failed: %v", err)
	}

	// 并发交错执行：一组协程对偶数账号执行 UpdateTokensIfUnchanged，
	// 另一组协程对全量账号执行 UpdateAccountNote，同时伴随高频并发读 GetAccounts。
	var wg sync.WaitGroup
	errCh := make(chan error, numAccounts*3)

	for i := 0; i < numAccounts; i++ {
		idx := i
		wg.Add(1)
		go func() {
			defer wg.Done()
			note := fmt.Sprintf("note_%d", idx)
			if err := as.UpdateAccountNote(fmt.Sprintf("acc_%d", idx), note); err != nil {
				errCh <- fmt.Errorf("UpdateAccountNote acc_%d: %w", idx, err)
			}
		}()

		if idx%2 == 0 {
			wg.Add(1)
			go func() {
				defer wg.Done()
				expected := model.OAuthTokens{
					AccessToken:  fmt.Sprintf("old_access_%d", idx),
					RefreshToken: fmt.Sprintf("refresh_%d", idx),
				}
				next := model.OAuthTokens{
					AccessToken:  fmt.Sprintf("new_access_%d", idx),
					RefreshToken: fmt.Sprintf("refresh_%d", idx),
				}
				committed, err := as.UpdateTokensIfUnchanged(fmt.Sprintf("acc_%d", idx), expected, next)
				if err != nil {
					errCh <- fmt.Errorf("UpdateTokensIfUnchanged acc_%d: %w", idx, err)
					return
				}
				if !committed {
					errCh <- fmt.Errorf("UpdateTokensIfUnchanged acc_%d lost commit", idx)
				}
			}()
		}

		wg.Add(1)
		go func() {
			defer wg.Done()
			for r := 0; r < 10; r++ {
				if len(as.GetAccounts()) != numAccounts {
					errCh <- fmt.Errorf("GetAccounts returned unexpected count")
					return
				}
			}
		}()
	}

	wg.Wait()
	close(errCh)
	for e := range errCh {
		t.Fatal(e)
	}

	// 重新从磁盘加载，验证内存与磁盘上的所有备注和 Token 更新均完整保留
	reloaded, err := store.NewAccountStore(paths)
	if err != nil {
		t.Fatalf("reload failed: %v", err)
	}
	accs := reloaded.GetAccounts()
	if len(accs) != numAccounts {
		t.Fatalf("expected %d accounts, got %d", numAccounts, len(accs))
	}
	byID := make(map[string]model.AccountInfo, numAccounts)
	for _, a := range accs {
		byID[a.ID] = a
	}
	for i := 0; i < numAccounts; i++ {
		id := fmt.Sprintf("acc_%d", i)
		a, ok := byID[id]
		if !ok {
			t.Fatalf("missing account %s", id)
		}
		wantNote := fmt.Sprintf("note_%d", i)
		if a.CustomNote == nil || *a.CustomNote != wantNote {
			t.Errorf("%s lost note: got %v, want %q", id, a.CustomNote, wantNote)
		}
		if i%2 == 0 {
			wantTok := fmt.Sprintf("new_access_%d", i)
			if a.Tokens.AccessToken != wantTok {
				t.Errorf("%s lost token update: got %q, want %q", id, a.Tokens.AccessToken, wantTok)
			}
		}
	}
}
