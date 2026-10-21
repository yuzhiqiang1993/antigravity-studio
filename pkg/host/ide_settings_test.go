package host

import (
	"context"
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
)

// 更新 jetski.cloudCodeUrl 时必须保留注释、格式与其他配置，不能整文件重新序列化。
func TestUpdateJetskiEndpointPreservesOtherSettings(t *testing.T) {
	input := `{
  // 用户自己的网络代理，绝不能被 Studio 删掉
  "http.proxy": "http://127.0.0.1:7890",
  "antigravity.proxyEndpoint": "https://keep.example.com",
  "editor.fontSize": 14,
  "jetski.cloudCodeUrl": "http://127.0.0.1:1111",
  "workbench.colorTheme": "Dark Modern"
}
`
	got := updateJetskiEndpoint(input, "http://127.0.0.1:8345")

	for _, want := range []string{
		`"http.proxy": "http://127.0.0.1:7890"`,
		`"antigravity.proxyEndpoint": "https://keep.example.com"`,
		`"editor.fontSize": 14`,
		`"workbench.colorTheme": "Dark Modern"`,
		`// 用户自己的网络代理`,
	} {
		if !strings.Contains(got, want) {
			t.Fatalf("更新后丢失配置 %q:\n%s", want, got)
		}
	}
	if !strings.Contains(got, `"jetski.cloudCodeUrl": "http://127.0.0.1:8345"`) {
		t.Fatalf("端点未更新:\n%s", got)
	}
	if strings.Contains(got, "1111") {
		t.Fatalf("旧端点残留:\n%s", got)
	}
}

// 缺少 jetski.cloudCodeUrl 时应只追加这一项，且结果仍是合法 JSON。
func TestUpdateJetskiEndpointInsertsWhenMissing(t *testing.T) {
	input := "{\n  \"editor.fontSize\": 14\n}\n"
	got := updateJetskiEndpoint(input, "http://127.0.0.1:8345")

	var parsed map[string]any
	if err := json.Unmarshal([]byte(got), &parsed); err != nil {
		t.Fatalf("插入后不是合法 JSON: %v\n%s", err, got)
	}
	if parsed[IdeSettingKey] != "http://127.0.0.1:8345" {
		t.Fatalf("端点未写入: %#v", parsed)
	}
	if parsed["editor.fontSize"] != float64(14) {
		t.Fatalf("原有配置丢失: %#v", parsed)
	}
}

// 移除时只删 jetski.cloudCodeUrl，其他配置与逗号结构保持合法。
func TestRemoveJetskiEndpointKeepsOtherSettings(t *testing.T) {
	input := "{\n  \"editor.fontSize\": 14,\n  \"jetski.cloudCodeUrl\": \"http://127.0.0.1:8345\",\n  \"workbench.colorTheme\": \"Dark Modern\"\n}\n"
	got := removeJetskiEndpoint(input)

	var parsed map[string]any
	if err := json.Unmarshal([]byte(got), &parsed); err != nil {
		t.Fatalf("移除后不是合法 JSON: %v\n%s", err, got)
	}
	if _, exists := parsed[IdeSettingKey]; exists {
		t.Fatalf("端点未移除:\n%s", got)
	}
	if parsed["editor.fontSize"] != float64(14) || parsed["workbench.colorTheme"] != "Dark Modern" {
		t.Fatalf("其他配置丢失: %#v", parsed)
	}
}

// 收据回滚：除托管端点外没有其他改动时，恢复原始内容；有额外改动时只回滚端点。
func TestRestoreManagedJetskiEndpoint(t *testing.T) {
	original := "{\n  \"editor.fontSize\": 14\n}\n"
	receipt := &model.IdeReceipt{
		SettingsPath:    "/tmp/settings.json",
		ManagedEndpoint: "http://127.0.0.1:8345",
		OriginalContent: original,
	}

	managed := updateJetskiEndpoint(original, receipt.ManagedEndpoint)
	if restored := restoreManagedJetskiEndpoint(managed, receipt); restored != original {
		t.Fatalf("应恢复原始内容:\nwant=%q\ngot=%q", original, restored)
	}

	edited := updateJetskiEndpoint(managed, "http://127.0.0.1:8345")
	edited = strings.Replace(edited, `"editor.fontSize": 14`, `"editor.fontSize": 16`, 1)
	restored := restoreManagedJetskiEndpoint(edited, receipt)
	if strings.Contains(restored, IdeSettingKey) {
		t.Fatalf("托管端点应被移除:\n%s", restored)
	}
	if !strings.Contains(restored, `"editor.fontSize": 16`) {
		t.Fatalf("用户后续改动不能被覆盖:\n%s", restored)
	}
}

// 启用 IDE 代理不得删除用户自己的 http.proxy；停用后也应完整还原。
func TestEnableIdeKeepsUserHttpProxy(t *testing.T) {
	tmpDir := t.TempDir()
	settingsPath := filepath.Join(tmpDir, "settings.json")
	original := "{\n  \"http.proxy\": \"http://127.0.0.1:7890\",\n  \"editor.fontSize\": 14\n}\n"
	if err := os.WriteFile(settingsPath, []byte(original), 0644); err != nil {
		t.Fatal(err)
	}

	store := NewHostOwnershipStore(tmpDir)
	if err := store.EnableIde(8345, settingsPath); err != nil {
		t.Fatalf("EnableIde: %v", err)
	}
	enabled, _ := os.ReadFile(settingsPath)
	if !strings.Contains(string(enabled), `"http.proxy": "http://127.0.0.1:7890"`) {
		t.Fatalf("启用后用户 http.proxy 被删除:\n%s", enabled)
	}
	if !strings.Contains(string(enabled), `"jetski.cloudCodeUrl": "http://127.0.0.1:8345"`) {
		t.Fatalf("启用后端点未写入:\n%s", enabled)
	}

	if err := store.DisableIde(settingsPath); err != nil {
		t.Fatalf("DisableIde: %v", err)
	}
	disabled, _ := os.ReadFile(settingsPath)
	if string(disabled) != original {
		t.Fatalf("停用后应完整还原:\nwant=%q\ngot=%q", original, disabled)
	}
}

// 旧版本写入毫秒的 IDE 凭据库应被自愈修复为秒。
func TestRepairLegacyIdeCredentialExpiry(t *testing.T) {
	tmpDir := t.TempDir()
	dbPath := filepath.Join(tmpDir, "state.vscdb")
	db, err := sql.Open("sqlite", dbPath)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`CREATE TABLE ItemTable (key TEXT UNIQUE ON CONFLICT REPLACE, value BLOB);`); err != nil {
		t.Fatal(err)
	}

	codec := &ProtobufCodec{}
	const legacyMillis = int64(1792395779512)
	oauthPayload := codec.CreateOAuthInfo("ya29.legacy", "1//legacy", legacyMillis, "", false)
	oauthTopic := codec.CreateUnifiedStateEntry("oauthTokenInfoSentinelKey", oauthPayload)
	userStatusTopic := codec.CreateUnifiedStateEntry(
		"userStatusSentinelKey",
		codec.CreateMinimalUserStatus("dev@antigravity.io", ""),
	)
	for key, value := range map[string]string{
		"antigravityUnifiedStateSync.oauthToken": oauthTopic,
		"antigravityUnifiedStateSync.userStatus": userStatusTopic,
	} {
		if _, err := db.Exec("INSERT INTO ItemTable (key, value) VALUES (?, ?);", key, value); err != nil {
			t.Fatal(err)
		}
	}
	_ = db.Close()

	repaired, err := repairLegacyCredentialExpiry(context.Background(), dbPath)
	if err != nil {
		t.Fatalf("repair: %v", err)
	}
	if !repaired {
		t.Fatal("应识别并修复毫秒级过期时间")
	}

	injector := NewSQLiteStateDbInjector()
	tokens, rawExpiry, err := injector.readOAuthTokensRaw(context.Background(), dbPath)
	if err != nil {
		t.Fatalf("read after repair: %v", err)
	}
	if rawExpiry != legacyMillis/1000 {
		t.Fatalf("修复后秒字段应为 %d，实际 %d", legacyMillis/1000, rawExpiry)
	}
	if tokens.AccessToken != "ya29.legacy" || tokens.RefreshToken != "1//legacy" {
		t.Fatalf("凭据不应被破坏: %+v", tokens)
	}
	profile, err := injector.ReadProfile(context.Background(), dbPath)
	if err != nil || profile.Email != "dev@antigravity.io" {
		t.Fatalf("账号信息不应被破坏: %+v err=%v", profile, err)
	}

	// 已修复的数据不应反复触发写盘。
	again, err := repairLegacyCredentialExpiry(context.Background(), dbPath)
	if err != nil || again {
		t.Fatalf("重复修复应为 no-op: repaired=%v err=%v", again, err)
	}
}
func TestStateDbInjectsSecondsIntoTimestamp(t *testing.T) {
	tmpDir := t.TempDir()
	dbPath := filepath.Join(tmpDir, "state.vscdb")
	injector := NewSQLiteStateDbInjector()

	const expiryMillis = int64(1792395779512)
	tokens := model.OAuthTokens{
		AccessToken:     "ya29.test-access-token",
		RefreshToken:    "1//test-refresh-token",
		ExpiryTimestamp: expiryMillis,
		TokenType:       "Bearer",
	}
	if err := injector.InjectOAuthCredentials(context.Background(), dbPath, tokens, "dev@antigravity.io"); err != nil {
		t.Fatalf("InjectOAuthCredentials: %v", err)
	}

	db, err := sql.Open("sqlite", dbPath)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	var raw string
	if err := db.QueryRow("SELECT value FROM ItemTable WHERE key = ? LIMIT 1;", "antigravityUnifiedStateSync.oauthToken").Scan(&raw); err != nil {
		t.Fatalf("读取注入值: %v", err)
	}
	decoded, err := base64.StdEncoding.DecodeString(raw)
	if err != nil {
		t.Fatalf("base64 解码: %v", err)
	}

	codec := &ProtobufCodec{}
	var expirySeconds int64 = -1
	var walk func([]byte, int)
	walk = func(buf []byte, depth int) {
		if depth > 6 {
			return
		}
		fields, _ := codec.ReadFields(buf)
		for _, f := range fields {
			if f.BytesValue == nil {
				continue
			}
			if decodedInner, err := base64.StdEncoding.DecodeString(string(f.BytesValue)); err == nil && len(decodedInner) > 0 {
				walk(decodedInner, depth+1)
				continue
			}
			inner, _ := codec.ReadFields(f.BytesValue)
			for _, tf := range inner {
				if tf.FieldNumber == 1 && tf.BytesValue == nil && tf.VarintValue > 1_000_000_000 {
					expirySeconds = int64(tf.VarintValue)
				}
			}
			walk(f.BytesValue, depth+1)
		}
	}
	walk(decoded, 0)

	if expirySeconds != expiryMillis/1000 {
		t.Fatalf("expiry 应写入秒级 %d，实际 %d", expiryMillis/1000, expirySeconds)
	}
}
