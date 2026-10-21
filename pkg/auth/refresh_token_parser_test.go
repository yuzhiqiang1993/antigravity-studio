package auth

import (
	"testing"
)

func TestRefreshTokenParser(t *testing.T) {
	t.Run("单条纯 Token 解析", func(t *testing.T) {
		input := "1//abc123DEF456_xyz"
		entries := Parse(input)
		if len(entries) != 1 {
			t.Fatalf("预期 1 条结果，得到 %d", len(entries))
		}
		if entries[0].Token != input {
			t.Errorf("预期 Token 为 %s，得到 %s", input, entries[0].Token)
		}
	})

	t.Run("多行带邮箱分隔符解析", func(t *testing.T) {
		input := `
		# 测试注释
		user1@example.com----1//token_one
		1//token_two::user2@example.com
		user3@example.com 1//token_three
		1//token_four
		`
		entries := Parse(input)
		if len(entries) != 4 {
			t.Fatalf("预期 4 条结果，得到 %d", len(entries))
		}
		if entries[0].Email != "user1@example.com" || entries[0].Token != "1//token_one" {
			t.Errorf("第 1 条解析异常: %+v", entries[0])
		}
		if entries[1].Email != "user2@example.com" || entries[1].Token != "1//token_two" {
			t.Errorf("第 2 条解析异常: %+v", entries[1])
		}
		if entries[2].Email != "user3@example.com" || entries[2].Token != "1//token_three" {
			t.Errorf("第 3 条解析异常: %+v", entries[2])
		}
		if entries[3].Token != "1//token_four" || entries[3].Email != "" {
			t.Errorf("第 4 条解析异常: %+v", entries[3])
		}
	})

	t.Run("JSON 数组与 accounts 嵌套结构解析", func(t *testing.T) {
		input := `
		{
			"accounts": [
				{
					"email": "demo013@lab.test",
					"refresh_token": "1//json_tok_1",
					"name": "User One",
					"note": "测试备注"
				},
				{
					"profile": {
						"email": "demo014@lab.test",
						"name": "User Two"
					},
					"tokens": {
						"refreshToken": "1//json_tok_2"
					}
				}
			]
		}
		`
		entries := Parse(input)
		if len(entries) != 2 {
			t.Fatalf("预期 2 条结果，得到 %d", len(entries))
		}
		if entries[0].Email != "demo013@lab.test" || entries[0].Token != "1//json_tok_1" || entries[0].CustomNote != "测试备注" {
			t.Errorf("第 1 条 JSON 解析异常: %+v", entries[0])
		}
		if entries[1].Email != "demo014@lab.test" || entries[1].Token != "1//json_tok_2" || entries[1].Name != "User Two" {
			t.Errorf("第 2 条 JSON 解析异常: %+v", entries[1])
		}
	})

	t.Run("去重特性", func(t *testing.T) {
		input := `
		1//duplicate_token
		demo015@lab.test:1//duplicate_token
		1//duplicate_token
		`
		entries := Parse(input)
		if len(entries) != 1 {
			t.Fatalf("预期去重后得到 1 条，实际得到 %d", len(entries))
		}
	})
}
