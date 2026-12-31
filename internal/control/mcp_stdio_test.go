package control

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"

	"github.com/yuzhiqiang1993/antigravity-studio/internal/control/cli"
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

func sendMCPRequest(t *testing.T, client *cli.Client, input string) []byte {
	t.Helper()
	var out bytes.Buffer
	if err := cli.ServeMCPStdio(t.Context(), client, strings.NewReader(input+"\n"), &out); err != nil {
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

type mcpCallReply struct {
	ID     int `json:"id"`
	Result struct {
		IsError *bool `json:"isError"`
		Content []struct {
			Type string `json:"type"`
			Text string `json:"text"`
		} `json:"content"`
	} `json:"result"`
}

func callMCPTool(t *testing.T, client *cli.Client, name string, args map[string]json.RawMessage) Envelope {
	t.Helper()
	params, err := json.Marshal(struct {
		Name      string                     `json:"name"`
		Arguments map[string]json.RawMessage `json:"arguments"`
	}{name, args})
	if err != nil {
		t.Fatal(err)
	}
	raw := sendMCPRequest(t, client, `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":`+string(params)+`}`)
	var reply mcpCallReply
	if err := json.Unmarshal(raw, &reply); err != nil {
		t.Fatal(err)
	}
	result := reply.Result
	if reply.ID != 1 || len(result.Content) != 1 || result.Content[0].Type != "text" {
		t.Fatalf("工具 %s 未返回预期的 MCP 文本响应", name)
	}
	var buf bytes.Buffer
	if err := json.Compact(&buf, []byte(result.Content[0].Text)); err != nil {
		t.Fatal(err)
	}
	var env Envelope
	if err := json.Unmarshal(buf.Bytes(), &env); err != nil {
		t.Fatal(err)
	}
	if result.IsError == nil || *result.IsError == env.OK {
		t.Fatalf("工具 %s 的 isError 与响应状态不一致", name)
	}
	return env
}
