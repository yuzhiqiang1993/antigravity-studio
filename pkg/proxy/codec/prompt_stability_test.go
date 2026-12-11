package codec_test

import (
	"encoding/base64"
	"encoding/binary"
	"fmt"
	"slices"
	"strings"
	"testing"
	"unicode/utf16"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/proxy/codec"
)

func TestDiffPromptParagraphsAnchorsAndReordering(t *testing.T) {
	base := []string{
		"header",
		"rule-a",
		"very-long-shared-instructions",
		"rule-b",
		"footer",
	}
	current := []string{
		"header",
		"rule-a-updated",
		"very-long-shared-instructions",
		"rule-b-updated",
		"footer",
	}
	removed, added := codec.DiffPromptParagraphs(base, current)
	if len(removed) != 2 || removed[0] != "rule-a" || removed[1] != "rule-b" {
		t.Fatalf("removed = %v, want [rule-a rule-b] without duplicating middle anchor", removed)
	}
	if len(added) != 2 || added[0] != "rule-a-updated" || added[1] != "rule-b-updated" {
		t.Fatalf("added = %v, want [rule-a-updated rule-b-updated]", added)
	}

	reorderedBase := []string{"first", "second", "third"}
	reorderedCur := []string{"third", "second", "first"}
	rem2, add2 := codec.DiffPromptParagraphs(reorderedBase, reorderedCur)
	if len(rem2) == 0 || len(add2) == 0 {
		t.Fatalf("expected non-empty diff on crossing reorder: rem=%v add=%v", rem2, add2)
	}
}

func TestPromptStabilityCacheLanesRewindAndShiftReset(t *testing.T) {
	var cache codec.PromptStabilityCache

	// 1. 工具超集保序与计划模式轨道隔离
	req1 := &codec.NeutralRequest{
		SystemPrompt: "core rules\n\nplan step 1",
		Messages:     []codec.NeutralMessage{{Role: codec.NeutralRoleUser, Contents: []codec.NeutralContent{{Kind: codec.NeutralContentText, Text: "hi"}}}},
		Tools: []codec.NeutralToolDefinition{
			{Name: "enter_plan_mode"},
			{Name: "read_file"},
		},
	}
	res1 := cache.Apply(req1, codec.PromptStabilityOptions{
		Enabled: true, CatalogKey: "chat:p1:m1", SessionID: "s1", NormalizeToolJSON: true,
	})
	res1.Commit()
	if !res1.Applied || !res1.PlanLane || !strings.Contains(req1.SystemPrompt, "core rules") || len(res1.OfferedTools) != 2 {
		t.Fatalf("unexpected initial plan result: res=%+v sys=%q", res1, req1.SystemPrompt)
	}

	// 第 2 轮减少一个工具（只提供 read_file），并修改第二段系统指令
	req2 := &codec.NeutralRequest{
		SystemPrompt: "core rules\n\nexec step 2",
		Messages: []codec.NeutralMessage{
			{Role: codec.NeutralRoleUser, Contents: []codec.NeutralContent{{Kind: codec.NeutralContentText, Text: "hi"}}},
			{Role: codec.NeutralRoleAssistant, Contents: []codec.NeutralContent{{Kind: codec.NeutralContentText, Text: "ok"}}},
			{Role: codec.NeutralRoleUser, Contents: []codec.NeutralContent{{Kind: codec.NeutralContentText, Text: "go"}}},
		},
		Tools: []codec.NeutralToolDefinition{{Name: "enter_plan_mode"}, {Name: "read_file"}},
		ToolChoice: &codec.NeutralToolChoice{
			Mode:         codec.NeutralToolChoiceAuto,
			AllowedNames: []string{"read_file"},
		},
	}
	res2 := cache.Apply(req2, codec.PromptStabilityOptions{
		Enabled: true, CatalogKey: "chat:p1:m1", SessionID: "s1", NormalizeToolJSON: true,
	})
	res2.Commit()
	if !res2.Applied || len(req2.Tools) != 2 || req2.Tools[0].Name != "enter_plan_mode" || req2.Tools[1].Name != "read_file" {
		t.Fatalf("stable tools order lost: %+v", req2.Tools)
	}
	if !strings.HasPrefix(req2.SystemPrompt, "core rules\n\nplan step 1") {
		t.Fatalf("opening system prompt drifted: %q", req2.SystemPrompt)
	}
	if len(req2.HistoryUpdates) != 1 || req2.HistoryUpdates[0].AfterIndex != 3 || !strings.Contains(req2.HistoryUpdates[0].Text, "exec step 2") {
		t.Fatalf("unexpected history updates: %+v", req2.HistoryUpdates)
	}

	// 3. 用户回退历史到第 1 轮长度 -> 二分 rewind 清除第 2 轮更新
	reqRewind := &codec.NeutralRequest{
		SystemPrompt: "core rules\n\nplan step 1",
		Messages:     []codec.NeutralMessage{{Role: codec.NeutralRoleUser, Contents: []codec.NeutralContent{{Kind: codec.NeutralContentText, Text: "hi"}}}},
		Tools:        []codec.NeutralToolDefinition{{Name: "enter_plan_mode"}, {Name: "read_file"}},
	}
	cache.Apply(reqRewind, codec.PromptStabilityOptions{
		Enabled: true, CatalogKey: "chat:p1:m1", SessionID: "s1", NormalizeToolJSON: true,
	})
	if len(reqRewind.HistoryUpdates) != 0 {
		t.Fatalf("expected rewound history updates to be empty, got %+v", reqRewind.HistoryUpdates)
	}

	// 4. 非 Plan 轨道系统提示变化超过 50% -> 自动重建起点
	reqTools1 := &codec.NeutralRequest{
		SystemPrompt: "p1\n\np2\n\np3",
		Messages:     []codec.NeutralMessage{{Role: codec.NeutralRoleUser, Contents: []codec.NeutralContent{{Kind: codec.NeutralContentText, Text: "a"}}}},
		Tools:        []codec.NeutralToolDefinition{{Name: "read_file"}},
	}
	cache.Apply(reqTools1, codec.PromptStabilityOptions{Enabled: true, CatalogKey: "chat:p2:m2", SessionID: "s2"}).Commit()

	reqTools2 := &codec.NeutralRequest{
		SystemPrompt: "q1\n\nq2\n\nq3",
		Messages: []codec.NeutralMessage{
			{Role: codec.NeutralRoleUser, Contents: []codec.NeutralContent{{Kind: codec.NeutralContentText, Text: "a"}}},
			{Role: codec.NeutralRoleAssistant, Contents: []codec.NeutralContent{{Kind: codec.NeutralContentText, Text: "b"}}},
		},
		Tools: []codec.NeutralToolDefinition{{Name: "read_file"}},
	}
	cache.Apply(reqTools2, codec.PromptStabilityOptions{Enabled: true, CatalogKey: "chat:p2:m2", SessionID: "s2"})
	if reqTools2.SystemPrompt != "q1\n\nq2\n\nq3" || len(reqTools2.HistoryUpdates) != 0 {
		t.Fatalf("expected >50%% shift to reset opening prompt, got sys=%q updates=%+v", reqTools2.SystemPrompt, reqTools2.HistoryUpdates)
	}
}

func TestPromptStabilityPublishesOnlySuccessfulSessionDrafts(t *testing.T) {
	var cache codec.PromptStabilityCache
	opts := codec.PromptStabilityOptions{Enabled: true, CatalogKey: "chat", SessionID: "A"}
	request := func(tool string) *codec.NeutralRequest {
		return &codec.NeutralRequest{Tools: []codec.NeutralToolDefinition{{Name: tool}}}
	}
	failed := request("failed_secret")
	failed.HasStrippedToolIDs = true
	failedDraft := cache.Apply(failed, opts)
	plan := request("enter_plan_mode")
	plan.SystemPrompt = "plan opening"
	cache.Apply(plan, opts).Commit()
	failedDraft.Commit() // 同一旧快照的迟到提交不能覆盖成功轮次。
	work := request("run")
	work.SystemPrompt = "work opening"
	cache.Apply(work, opts)
	if len(work.Tools) != 2 || work.Tools[0].Name != "enter_plan_mode" || work.Tools[1].Name != "run" || work.SingleToolCall || work.SystemPrompt != "work opening" {
		t.Fatalf("同会话跨轨道的工具、提示或降级标记错误: %+v", work)
	}
	otherOpts := opts
	otherOpts.SessionID = "B"
	other := request("public")
	cache.Apply(other, otherOpts)
	if len(other.Tools) != 1 || other.Tools[0].Name != "public" || other.SingleToolCall {
		t.Fatalf("跨会话泄露: %+v", other)
	}
	late := cache.Apply(request("before_stop"), opts)
	cache.Clear()
	late.Commit()
	if res := cache.Apply(request("old_request"), opts); res.Applied {
		t.Fatal("停机前创建的请求在缓存清空后仍取得快照")
	}
	opts.Generation = cache.Generation()
	restarted := request("after_stop")
	cache.Apply(restarted, opts)
	if len(restarted.Tools) != 1 || restarted.Tools[0].Name != "after_stop" {
		t.Fatalf("停机后恢复了过期工具: %+v", restarted.Tools)
	}
}

func TestPromptStabilityEmptyPermissionsAndCapacity(t *testing.T) {
	for _, serverLimits := range []bool{false, true} {
		t.Run(fmt.Sprintf("serverLimits=%t", serverLimits), func(t *testing.T) {
			var cache codec.PromptStabilityCache
			opts := codec.PromptStabilityOptions{Enabled: true, CatalogKey: "responses", SessionID: "s", ServerLimitsTools: serverLimits}
			full := &codec.NeutralRequest{}
			for i := range 256 {
				full.Tools = append(full.Tools, codec.NeutralToolDefinition{Name: fmt.Sprintf("t%d", i)})
			}
			first := cache.Apply(full, opts)
			if first.OfferedTools != nil {
				t.Fatalf("无需筛选时应返回 nil: %v", first.OfferedTools)
			}
			first.Commit()
			for _, req := range []*codec.NeutralRequest{
				{},
				{Tools: []codec.NeutralToolDefinition{{Name: "now"}}, ToolChoice: &codec.NeutralToolChoice{Mode: codec.NeutralToolChoiceNone}},
			} {
				original := slices.Clone(req.Tools)
				res := cache.Apply(req, opts)
				if res.OfferedTools == nil || len(res.OfferedTools) != 0 || len(req.Tools) != len(original) || len(original) > 0 && req.Tools[0].Name != "now" {
					t.Fatalf("零权限请求引入历史工具或丢失拦截集合: req=%+v res=%+v", req, res)
				}
			}
			newTool := &codec.NeutralRequest{Tools: []codec.NeutralToolDefinition{{Name: "new"}}}
			cache.Apply(newTool, opts)
			if len(newTool.Tools) != 256 || newTool.Tools[255].Name != "new" {
				t.Fatal("目录已满时丢失本轮工具")
			}
			oversize := &codec.NeutralRequest{}
			for i := range 260 {
				oversize.Tools = append(oversize.Tools, codec.NeutralToolDefinition{Name: fmt.Sprintf("offered%d", i)})
			}
			cache.Apply(oversize, opts).Commit()
			if len(oversize.Tools) != 260 || oversize.Tools[259].Name != "offered259" {
				t.Fatal("本轮声明超过缓存容量时被截断")
			}
		})
	}
}

func TestGeminiInboundSchemaToolConfigAndTextInlineData(t *testing.T) {
	utf16Units := utf16.Encode([]rune(`{"ok":true}`))
	rawUTF16 := make([]byte, 2+len(utf16Units)*2)
	rawUTF16[0], rawUTF16[1] = 0xFF, 0xFE
	for i, u := range utf16Units {
		binary.LittleEndian.PutUint16(rawUTF16[2+i*2:], u)
	}
	b64JSON := base64.StdEncoding.EncodeToString(rawUTF16)

	inbound := `{
		"model":"studio-custom",
		"request":{
			"contents":[{
				"role":"user",
				"parts":[
					{"text":"inspect"},
					{"inlineData":{"mimeType":"application/json","displayName":"cfg.json","data":"` + b64JSON + `"}}
				]
			}],
			"tools":[{
				"functionDeclarations":[{
					"name":"run_tool",
					"parametersJsonSchema":{"type":["string","null"],"minLength":"keep-not-schema-only-test","properties":{"A":{"type":"STRING"}}}
				}]
			}],
			"toolConfig":{"functionCallingConfig":{"mode":"ANY","allowedFunctionNames":["run_tool"]}}
		}
	}`
	req, err := codec.ParseInboundRequestWithDiagnostics([]byte(inbound), false, nil, codec.DownstreamGemini)
	if err != nil {
		t.Fatalf("parse Gemini inbound: %v", err)
	}
	if len(req.Messages) != 1 || len(req.Messages[0].Contents) != 2 {
		t.Fatalf("unexpected parsed contents: %+v", req.Messages)
	}
	att := req.Messages[0].Contents[1]
	if att.Kind != codec.NeutralContentText || !strings.Contains(att.Text, `[cfg.json (application/json)]`) || !strings.Contains(att.Text, `{"ok":true}`) {
		t.Fatalf("text inlineData decoded unexpectedly: %+v", att)
	}
	if !req.HasStrippedToolIDs && len(req.Tools) != 1 {
		t.Fatalf("tools = %+v", req.Tools)
	}
	if !req.Tools[0].RawJSONSchema {
		t.Fatalf("expected parametersJsonSchema to set RawJSONSchema=true")
	}
	if req.ToolChoice == nil || req.ToolChoice.Mode != codec.NeutralToolChoiceRequired || len(req.ToolChoice.AllowedNames) != 1 || req.ToolChoice.AllowedNames[0] != "run_tool" {
		t.Fatalf("unexpected ToolChoice: %+v", req.ToolChoice)
	}
}
