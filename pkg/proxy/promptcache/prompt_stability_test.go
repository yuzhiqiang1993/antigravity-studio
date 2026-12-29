package promptcache_test

import (
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"testing"
	"unicode/utf16"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/proxy/codec"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/proxy/promptcache"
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
	removed, added := promptcache.DiffPromptParagraphs(base, current)
	if len(removed) != 2 || removed[0] != "rule-a" || removed[1] != "rule-b" {
		t.Fatalf("removed = %v, want [rule-a rule-b] without duplicating middle anchor", removed)
	}
	if len(added) != 2 || added[0] != "rule-a-updated" || added[1] != "rule-b-updated" {
		t.Fatalf("added = %v, want [rule-a-updated rule-b-updated]", added)
	}

	reorderedBase := []string{"first", "second", "third"}
	reorderedCur := []string{"third", "second", "first"}
	rem2, add2 := promptcache.DiffPromptParagraphs(reorderedBase, reorderedCur)
	if len(rem2) == 0 || len(add2) == 0 {
		t.Fatalf("expected non-empty diff on crossing reorder: rem=%v add=%v", rem2, add2)
	}

	// 单段落首尾移动：LIS 应保住中间所有未改段落，仅产生移动那 1 段的移除与新增。
	moveBase := []string{"p0", "p1", "p2", "p3", "p4"}
	moveHeadToTail := []string{"p1", "p2", "p3", "p4", "p0"}
	remMove, addMove := promptcache.DiffPromptParagraphs(moveBase, moveHeadToTail)
	if !slices.Equal(remMove, []string{"p0"}) || !slices.Equal(addMove, []string{"p0"}) {
		t.Fatalf("head-to-tail move should diff only moved paragraph, got rem=%v add=%v", remMove, addMove)
	}
	moveTailToHead := []string{"p4", "p0", "p1", "p2", "p3"}
	remMove2, addMove2 := promptcache.DiffPromptParagraphs(moveBase, moveTailToHead)
	if !slices.Equal(remMove2, []string{"p4"}) || !slices.Equal(addMove2, []string{"p4"}) {
		t.Fatalf("tail-to-head move should diff only moved paragraph, got rem=%v add=%v", remMove2, addMove2)
	}
}

func TestPromptStabilityCurrentSystemOnWire(t *testing.T) {
	const base = "a\n\nb\n\nc"
	msgs := []codec.NeutralMessage{
		{Role: codec.NeutralRoleUser, Contents: []codec.NeutralContent{{Kind: codec.NeutralContentText, Text: "first"}}},
		{Role: codec.NeutralRoleUser, Contents: []codec.NeutralContent{{Kind: codec.NeutralContentText, Text: "second"}}},
	}
	type message struct{ Role, Content string }
	for _, protocol := range []string{model.ProtocolOpenAIChatCompletions, model.ProtocolOpenAIResponses} {
		var cache promptcache.PromptStabilityCache
		opts := promptcache.PromptStabilityOptions{Enabled: true, CatalogKey: protocol, SessionID: "current"}
		// 官方 Chat 也不能用 developer 发送增量。
		chat := protocol == model.ProtocolOpenAIChatCompletions
		first := &codec.NeutralRequest{SystemPrompt: base + "\n\nReply in English", Messages: msgs[:1], OfficialOpenAI: chat, PreferDeveloperRole: chat}
		cache.Apply(first, opts).Commit()
		for _, prompt := range []string{base + "\n\nReply in Chinese", base, base + "\n\nd", base + "\r\n \r\nd\n", "", " \t", base} {
			req := &codec.NeutralRequest{SystemPrompt: prompt, Messages: msgs, OfficialOpenAI: chat, PreferDeveloperRole: chat}
			cache.Apply(req, opts).Commit()
			body, err := codec.BuildUpstreamBody(protocol, req, nil, nil)
			if err != nil {
				t.Fatal(err)
			}
			var got struct {
				Messages     []message
				Instructions string
				Input        []struct{ Role string }
			}
			if err := json.Unmarshal(body, &got); err != nil {
				t.Fatal(err)
			}
			if chat {
				want := []message{{"user", "first"}, {"user", "second"}}
				if prompt != "" {
					want = append([]message{{"system", prompt}}, want...)
				}
				if !slices.Equal(got.Messages, want) {
					t.Fatalf("Chat 系统提示 %q 或用户消息被改写: %s", prompt, body)
				}
			} else if got.Instructions != prompt || len(got.Input) != 2 || got.Input[0].Role != "user" || got.Input[1].Role != "user" {
				t.Fatalf("第三方 Responses 系统提示 %q 或用户消息被改写: %s", prompt, body)
			}
		}
	}
}

func TestPromptStabilityCacheLanesRewindAndShiftReset(t *testing.T) {
	var cache promptcache.PromptStabilityCache

	// 1. 工具超集保序与计划模式轨道隔离
	req1 := &codec.NeutralRequest{
		SystemPrompt: "core rules\n\nplan step 1",
		Messages:     []codec.NeutralMessage{{Role: codec.NeutralRoleUser, Contents: []codec.NeutralContent{{Kind: codec.NeutralContentText, Text: "hi"}}}},
		Tools: []codec.NeutralToolDefinition{
			{Name: "enter_plan_mode"},
			{Name: "read_file"},
		},
	}
	res1 := cache.Apply(req1, promptcache.PromptStabilityOptions{
		Enabled: true, CatalogKey: "chat:p1:m1", SessionID: "s1", NormalizeToolJSON: true,
	})
	res1.Commit()
	if !res1.Applied || !res1.PlanLane || req1.SystemPrompt != "core rules\n\nplan step 1" || res1.OfferedTools != nil {
		t.Fatalf("unexpected initial plan result: res=%+v sys=%q", res1, req1.SystemPrompt)
	}

	// 第 2 轮反转工具顺序、只允许 read_file，并修改第二段系统指令。
	req2 := &codec.NeutralRequest{
		SystemPrompt: "core rules\n\nexec step 2",
		Messages: []codec.NeutralMessage{
			{Role: codec.NeutralRoleUser, Contents: []codec.NeutralContent{{Kind: codec.NeutralContentText, Text: "hi"}}},
			{Role: codec.NeutralRoleAssistant, Contents: []codec.NeutralContent{{Kind: codec.NeutralContentText, Text: "ok"}}},
			{Role: codec.NeutralRoleUser, Contents: []codec.NeutralContent{{Kind: codec.NeutralContentText, Text: "go"}}},
		},
		Tools: []codec.NeutralToolDefinition{{Name: "read_file"}, {Name: "enter_plan_mode"}},
		ToolChoice: &codec.NeutralToolChoice{
			Mode:         codec.NeutralToolChoiceAuto,
			AllowedNames: []string{"read_file"},
		},
	}
	res2 := cache.Apply(req2, promptcache.PromptStabilityOptions{
		Enabled: true, CatalogKey: "chat:p1:m1", SessionID: "s1", NormalizeToolJSON: true,
	})
	res2.Commit()
	if d := res2.Diagnostics; d == nil || d.First || !d.SystemChanged || !d.ToolsChanged || d.Matched != 1 || d.Compared != 1 || d.ResetReason != "" {
		t.Fatalf("expected instruction and permission changes with one matching message: %+v", d)
	}
	if !res2.Applied || len(res2.OfferedTools) != 1 || len(req2.Tools) != 2 || req2.Tools[0].Name != "enter_plan_mode" || req2.Tools[1].Name != "read_file" {
		t.Fatalf("stable tools order or offeredTools lost: res=%+v tools=%+v", res2, req2.Tools)
	}
	if _, ok := res2.OfferedTools["read_file"]; !ok || req2.SystemPrompt != "core rules\n\nexec step 2" {
		t.Fatalf("本轮工具权限或计划指令不正确: tools=%v sys=%q", res2.OfferedTools, req2.SystemPrompt)
	}
	if len(req2.HistoryUpdates) != 1 || req2.HistoryUpdates[0].AfterIndex != 3 ||
		req2.HistoryUpdates[0].Text != promptcache.FormatToolAvailabilityDelta([]string{"enter_plan_mode"}) {
		t.Fatalf("unexpected history updates: %+v", req2.HistoryUpdates)
	}

	// 3. 用户回退历史到第 1 轮长度 -> 二分 rewind 清除第 2 轮更新
	reqRewind := &codec.NeutralRequest{
		SystemPrompt: "core rules\n\nplan step 1",
		Messages:     []codec.NeutralMessage{{Role: codec.NeutralRoleUser, Contents: []codec.NeutralContent{{Kind: codec.NeutralContentText, Text: "hi"}}}},
		Tools:        []codec.NeutralToolDefinition{{Name: "enter_plan_mode"}, {Name: "read_file"}},
	}
	rewind := cache.Apply(reqRewind, promptcache.PromptStabilityOptions{
		Enabled: true, CatalogKey: "chat:p1:m1", SessionID: "s1", NormalizeToolJSON: true,
	})
	if d := rewind.Diagnostics; d == nil || !d.Shortened || d.ResetReason != "rewind" || d.Matched != 1 {
		t.Fatalf("rewind diagnostics: %+v", d)
	}
	if len(reqRewind.HistoryUpdates) != 0 {
		t.Fatalf("expected rewound history updates to be empty, got %+v", reqRewind.HistoryUpdates)
	}

	// 4. 官方 Responses 的非 Plan 轨道系统提示变化超过 50% 时重建起点。
	opts := promptcache.PromptStabilityOptions{Enabled: true, CatalogKey: "responses", SessionID: "s2", ServerLimitsTools: true}
	reqTools1 := &codec.NeutralRequest{
		SystemPrompt: "p1\n\np2\n\np3",
		Messages:     []codec.NeutralMessage{{Role: codec.NeutralRoleUser, Contents: []codec.NeutralContent{{Kind: codec.NeutralContentText, Text: "a"}}}},
		Tools:        []codec.NeutralToolDefinition{{Name: "read_file"}},
	}
	cache.Apply(reqTools1, opts).Commit()

	reqTools2 := &codec.NeutralRequest{
		SystemPrompt: "q1\n\nq2\n\nq3",
		Messages: []codec.NeutralMessage{
			{Role: codec.NeutralRoleUser, Contents: []codec.NeutralContent{{Kind: codec.NeutralContentText, Text: "a"}}},
			{Role: codec.NeutralRoleAssistant, Contents: []codec.NeutralContent{{Kind: codec.NeutralContentText, Text: "b"}}},
		},
		Tools: []codec.NeutralToolDefinition{{Name: "read_file"}},
	}
	if d := cache.Apply(reqTools2, opts).Diagnostics; d == nil || d.ResetReason != "system_shift" {
		t.Fatalf("missing system reset: %+v", d)
	}
	if reqTools2.SystemPrompt != "q1\n\nq2\n\nq3" || len(reqTools2.HistoryUpdates) != 0 {
		t.Fatalf("expected >50%% shift to reset opening prompt, got sys=%q updates=%+v", reqTools2.SystemPrompt, reqTools2.HistoryUpdates)
	}
}

func TestPromptStabilityPublishesOnlySuccessfulSessionDrafts(t *testing.T) {
	var cache promptcache.PromptStabilityCache
	opts := promptcache.PromptStabilityOptions{Enabled: true, CatalogKey: "chat", SessionID: "A"}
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
	if d := cache.Apply(work, opts).Diagnostics; d == nil || !d.ModeChanged || !d.ToolsChanged {
		t.Fatalf("expected mode and tool changes since last committed turn: %+v", d)
	}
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
			var cache promptcache.PromptStabilityCache
			opts := promptcache.PromptStabilityOptions{Enabled: true, CatalogKey: "responses", SessionID: "s", ServerLimitsTools: serverLimits}
			full := &codec.NeutralRequest{}
			for i := range 256 {
				full.Tools = append(full.Tools, codec.NeutralToolDefinition{Name: fmt.Sprintf("t%d", i)})
			}
			first := cache.Apply(full, opts)
			if first.OfferedTools != nil {
				t.Fatalf("无需筛选时应返回 nil: %v", first.OfferedTools)
			}
			first.Commit()
			plainReq := &codec.NeutralRequest{SystemPrompt: "plain sys"}
			plainRes := cache.Apply(plainReq, opts)
			if !plainRes.Applied || plainRes.OfferedTools != nil || len(plainReq.Tools) != 0 {
				t.Fatalf("无工具普通请求应走 plain 轨道且不引入历史工具或开启守卫: req=%+v res=%+v", plainReq, plainRes)
			}
			for _, req := range []*codec.NeutralRequest{
				{ToolChoice: &codec.NeutralToolChoice{Mode: codec.NeutralToolChoiceNone}},
				{Tools: []codec.NeutralToolDefinition{{Name: "now"}}, ToolChoice: &codec.NeutralToolChoice{Mode: codec.NeutralToolChoiceNone}},
			} {
				original := slices.Clone(req.Tools)
				res := cache.Apply(req, opts)
				if res.OfferedTools == nil || len(res.OfferedTools) != 0 || len(req.Tools) != len(original) || len(original) > 0 && req.Tools[0].Name != "now" {
					t.Fatalf("ToolChoice=NONE 请求引入历史工具或丢失拦截集合: req=%+v res=%+v", req, res)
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

func TestPromptStabilityHardLimitsPlainEmptyAndToolChoiceNone(t *testing.T) {
	t.Run("empty opening resets on non-empty prompt", func(t *testing.T) {
		var cache promptcache.PromptStabilityCache
		opts := promptcache.PromptStabilityOptions{Enabled: true, CatalogKey: "chat", SessionID: "empty-init"}
		r1 := &codec.NeutralRequest{
			SystemPrompt: "",
			Messages:     []codec.NeutralMessage{{Role: codec.NeutralRoleUser, Contents: []codec.NeutralContent{{Kind: codec.NeutralContentText, Text: "u1"}}}},
		}
		cache.Apply(r1, opts).Commit()
		r2 := &codec.NeutralRequest{
			SystemPrompt: "real system instructions",
			Messages: []codec.NeutralMessage{
				{Role: codec.NeutralRoleUser, Contents: []codec.NeutralContent{{Kind: codec.NeutralContentText, Text: "u1"}}},
				{Role: codec.NeutralRoleAssistant, Contents: []codec.NeutralContent{{Kind: codec.NeutralContentText, Text: "a1"}}},
			},
		}
		cache.Apply(r2, opts).Commit()
		if r2.SystemPrompt != "real system instructions" || len(r2.HistoryUpdates) != 0 {
			t.Fatalf("expected opening rebuild from empty prompt, got sys=%q updates=%+v", r2.SystemPrompt, r2.HistoryUpdates)
		}
	})

	t.Run("tool_choice none preserves unavailable snapshot", func(t *testing.T) {
		var cache promptcache.PromptStabilityCache
		opts := promptcache.PromptStabilityOptions{Enabled: true, CatalogKey: "chat", SessionID: "none-preserve"}
		msgs := []codec.NeutralMessage{{Role: codec.NeutralRoleUser, Contents: []codec.NeutralContent{{Kind: codec.NeutralContentText, Text: "u1"}}}}
		r1 := &codec.NeutralRequest{
			SystemPrompt: "s1\n\ns2",
			Messages:     msgs,
			Tools:        []codec.NeutralToolDefinition{{Name: "a"}, {Name: "b"}},
			ToolChoice:   &codec.NeutralToolChoice{Mode: codec.NeutralToolChoiceAuto, AllowedNames: []string{"a"}},
		}
		cache.Apply(r1, opts).Commit()
		msgs = append(msgs, codec.NeutralMessage{Role: codec.NeutralRoleAssistant, Contents: []codec.NeutralContent{{Kind: codec.NeutralContentText, Text: "ok"}}})
		r2 := &codec.NeutralRequest{
			SystemPrompt: "s1\n\ns2-updated",
			Messages:     msgs,
			Tools:        []codec.NeutralToolDefinition{{Name: "a"}, {Name: "b"}},
			ToolChoice:   &codec.NeutralToolChoice{Mode: codec.NeutralToolChoiceNone},
		}
		cache.Apply(r2, opts).Commit()
		if r2.SystemPrompt != "s1\n\ns2-updated" || len(r2.HistoryUpdates) != 1 || !slices.Equal(r2.HistoryUpdates, r1.HistoryUpdates) {
			t.Fatalf("系统指令变化不应重写工具可用性历史: %+v", r2)
		}
		for _, u := range r2.HistoryUpdates {
			if strings.Contains(u.Text, "no longer applies") {
				t.Fatalf("ToolChoice=NONE emitted contradictory notice: %+v", r2.HistoryUpdates)
			}
		}
	})

	t.Run("plain lane ignores thinking omission and hashes images", func(t *testing.T) {
		var cache promptcache.PromptStabilityCache
		opts := promptcache.PromptStabilityOptions{Enabled: true, CatalogKey: "responses", SessionID: "plain-think-img", ServerLimitsTools: true}
		sig := "sig-1"
		r1 := &codec.NeutralRequest{
			SystemPrompt: "p1\n\np2\n\np3\n\np4",
			Messages: []codec.NeutralMessage{
				{Role: codec.NeutralRoleUser, Contents: []codec.NeutralContent{
					{Kind: codec.NeutralContentText, Text: "look"},
					{Kind: codec.NeutralContentImage, MimeType: "image/png", Data: strings.Repeat("A", 8192)},
				}},
				{Role: codec.NeutralRoleAssistant, Contents: []codec.NeutralContent{
					{Kind: codec.NeutralContentThinking, Text: "private thoughts", Signature: &sig},
					{Kind: codec.NeutralContentText, Text: "answer"},
				}},
			},
		}
		res1 := cache.Apply(r1, opts)
		res1.Commit()
		if !res1.Applied || res1.OfferedTools != nil {
			t.Fatalf("plain lane failed: %+v", res1)
		}
		// 下一轮宿主省略了历史 thinking 块，但增量前缀哈希仍应命中缓存，保留 openingSystem。
		r2 := &codec.NeutralRequest{
			OfficialOpenAI:      true,
			PreferDeveloperRole: true,
			SystemPrompt:        "p1\n\np2\n\np3\n\np4-updated",
			Messages: []codec.NeutralMessage{
				{Role: codec.NeutralRoleUser, Contents: []codec.NeutralContent{
					{Kind: codec.NeutralContentText, Text: "look"},
					{Kind: codec.NeutralContentImage, MimeType: "image/png", Data: strings.Repeat("A", 8192)},
				}},
				{Role: codec.NeutralRoleAssistant, Contents: []codec.NeutralContent{
					{Kind: codec.NeutralContentText, Text: "answer"},
				}},
				{Role: codec.NeutralRoleUser, Contents: []codec.NeutralContent{{Kind: codec.NeutralContentText, Text: "next"}}},
			},
		}
		cache.Apply(r2, opts).Commit()
		if r2.SystemPrompt != "p1\n\np2\n\np3\n\np4" || len(r2.HistoryUpdates) != 1 || !strings.Contains(r2.HistoryUpdates[0].Text, "p4-updated") {
			t.Fatalf("thinking omission busted prefix cache: sys=%q updates=%+v", r2.SystemPrompt, r2.HistoryUpdates)
		}
		body, err := codec.BuildOpenAIResponsesRequestBody(r2, nil, nil)
		if err != nil {
			t.Fatal(err)
		}
		var got struct{ Input []struct{ Role string } }
		if err := json.Unmarshal(body, &got); err != nil {
			t.Fatal(err)
		}
		if len(got.Input) != len(r2.Messages)+2 || got.Input[0].Role != "developer" || got.Input[len(got.Input)-1].Role != "developer" {
			t.Fatal("官方 Responses 的原始指令和增量必须同为 developer")
		}

		opts.ServerLimitsTools = false
		compat := &codec.NeutralRequest{SystemPrompt: r1.SystemPrompt, Messages: r2.Messages}
		cache.Apply(compat, opts)
		if compat.SystemPrompt != r1.SystemPrompt || len(compat.HistoryUpdates) != 0 {
			t.Fatalf("切到第三方 Responses 后仍有旧系统增量: %+v", compat.HistoryUpdates)
		}
	})

	t.Run("update count and bytes caps reset opening", func(t *testing.T) {
		var cache promptcache.PromptStabilityCache
		opts := promptcache.PromptStabilityOptions{Enabled: true, CatalogKey: "responses", SessionID: "cap-plan", ServerLimitsTools: true}
		msgs := []codec.NeutralMessage{{Role: codec.NeutralRoleUser, Contents: []codec.NeutralContent{{Kind: codec.NeutralContentText, Text: "start"}}}}
		baseParas := make([]string, 20)
		for i := range baseParas {
			baseParas[i] = fmt.Sprintf("para-%d", i)
		}
		// 使用 plan lane 绕过 50% shift，专注验证 16 条硬上限触发重置。
		planTools := []codec.NeutralToolDefinition{{Name: "enter_plan_mode"}}
		req0 := &codec.NeutralRequest{SystemPrompt: strings.Join(baseParas, "\n\n"), Messages: slices.Clone(msgs), Tools: planTools}
		cache.Apply(req0, opts).Commit()

		var lastReq *codec.NeutralRequest
		for step := 1; step <= 17; step++ {
			msgs = append(msgs, codec.NeutralMessage{Role: codec.NeutralRoleUser, Contents: []codec.NeutralContent{{Kind: codec.NeutralContentText, Text: fmt.Sprintf("m-%d", step)}}})
			paras := slices.Clone(baseParas)
			paras[0] = fmt.Sprintf("para-0-v%d", step)
			req := &codec.NeutralRequest{SystemPrompt: strings.Join(paras, "\n\n"), Messages: slices.Clone(msgs), Tools: planTools}
			cache.Apply(req, opts).Commit()
			if step <= 16 && len(req.HistoryUpdates) != step {
				t.Fatalf("第 %d 轮提前丢失 developer 增量: %d", step, len(req.HistoryUpdates))
			}
			lastReq = req
		}
		if len(lastReq.HistoryUpdates) != 0 || !strings.Contains(lastReq.SystemPrompt, "para-0-v17") {
			t.Fatalf("expected hard cap reset at 17th update, got updates=%d sys=%q", len(lastReq.HistoryUpdates), lastReq.SystemPrompt)
		}
		large := strings.Repeat("x", 32<<10)
		req := &codec.NeutralRequest{SystemPrompt: large, Messages: msgs, Tools: planTools}
		cache.Apply(req, opts)
		if len(req.HistoryUpdates) != 0 || !strings.HasPrefix(req.SystemPrompt, large) {
			t.Fatal("超过 32 KiB 的 developer 增量未重建系统提示")
		}
	})
}

func TestObservePrefixIgnoresSlidingAnthropicCacheControl(t *testing.T) {
	var cache promptcache.PromptStabilityCache
	opts := promptcache.PromptStabilityOptions{Enabled: true, CatalogKey: "anthropic", SessionID: "s1"}
	turn1Req := &codec.NeutralRequest{
		TargetModelID:     "claude-opus",
		SystemPrompt:      "sys prompt",
		EnablePromptCache: true,
		Messages:          []codec.NeutralMessage{{Role: codec.NeutralRoleUser, Contents: []codec.NeutralContent{{Kind: codec.NeutralContentText, Text: "u1"}}}},
	}
	turn1Raw, err := codec.BuildAnthropicRequestBody(turn1Req, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	cache.ObservePrefix(turn1Raw, opts).Commit()

	turn2Req := &codec.NeutralRequest{
		TargetModelID:     "claude-opus",
		SystemPrompt:      "sys prompt",
		EnablePromptCache: true,
		Messages: []codec.NeutralMessage{
			{Role: codec.NeutralRoleUser, Contents: []codec.NeutralContent{{Kind: codec.NeutralContentText, Text: "u1"}}},
			{Role: codec.NeutralRoleAssistant, Contents: []codec.NeutralContent{{Kind: codec.NeutralContentText, Text: "a1"}}},
			{Role: codec.NeutralRoleUser, Contents: []codec.NeutralContent{{Kind: codec.NeutralContentText, Text: "u2"}}},
		},
	}
	turn2Raw, err := codec.BuildAnthropicRequestBody(turn2Req, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	turn2Res := cache.ObservePrefix(turn2Raw, opts)
	if turn2Res.Diagnostics == nil || turn2Res.Diagnostics.SystemChanged || turn2Res.Diagnostics.Matched != 1 {
		t.Fatalf("ObservePrefix misclassified sliding cache_control: %+v", turn2Res.Diagnostics)
	}
}
