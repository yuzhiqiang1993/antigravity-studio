//go:build darwin

package account

import (
	"bytes"
	"encoding/base64"
	"encoding/hex"
	"strings"
	"testing"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

func TestDarwinCredentialInputIsBoundedAndDoesNotChangeAccessPolicy(t *testing.T) {
	s := &DarwinCredentialStore{}
	for _, secret := range []string{"go-keyring-base64:Zml4dHVyZQ==", "quoted\"\nexit\n", ""} {
		command, err := s.credentialCommand([]byte(secret))
		if err != nil {
			t.Fatal(err)
		}
		if !strings.HasPrefix(command, "add-generic-password -U ") || strings.Count(command, "\n") != 1 || strings.Contains(command, " -A") || strings.Contains(command, " -T") {
			t.Fatal("credential input can execute extra commands or change access policy")
		}
	}
	if _, err := s.credentialCommand([]byte(strings.Repeat("a", 4096))); err == nil {
		t.Fatal("oversized input could be truncated by security interactive mode")
	}
}

func TestDarwinCredentialTrimsOversizedIDTokenAndPreservesEmail(t *testing.T) {
	longID := strings.Repeat("i", 3200)
	acc := model.AccountInfo{
		Profile: model.AccountProfile{Email: "user@example.com"},
		Tokens: model.OAuthTokens{
			AccessToken:     "ya29.access",
			RefreshToken:    "1//refresh",
			IDToken:         &longID,
			ExpiryTimestamp: 1800000000,
		},
	}
	s := &DarwinCredentialStore{slot: unifiedSlot}
	payload, err := s.buildPayload(acc)
	if err != nil {
		t.Fatalf("expected oversized IDToken to be trimmed for Keychain limit, got: %v", err)
	}
	command, err := s.credentialCommand(payload)
	if err != nil || !strings.Contains(command, " -s gemini -a antigravity-unified ") {
		t.Fatal("统一登录未写入对应的钥匙串条目")
	}
	raw, err := base64.StdEncoding.DecodeString(strings.TrimPrefix(string(payload), "go-keyring-base64:"))
	if err != nil || !bytes.Contains(raw, []byte(`"unified":true`)) {
		t.Fatal("裁剪超长 ID token 丢失统一登录类型")
	}
	t.Setenv("ANTIGRAVITY_STUDIO_SKIP_KEYCHAIN", "1")
	if err := s.Restore(t.Context(), &SystemCredentialSnapshot{Backend: "darwin"}); err == nil {
		t.Fatal("跨登录类型回滚未被拒绝")
	}
	email, access, refresh, ok := ParseSystemCredentialPayload(payload)
	if !ok || email != "user@example.com" || access != "ya29.access" || refresh != "1//refresh" {
		t.Fatalf("unexpected parsed payload: ok=%v email=%q access=%q refresh=%q", ok, email, access, refresh)
	}
	// 验证 Hex 编码形式的回读解析兼容
	hexEncoded := []byte(hex.EncodeToString(payload))
	email2, access2, _, ok2 := ParseSystemCredentialPayload(hexEncoded)
	if !ok2 || email2 != "user@example.com" || access2 != "ya29.access" {
		t.Fatalf("hex payload parse failed: ok=%v email=%q access=%q", ok2, email2, access2)
	}
}
