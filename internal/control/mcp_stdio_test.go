package control

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"
)

// 只按外部客户端能读到的 JSON 字段断言，不依赖工具注册表的内部结构。
type listedMCPProperty struct {
	Type  string             `json:"type"`
	Items *listedMCPProperty `json:"items"`
}

type listedMCPTool struct {
	Name        string `json:"name"`
	InputSchema struct {
		Properties map[string]listedMCPProperty `json:"properties"`
	} `json:"inputSchema"`
}

type mcpListReply struct {
	ID     int `json:"id"`
	Result struct {
		Tools []listedMCPTool `json:"tools"`
	} `json:"result"`
}

func sendMCPRequest(t *testing.T, client *Client, input string) []byte {
	t.Helper()
	var out bytes.Buffer
	if err := ServeMCPStdio(t.Context(), client, strings.NewReader(input+"\n"), &out); err != nil {
		t.Fatal(err)
	}
	return out.Bytes()
}

func listedMCPTools(t *testing.T) []listedMCPTool {
	t.Helper()
	raw := sendMCPRequest(t, nil, `{"jsonrpc":"2.0","id":1,"method":"tools/list"}`)
	var reply mcpListReply
	if err := json.Unmarshal(raw, &reply); err != nil {
		t.Fatal(err)
	}
	if reply.ID != 1 || len(reply.Result.Tools) == 0 {
		t.Fatal("MCP 工具清单为空或响应 ID 错误")
	}
	return reply.Result.Tools
}
