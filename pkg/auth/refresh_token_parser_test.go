package auth

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
)

func TestParseRejectsAmbiguousContinuation(t *testing.T) {
	const head = "1//synthetic-token-head-"
	for _, tail := range []string{"note", "ProductionAccountBackup", strings.Repeat("SyntheticTail_", 8)} {
		for _, separator := range []string{"\n", "\r\n", "\n   "} {
			input := head + separator + tail
			entries, err := parseRefreshTokenInput(input)
			if err == nil || len(entries) != 0 {
				t.Fatalf("歧义输入不应静默拼接或丢弃续行: entries=%v err=%v", entries, err)
			}
			if !strings.Contains(err.Error(), "第 2 行") || !strings.Contains(err.Error(), "行首加 #") {
				t.Fatalf("错误信息缺少行号或修正方法: %v", err)
			}
			if strings.Contains(err.Error(), head) || strings.Contains(err.Error(), tail) {
				t.Fatalf("错误信息不应包含输入凭据: %v", err)
			}
			if entries := Parse(input); len(entries) != 0 {
				t.Fatal("兼容入口不应返回歧义输入的部分结果")
			}

			result, err := (&OAuthFlowManager{}).ImportBatchRawText(input)
			if err == nil || result != nil || !strings.Contains(err.Error(), "第 2 行") {
				t.Fatalf("导入入口应在请求 Google 前返回解析错误: result=%v err=%v", result, err)
			}
		}
	}
}

func TestParseKeepsEntriesSeparate(t *testing.T) {
	cases := []struct {
		name  string
		input string
		want  []string
	}{
		{
			name:  "每行一条 token",
			input: "1//tokenAAAAAAAAAAAA\n1//tokenBBBBBBBBBBBB",
			want:  []string{"1//tokenAAAAAAAAAAAA", "1//tokenBBBBBBBBBBBB"},
		},
		{
			name:  "email 与 token 混排",
			input: "1//tokenAAAAAAAAAAAA\nuser@example.com:1//tokenBBBBBBBBBBBB",
			want:  []string{"1//tokenAAAAAAAAAAAA", "1//tokenBBBBBBBBBBBB"},
		},
		{
			name:  "显式标记的长备注不拼接",
			input: "1//tokenAAAAAAAAAAAA\n# ProductionAccountBackup\n1//tokenBBBBBBBBBBBB",
			want:  []string{"1//tokenAAAAAAAAAAAA", "1//tokenBBBBBBBBBBBB"},
		},
		{
			name:  "空行隔开的备注不拼接",
			input: "1//tokenAAAAAAAAAAAA\n\nProductionAccountBackup",
			want:  []string{"1//tokenAAAAAAAAAAAA"},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			entries, err := parseRefreshTokenInput(tc.input)
			if err != nil {
				t.Fatal(err)
			}
			if len(entries) != len(tc.want) {
				t.Fatalf("解析出 %d 条，期望 %d 条", len(entries), len(tc.want))
			}
			for i, want := range tc.want {
				if entries[i].Token != want {
					t.Fatalf("第 %d 条 Token 与原值不同", i)
				}
			}
		})
	}
}

func TestParseEmailTokenPair(t *testing.T) {
	entries := Parse("user@example.com:1//tokenAAAAAAAAAAAA")
	if len(entries) != 1 {
		t.Fatalf("解析出 %d 条，期望 1 条", len(entries))
	}
	if entries[0].Email != "user@example.com" || entries[0].Token != "1//tokenAAAAAAAAAAAA" {
		t.Fatal("邮箱或 Token 与原值不同")
	}
}

func TestParseJSONPreservesToken(t *testing.T) {
	const token = "1//synthetic-JSON-token"
	input := fmt.Sprintf("{\n  \"refresh_token\": %q,\n  \"note\": \"ProductionAccountBackup\"\n}", token)
	entries, err := parseRefreshTokenInput(input)
	if err != nil || len(entries) != 1 || entries[0].Token != token || entries[0].CustomNote != "ProductionAccountBackup" {
		t.Fatalf("JSON 中的字段不应作为续行处理: entries=%v err=%v", entries, err)
	}
}

func TestTokenRefreshErrorMessage(t *testing.T) {
	for _, body := range []string{
		`{"error":"invalid_grant","error_description":"Bad Request","error_uri":"https://example.invalid/details","request_id":"test-request-id"}`,
		`{"error":"invalid_grant"}`,
	} {
		msg := tokenRefreshError(400, []byte(body)).Error()
		for _, want := range []string{"invalid_grant", "换行截断", "HTTP 400", body} {
			if !strings.Contains(msg, want) {
				t.Fatalf("错误信息缺少 %q: %s", want, msg)
			}
		}
	}

	for _, body := range []string{"upstream unavailable", "{malformed-json", `{"error":"invalid_client"}`} {
		msg := tokenRefreshError(503, []byte(body)).Error()
		if !strings.Contains(msg, "HTTP 503") || !strings.Contains(msg, body) {
			t.Fatalf("错误信息应保留状态码及原始响应: %s", msg)
		}
	}
}

func TestParseJSONWithExplicitNotes(t *testing.T) {
	// JSON 的多行排版不会触发纯文本续行校验。
	input, err := json.MarshalIndent(map[string]any{
		"accounts": []map[string]string{{"refresh_token": "1//synthetic-token", "note": "LongAlphanumericNote"}},
	}, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	if entries := Parse(string(input)); len(entries) != 1 {
		t.Fatalf("应识别 JSON 备份中的账号，得到 %d 条", len(entries))
	}
}
