package service

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/auth"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/service/internal/accountmgr"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/store"
)

func newAccountExportTestService(t *testing.T) *StudioService {
	t.Helper()
	accounts, err := store.NewAccountStore(store.NewAppDataPaths(t.TempDir()))
	if err != nil {
		t.Fatal(err)
	}
	return &StudioService{accountStore: accounts}
}

func TestExportAccountsToFileRoundTrip(t *testing.T) {
	svc := newAccountExportTestService(t)
	note := "  假凭据备注  "
	for _, account := range []model.AccountInfo{
		{ID: "first", Profile: model.AccountProfile{Email: "first@example.com", Name: "  Test User  "}, Tokens: model.OAuthTokens{RefreshToken: "1//fake-first", AccessToken: "private-access-token"}, CustomNote: &note},
		{ID: "second", Profile: model.AccountProfile{Email: "second@example.com"}, Tokens: model.OAuthTokens{RefreshToken: "1//fake-second"}},
		{ID: "no-refresh", Profile: model.AccountProfile{Email: "skipped@example.com"}, Tokens: model.OAuthTokens{RefreshToken: "  ", AccessToken: "fake-access-only"}},
	} {
		if err := svc.accountStore.SaveAccount(account); err != nil {
			t.Fatal(err)
		}
	}
	content, err := svc.ExportAccounts()
	if err != nil {
		t.Fatal(err)
	}
	var items []map[string]string
	if err := json.Unmarshal([]byte(content), &items); err != nil {
		t.Fatal(err)
	}
	wantItems := []map[string]string{
		{"email": "first@example.com", "refresh_token": "1//fake-first", "refreshToken": "1//fake-first", "name": "Test User", "custom_note": "假凭据备注"},
		{"email": "second@example.com", "refresh_token": "1//fake-second", "refreshToken": "1//fake-second"},
	}
	if !reflect.DeepEqual(items, wantItems) {
		t.Fatalf("compact export = %#v, want %#v", items, wantItems)
	}
	if !strings.Contains(content, "\n  {") {
		t.Fatal("export lost its JSON indentation")
	}
	wantEntries := []auth.RefreshTokenEntry{
		{Email: "first@example.com", Token: "1//fake-first", Name: "Test User", CustomNote: "假凭据备注"},
		{Email: "second@example.com", Token: "1//fake-second"},
	}
	if entries := auth.Parse(content); !reflect.DeepEqual(entries, wantEntries) {
		t.Fatalf("parsed export = %#v, want %#v", entries, wantEntries)
	}

	win := &mygo.Window{}
	SetMainWindow(svc, win)
	path := filepath.Join(t.TempDir(), "accounts.json")
	gotPath, err := svc.accounts().ExportWithDialog("studio", "导出账号", func(opts mygo.SaveDialogOptions) (string, error) {
		if !svc.mu.TryLock() {
			t.Fatal("service lock held while displaying save dialog")
		}
		svc.mu.Unlock()
		if opts.Parent != win || opts.Title != "导出账号" {
			t.Fatalf("unexpected dialog parent/title: %+v", opts)
		}
		if !reflect.DeepEqual(opts.Filters, []mygo.FileFilter{{Name: "JSON", Extensions: []string{"json"}}}) {
			t.Fatalf("unexpected file filters: %+v", opts.Filters)
		}
		const prefix = "antigravity-studio-accounts-"
		if !strings.HasPrefix(opts.DefaultPath, prefix) || !strings.HasSuffix(opts.DefaultPath, ".json") {
			t.Fatalf("unexpected default filename: %q", opts.DefaultPath)
		}
		stamp := strings.TrimSuffix(strings.TrimPrefix(opts.DefaultPath, prefix), ".json")
		if _, err := time.Parse("20060102-150405", stamp); err != nil {
			t.Fatalf("default filename timestamp: %v", err)
		}
		return path, nil
	}, nil)
	if err != nil || gotPath != path {
		t.Fatalf("save = %q, %v; want %q, nil", gotPath, err, path)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != content {
		t.Fatal("saved file differs from ExportAccounts")
	}
	if runtime.GOOS != "windows" {
		info, err := os.Stat(path)
		if err != nil {
			t.Fatal(err)
		}
		if info.Mode().Perm() != 0600 {
			t.Fatalf("credential file permissions = %o, want 600", info.Mode().Perm())
		}
	}

	target := newAccountExportTestService(t)
	count, err := target.ImportAccounts(string(data))
	if err != nil || count != len(wantEntries) {
		t.Fatalf("import = %d, %v", count, err)
	}
	accounts := target.accountStore.GetAccounts()
	if len(accounts) != len(wantEntries) {
		t.Fatalf("imported %d accounts, want %d", len(accounts), len(wantEntries))
	}
	for i, account := range accounts {
		want := wantEntries[i]
		if account.Profile.Email != want.Email || account.Tokens.RefreshToken != want.Token || account.Profile.Name != want.Name {
			t.Fatalf("imported account metadata mismatch: %+v", account)
		}
		if want.CustomNote == "" {
			if account.CustomNote != nil {
				t.Fatalf("unexpected imported note: %q", *account.CustomNote)
			}
		} else if account.CustomNote == nil || *account.CustomNote != want.CustomNote {
			t.Fatalf("imported note mismatch for %s", want.Email)
		}
	}
}

func TestExportAccountsToFileCancellationAndErrors(t *testing.T) {
	svc := newAccountExportTestService(t)
	if content, err := svc.ExportAccounts(); err != nil || content != "[]" {
		t.Fatalf("empty export = %q, %v", content, err)
	}
	dialogErr := errors.New("save dialog failed")
	for _, tc := range []struct {
		name string
		fail bool
	}{
		{name: "cancel"},
		{name: "dialog error", fail: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			got, err := svc.accounts().ExportWithDialog("studio", "Export", func(mygo.SaveDialogOptions) (string, error) {
				if tc.fail {
					return filepath.Join(dir, "not-written.json"), dialogErr
				}
				return "", nil
			}, nil)
			if got != "" || (tc.fail && !errors.Is(err, dialogErr)) || (!tc.fail && err != nil) {
				t.Fatalf("save = %q, %v", got, err)
			}
			files, err := os.ReadDir(dir)
			if err != nil || len(files) != 0 {
				t.Fatalf("cancel/error created files: %v, %v", files, err)
			}
		})
	}
	t.Run("write error", func(t *testing.T) {
		dir := t.TempDir()
		got, err := svc.accounts().ExportWithDialog("studio", "Export", func(mygo.SaveDialogOptions) (string, error) {
			return dir, nil
		}, nil)
		if got != "" || err == nil {
			t.Fatalf("writing to directory = %q, %v; want empty path and error", got, err)
		}
	})
	t.Run("reject symlink", func(t *testing.T) {
		if runtime.GOOS == "windows" {
			t.Skip("creating symlinks may require additional privileges on Windows")
		}
		dir := t.TempDir()
		target := filepath.Join(dir, "target.json")
		if err := os.WriteFile(target, []byte("unchanged"), 0600); err != nil {
			t.Fatal(err)
		}
		link := filepath.Join(dir, "link.json")
		if err := os.Symlink(target, link); err != nil {
			t.Fatal(err)
		}
		got, err := svc.accounts().ExportWithDialog("studio", "Export", func(mygo.SaveDialogOptions) (string, error) {
			return link, nil
		}, nil)
		if got != "" || err == nil {
			t.Fatalf("writing to symlink = %q, %v; want empty path and error", got, err)
		}
		data, err := os.ReadFile(target)
		if err != nil || string(data) != "unchanged" {
			t.Fatalf("symlink target changed: %q, %v", data, err)
		}
	})
}

func TestExportAccountsForFormat(t *testing.T) {
	svc := newAccountExportTestService(t)
	if count, err := svc.ImportAccounts(`[{"email":"first@example.com","refresh_token":"1//fake-first","name":"First","custom_note":"备注"}]`); err != nil || count != 1 {
		t.Fatalf("seed account: %d, %v", count, err)
	}
	studio, err := svc.ExportAccounts()
	if err != nil {
		t.Fatal(err)
	}
	for _, format := range []string{"studio", ""} {
		if got, err := svc.ExportAccountsForFormat(format); err != nil || got != studio {
			t.Fatalf("%q changed default export: %q, %v", format, got, err)
		}
	}

	cpa, err := svc.ExportAccountsForFormat("cpa")
	if err != nil {
		t.Fatal(err)
	}
	var cpaObject map[string]any
	if err := json.Unmarshal([]byte(cpa), &cpaObject); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(cpaObject, map[string]any{"type": "antigravity", "email": "first@example.com", "refresh_token": "1//fake-first"}) {
		t.Fatalf("unexpected CPA object: %#v", cpaObject)
	}
	path := filepath.Join(t.TempDir(), "cpa.json")
	if got, err := svc.accounts().ExportWithDialog("cpa", "CPA", func(mygo.SaveDialogOptions) (string, error) {
		return path, nil
	}, nil); err != nil || got != path {
		t.Fatalf("single CPA file: %q, %v", got, err)
	}
	if data, err := os.ReadFile(path); err != nil || string(data) != cpa {
		t.Fatalf("single CPA file content: %q, %v", data, err)
	}
	if n, err := newAccountExportTestService(t).ImportAccounts(cpa); err != nil || n != 1 {
		t.Fatalf("CPA import: %d, %v", n, err)
	}

	if count, err := svc.ImportAccounts(`[{"email":"second@example.com","refresh_token":"1//fake-second"}]`); err != nil || count != 1 {
		t.Fatalf("seed second account: %d, %v", count, err)
	}
	if got, err := svc.ExportAccountsForFormat("refresh_tokens"); err != nil || got != "1//fake-first\n1//fake-second" {
		t.Fatalf("refresh tokens: %q, %v", got, err)
	}
	if got, err := svc.ExportAccountsForFormat("cpa"); err == nil || got != "" || !strings.Contains(err.Error(), "文件导出") || strings.Contains(err.Error(), "1//") || strings.Contains(err.Error(), "@") {
		t.Fatalf("multi-account CPA copy must fail without credentials: %q, %v", got, err)
	}
	if got, err := svc.ExportAccountsForFormat("unknown-1//secret"); err == nil || got != "" || strings.Contains(err.Error(), "secret") {
		t.Fatalf("unknown format must fail without echoing input: %q, %v", got, err)
	}
	for _, format := range []string{"refresh_tokens", "unknown"} {
		if got, err := svc.accounts().ExportWithDialog(format, "Export", nil, nil); got != "" || err == nil {
			t.Fatalf("%s should fail before opening a dialog: %q, %v", format, got, err)
		}
	}

	path = filepath.Join(t.TempDir(), "sub2api.json")
	if got, err := svc.accounts().ExportWithDialog("sub2api", "Sub2API", func(mygo.SaveDialogOptions) (string, error) {
		return path, nil
	}, nil); err != nil || got != path {
		t.Fatalf("Sub2API save: %q, %v", got, err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var bundle map[string]any
	if err := json.Unmarshal(data, &bundle); err != nil {
		t.Fatal(err)
	}
	stamp, _ := bundle["exported_at"].(string)
	if _, err := time.Parse(time.RFC3339, stamp); err != nil || !strings.HasSuffix(stamp, "Z") {
		t.Fatalf("exported_at must be UTC RFC3339: %q, %v", stamp, err)
	}
	delete(bundle, "exported_at")
	want := map[string]any{
		"type": "sub2api-data", "version": float64(1), "proxies": []any{},
		"accounts": []any{
			map[string]any{"name": "first@example.com", "notes": "备注", "platform": "antigravity", "type": "oauth", "credentials": map[string]any{"email": "first@example.com", "refresh_token": "1//fake-first", "token_type": "Bearer", "expires_at": "0"}, "concurrency": float64(1), "priority": float64(0)},
			map[string]any{"name": "second@example.com", "platform": "antigravity", "type": "oauth", "credentials": map[string]any{"email": "second@example.com", "refresh_token": "1//fake-second", "token_type": "Bearer", "expires_at": "0"}, "concurrency": float64(1), "priority": float64(0)},
		},
	}
	if !reflect.DeepEqual(bundle, want) {
		t.Fatalf("Sub2API contract mismatch: %#v", bundle)
	}
	if n, err := newAccountExportTestService(t).ImportAccounts(string(data)); err != nil || n != 2 {
		t.Fatalf("Sub2API import: %d, %v", n, err)
	}
	if runtime.GOOS != "windows" {
		if info, err := os.Stat(path); err != nil || info.Mode().Perm() != 0600 {
			t.Fatalf("Sub2API permissions: %v, %v", info, err)
		}
	}

	empty := newAccountExportTestService(t)
	if got, err := empty.ExportAccountsForFormat("cpa"); got != "" || err == nil {
		t.Fatalf("empty CPA export: %q, %v", got, err)
	}
	if got, err := empty.ExportAccountsForFormat("refresh_tokens"); got != "" || err != nil {
		t.Fatalf("empty refresh token export: %q, %v", got, err)
	}
	// 账号仓储不接受无效邮箱，此处直接检查新格式的共享过滤边界。
	filtered := accountmgr.ExportableAccounts([]model.AccountInfo{
		{Profile: model.AccountProfile{Email: "bad-email"}, Tokens: model.OAuthTokens{RefreshToken: "1//invalid-email"}},
		{Profile: model.AccountProfile{Email: "valid@example.com"}, Tokens: model.OAuthTokens{RefreshToken: "  "}},
		{Profile: model.AccountProfile{Email: " valid@example.com "}, Tokens: model.OAuthTokens{RefreshToken: " 1//valid "}},
	})
	if len(filtered) != 1 || filtered[0].Profile.Email != "valid@example.com" || filtered[0].Tokens.RefreshToken != "1//valid" {
		t.Fatalf("new format filtering mismatch: %+v", filtered)
	}
}

func TestExportCPAAccountFiles(t *testing.T) {
	svc := newAccountExportTestService(t)
	if n, err := svc.ImportAccounts(`[{"email":"first@example.com","refresh_token":"1//fake-first"},{"email":"second@example.com","refresh_token":"1//fake-second"}]`); err != nil || n != 2 {
		t.Fatalf("seed accounts: %d, %v", n, err)
	}
	parent := t.TempDir()
	keep := filepath.Join(parent, "keep.json")
	if err := os.WriteFile(keep, []byte("user data"), 0600); err != nil {
		t.Fatal(err)
	}
	win := &mygo.Window{}
	SetMainWindow(svc, win)
	selectDirectory := func(opts mygo.OpenDialogOptions) ([]string, error) {
		if !svc.mu.TryLock() {
			t.Fatal("service lock held while selecting directory")
		}
		svc.mu.Unlock()
		if opts.Parent != win || opts.Title != "CPA" || !opts.Directory || opts.Multiple {
			t.Fatalf("directory dialog options: %+v", opts)
		}
		return []string{parent}, nil
	}
	first, err := svc.accounts().ExportWithDialog("cpa", "CPA", nil, selectDirectory)
	if err != nil || filepath.Dir(first) != parent || !strings.HasPrefix(filepath.Base(first), "antigravity-studio-cpa-") {
		t.Fatalf("batch export directory: %q, %v", first, err)
	}
	second, err := svc.accounts().ExportWithDialog("cpa", "CPA", nil, selectDirectory)
	if err != nil || first == second {
		t.Fatalf("batch exports must not collide: %q, %v", second, err)
	}
	files, err := os.ReadDir(first)
	if err != nil || len(files) != 2 {
		t.Fatalf("batch files: %v, %v", files, err)
	}
	accounts := svc.accountStore.GetAccounts()
	reversed, err := accountmgr.WriteCPAAccountFiles(parent, []model.AccountInfo{accounts[1], accounts[0]}, store.WriteFileAtomically)
	if err != nil {
		t.Fatal(err)
	}
	for _, account := range accounts {
		filename := "antigravity-" + auth.NewAccountID(account.Profile.Email) + ".json"
		path := filepath.Join(first, filename)
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		var record map[string]string
		if err := json.Unmarshal(data, &record); err != nil {
			t.Fatal(err)
		}
		if reordered, err := os.ReadFile(filepath.Join(reversed, filename)); err != nil || string(reordered) != string(data) {
			t.Fatalf("account order changed CPA file identity: %v", err)
		}
		if !reflect.DeepEqual(record, map[string]string{"type": "antigravity", "email": account.Profile.Email, "refresh_token": account.Tokens.RefreshToken}) {
			t.Fatalf("CPA file contract: %#v", record)
		}
		if runtime.GOOS != "windows" {
			if info, err := os.Stat(path); err != nil || info.Mode().Perm() != 0600 {
				t.Fatalf("CPA file permissions: %v, %v", info, err)
			}
		}
	}
	if runtime.GOOS != "windows" {
		if info, err := os.Stat(first); err != nil || info.Mode().Perm() != 0700 {
			t.Fatalf("CPA directory permissions: %v, %v", info, err)
		}
	}

	before, err := os.ReadDir(parent)
	if err != nil {
		t.Fatal(err)
	}
	dialogErr := errors.New("directory dialog failed")
	for _, tc := range []struct {
		name  string
		paths []string
		err   error
	}{
		{name: "cancel"},
		{name: "dialog error", paths: []string{parent}, err: dialogErr},
		{name: "invalid selection", paths: []string{""}},
		{name: "mkdir failure", paths: []string{keep}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := svc.accounts().ExportWithDialog("cpa", "CPA", nil, func(mygo.OpenDialogOptions) ([]string, error) {
				return tc.paths, tc.err
			})
			if got != "" || (tc.name == "cancel" && err != nil) || (tc.name != "cancel" && err == nil) || (tc.err != nil && !errors.Is(err, tc.err)) {
				t.Fatalf("batch cancellation/error: %q, %v", got, err)
			}
		})
	}
	writeErr := errors.New("second file failed")
	calls := 0
	failedDir := ""
	got, err := accountmgr.WriteCPAAccountFiles(parent, svc.accountStore.GetAccounts(), func(path string, data []byte, disallowSymlinks bool) error {
		calls++
		failedDir = filepath.Dir(path)
		if !disallowSymlinks {
			t.Fatal("batch writes must reject symlinks")
		}
		if calls == 2 {
			return writeErr
		}
		return store.WriteFileAtomically(path, data, disallowSymlinks)
	})
	if got != "" || !errors.Is(err, writeErr) || calls != 2 {
		t.Fatalf("partial batch failure: %q, %v (calls=%d)", got, err, calls)
	}
	if _, err := os.Stat(failedDir); !os.IsNotExist(err) {
		t.Fatalf("partial export directory not removed: %v", err)
	}
	after, err := os.ReadDir(parent)
	if err != nil || !reflect.DeepEqual(before, after) {
		t.Fatalf("failure/cancellation changed other user files: %v, %v", after, err)
	}
	if data, err := os.ReadFile(keep); err != nil || string(data) != "user data" {
		t.Fatalf("user file changed: %q, %v", data, err)
	}
}

func TestImportAccountsPlatformBoundary(t *testing.T) {
	for _, input := range []string{
		`[{"type":"claude","profile":{"email":"wrong@example.com"},"tokens":{"refreshToken":"1//fake-wrong"}}]`,
		`[{"type":"claude","profile":{"email":"wrong@example.com"},"tokens":{"accessToken":"fake-access-only"}}]`,
		`[{"platform":"openai","type":"oauth","profile":{"email":"wrong@example.com"},"tokens":{"refreshToken":"1//fake-wrong"},"credentials":{"refresh_token":"1//fake-wrong"}}]`,
		`[{"profile":{"email":"valid@example.com"},"tokens":{"refreshToken":"1//fake-valid"}},{"type":"claude","profile":{"email":"wrong@example.com"},"tokens":{"refreshToken":"1//fake-wrong"}}]`,
		`{"type":"sub2api-data","version":1,"accounts":[{"platform":"claude","type":"oauth","credentials":{"email":"wrong@example.com","refresh_token":"1//fake-wrong"}}]}`,
		`{"refresh_token":"1//fake-malformed"`,
	} {
		svc := newAccountExportTestService(t)
		count, err := svc.ImportAccounts(input)
		if err == nil || count != 0 || len(svc.accountStore.GetAccounts()) != 0 {
			t.Fatalf("invalid platform/JSON accepted: count=%d err=%v", count, err)
		}
		if strings.Contains(err.Error(), "1//") {
			t.Fatalf("import error exposed credentials: %v", err)
		}
	}
	svc := newAccountExportTestService(t)
	note := "full backup note"
	account := model.AccountInfo{
		ID: "preserved-id", Profile: model.AccountProfile{Email: "full@example.com", Name: "Full Backup", Tier: model.TierPro},
		Tokens: model.OAuthTokens{RefreshToken: "1//fake-full", AccessToken: "fake-access"}, CustomNote: &note,
	}
	data, err := json.Marshal([]model.AccountInfo{account})
	if err != nil {
		t.Fatal(err)
	}
	if n, err := svc.ImportAccounts(string(data)); err != nil || n != 1 {
		t.Fatalf("full Studio backup import: %d, %v", n, err)
	}
	got := svc.accountStore.GetAccounts()[0]
	if got.ID != account.ID || got.Tokens != account.Tokens || got.Profile != account.Profile || got.CustomNote == nil || *got.CustomNote != note {
		t.Fatalf("full Studio backup metadata not preserved: %+v", got)
	}
	account.Tokens.RefreshToken = ""
	data, err = json.Marshal([]model.AccountInfo{account})
	if err != nil {
		t.Fatal(err)
	}
	target := newAccountExportTestService(t)
	if n, err := target.ImportAccounts(string(data)); err != nil || n != 1 {
		t.Fatalf("access-token-only native Studio backup import: %d, %v", n, err)
	}
	if got := target.accountStore.GetAccounts()[0]; got.ID != account.ID || got.Tokens != account.Tokens {
		t.Fatalf("access-token-only backup changed: %+v", got)
	}
}
