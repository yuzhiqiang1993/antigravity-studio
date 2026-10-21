package host

import (
	"encoding/base64"
	"encoding/json"
	"strings"
	"testing"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
)

func TestBuildCredentialPayload_ParityWithCMP(t *testing.T) {
	acc := model.AccountInfo{
		Profile: model.AccountProfile{
			Email: "test@example.com",
			Name:  "Test User",
		},
		Tokens: model.OAuthTokens{
			AccessToken:     "ya29.test-access-token",
			RefreshToken:    "1//test-refresh-token",
			ExpiryTimestamp: 1760000000,
		},
	}

	// 1. macOS 平台 payload 格式校验
	darwinPayload := BuildCredentialPayload(acc, true)
	if !strings.HasPrefix(darwinPayload, "go-keyring-base64:") {
		t.Fatalf("macOS payload 必须以 go-keyring-base64: 为前缀, got: %s", darwinPayload)
	}
	b64Part := strings.TrimPrefix(darwinPayload, "go-keyring-base64:")
	decoded, err := base64.StdEncoding.DecodeString(b64Part)
	if err != nil {
		t.Fatalf("Base64 解码失败: %v", err)
	}

	var root map[string]any
	if err := json.Unmarshal(decoded, &root); err != nil {
		t.Fatalf("反序列化 JSON 失败: %v", err)
	}

	if root["auth_method"] != "consumer" {
		t.Errorf("auth_method 期望 consumer, got %v", root["auth_method"])
	}
	tokenObj, ok := root["token"].(map[string]any)
	if !ok {
		t.Fatalf("缺少 token 对象")
	}
	if tokenObj["access_token"] != "ya29.test-access-token" {
		t.Errorf("access_token 不匹配: %v", tokenObj["access_token"])
	}
	if tokenObj["refresh_token"] != "1//test-refresh-token" {
		t.Errorf("refresh_token 不匹配: %v", tokenObj["refresh_token"])
	}
	if tokenObj["token_type"] != "Bearer" {
		t.Errorf("token_type 期望 Bearer, got %v", tokenObj["token_type"])
	}

	// 2. Windows 平台 payload 格式校验
	winPayload := BuildCredentialPayload(acc, false)
	if strings.HasPrefix(winPayload, "go-keyring-base64:") {
		t.Fatalf("Windows payload 不应带有 base64 前缀: %s", winPayload)
	}
	var winRoot map[string]any
	if err := json.Unmarshal([]byte(winPayload), &winRoot); err != nil {
		t.Fatalf("Windows payload 应为直接 JSON: %v", err)
	}
	if winRoot["auth_method"] != "consumer" {
		t.Errorf("Windows auth_method 期望 consumer, got %v", winRoot["auth_method"])
	}
}
