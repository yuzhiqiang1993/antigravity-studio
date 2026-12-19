package auth

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/network"
)

func TestParseCredentialFormatsFixture(t *testing.T) {
	data, err := os.ReadFile("testdata/credential_formats.json")
	if err != nil {
		t.Fatal(err)
	}
	var fixture struct {
		Cases []struct {
			Name    string              `json:"name"`
			Input   json.RawMessage     `json:"input"`
			Entries []RefreshTokenEntry `json:"entries"`
			Error   bool                `json:"error"`
		} `json:"cases"`
	}
	if err := json.Unmarshal(data, &fixture); err != nil {
		t.Fatal(err)
	}
	if len(fixture.Cases) == 0 {
		t.Fatal("共享凭据 fixture 未包含用例")
	}
	for _, tc := range fixture.Cases {
		t.Run(tc.Name, func(t *testing.T) {
			input := strings.TrimSpace(string(tc.Input))
			if strings.HasPrefix(input, `"`) {
				if err := json.Unmarshal(tc.Input, &input); err != nil {
					t.Fatal(err)
				}
			}
			entries, err := ParseWithError(input)
			if (err != nil) != tc.Error {
				t.Fatalf("解析错误状态不符: gotError=%t wantError=%t", err != nil, tc.Error)
			}
			if !slices.Equal(entries, tc.Entries) {
				t.Fatal("解析条目与共享 fixture 不一致")
			}
			if tc.Error && len(entries) != 0 {
				t.Fatal("解析失败不应返回部分凭据")
			}
			if !slices.Equal(Parse(input), entries) {
				t.Fatal("兼容入口与带错误入口的结果不一致")
			}
		})
	}
}

func TestParseCredentialJSONBoundaries(t *testing.T) {
	const token = "1//synthetic-boundary-token"
	for _, tc := range []struct {
		name  string
		input string
		fail  bool
	}{
		{"JSON 字符串不按纯文本扫描", fmt.Sprintf("%q", token), true},
		{"损坏 JSON 不按纯文本扫描", fmt.Sprintf(`{"refresh_token":%q`, token), true},
		{"access_token 不作为 RT", fmt.Sprintf(`{"access_token":%q}`, token), true},
		{"不递归扫描未知字段", fmt.Sprintf(`{"backup":{"refresh_token":%q}}`, token), true},
		{"混合平台不能因重复 token 而漏检", fmt.Sprintf(`[{"platform":"antigravity","type":"oauth","credentials":{"refresh_token":%q}},{"platform":"claude","type":"oauth","credentials":{"refresh_token":%q}}]`, token, token), true},
		{"Studio 版本不按 Sub2API 校验", fmt.Sprintf(`{"version":99,"accounts":[{"tokens":{"refreshToken":%q}}]}`, token), false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			entries, err := ParseWithError(tc.input)
			if tc.fail {
				if err == nil || len(entries) != 0 || len(Parse(tc.input)) != 0 {
					t.Fatal("无效 JSON 导入应整批拒绝且不得文本兜底")
				}
				if strings.Contains(err.Error(), token) {
					t.Fatal("解析错误不应包含凭据")
				}
				return
			}
			if err != nil || len(entries) != 1 || entries[0].Token != token {
				t.Fatal("应保留 Studio 备份兼容性")
			}
		})
	}
}

func TestParseRejectsAmbiguousContinuation(t *testing.T) {
	const head = "1//synthetic-token-head-"
	for _, tail := range []string{"note", "ProductionAccountBackup", strings.Repeat("SyntheticTail_", 8)} {
		for _, separator := range []string{"\n", "\r\n", "\n   "} {
			input := head + separator + tail
			entries, err := ParseWithError(input)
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

			result, err := (&OAuthFlowManager{clientRegistry: network.NewRegistry()}).ImportBatchRawTextContext(context.Background(), input)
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
			entries, err := ParseWithError(tc.input)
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
	entries, err := ParseWithError(input)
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
