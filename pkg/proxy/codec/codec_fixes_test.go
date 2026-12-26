package codec

import (
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"reflect"
	"strings"
	"testing"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/jsonwire"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

func TestAdaptersOmitOrphanToolChoiceNoneAndFixResponses(t *testing.T) {
	// 1. Chat & Anthropic 在构建后 tools 为空时不写入孤立 tool_choice。
	orphanReq := &NeutralRequest{
		TargetModelID: "test-model",
		Messages:      []NeutralMessage{{Role: NeutralRoleUser, Contents: []NeutralContent{{Kind: NeutralContentText, Text: "hi"}}}},
		Tools:         []NeutralToolDefinition{{Name: "web_search", Kind: NeutralToolHostedWebSearch}},
		ToolChoice:    &NeutralToolChoice{Mode: NeutralToolChoiceNone},
	}
	for name, build := range map[string]func(*NeutralRequest, *ResolvedExecution, *model.DiagnosticCollector) ([]byte, error){
		"openai_chat": BuildOpenAIChatRequestBody,
		"anthropic":   BuildAnthropicRequestBody,
	} {
		raw, err := build(orphanReq, nil, nil)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		var body jsonwire.Object
		if err := json.Unmarshal(raw, &body); err != nil {
			t.Fatal(err)
		}
		if _, hasChoice := body["tool_choice"]; hasChoice {
			t.Fatalf("%s emitted orphan tool_choice without tools: %s", name, raw)
		}
		if _, hasSearch := body["web_search_options"]; hasSearch {
			t.Fatalf("%s enabled hosted search despite tool_choice=none: %s", name, raw)
		}
	}

	// 2. Responses OfficialOpenAI allowed_tools 必须与 req.Tools 求交集，且 encodeResponsesMessage 跳过残留 system 并将 PrefixItems 置于 content 之前。
	replay := &ResponsesReasoningBundle{
		CallID: "call_1", ToolName: "tool_a", CanonicalArgs: `{"x":1}`,
		PrefixItems: []jsonwire.Object{{"type": jsonwire.Scalar("reasoning"), "encrypted_content": jsonwire.Scalar("enc_1")}},
	}
	respReq := &NeutralRequest{
		TargetModelID:  "gpt-5.4",
		OfficialOpenAI: true,
		Tools: []NeutralToolDefinition{
			{Name: "tool_a", Kind: NeutralToolFunction},
			{Name: "tool_b", Kind: NeutralToolFunction},
		},
		ToolChoice: &NeutralToolChoice{Mode: NeutralToolChoiceRequired, AllowedNames: []string{"tool_a", "undeclared_tool"}},
		Messages: []NeutralMessage{
			{Role: NeutralRoleSystem, Contents: []NeutralContent{{Kind: NeutralContentText, Text: "stray system"}}},
			{Role: NeutralRoleUser, Contents: []NeutralContent{{Kind: NeutralContentText, Text: "go"}}},
			{Role: NeutralRoleAssistant, Contents: []NeutralContent{
				{Kind: NeutralContentText, Text: "calling tool"},
				{Kind: NeutralContentToolCall, ToolCallID: "call_1", ToolName: "tool_a", Arguments: `{"x":1}`, responsesReplay: replay},
			}},
		},
	}
	raw, err := BuildOpenAIResponsesRequestBody(respReq, nil, nil)
	if err != nil {
		t.Fatalf("BuildOpenAIResponsesRequestBody: %v", err)
	}
	var body jsonwire.Object
	if err := json.Unmarshal(raw, &body); err != nil {
		t.Fatal(err)
	}
	tc := body.Object("tool_choice")
	tcTools := tc.Objects("tools")
	if len(tcTools) != 1 || tcTools[0].Text("name") != "tool_a" {
		t.Fatalf("allowed_tools = %+v, want only [tool_a]", tcTools)
	}
	input := body.Objects("input")
	if len(input) != 4 {
		t.Fatalf("expected 4 input items (stray system skipped), got %d: %s", len(input), raw)
	}
	if input[0].Text("role") != "user" ||
		input[1].Text("type") != "reasoning" ||
		input[2].Text("role") != "assistant" ||
		input[3].Text("type") != "function_call" {
		t.Fatalf("unexpected input ordering: %s", raw)
	}
}

func TestAnthropicAndGeminiDecodeAndSafeResponseID(t *testing.T) {
	// 1. Anthropic content_block_start type=text 提取非空初始文本。
	anth := NewAnthropicStreamDecoder()
	chunks, err := anth.Decode([]byte(`{"type":"content_block_start","index":0,"content_block":{"type":"text","text":"initial "}}`))
	if err != nil || len(chunks) != 1 || chunks[0].Kind != NeutralChunkText || chunks[0].Text != "initial " {
		t.Fatalf("Anthropic content_block_start text = %+v, err=%v", chunks, err)
	}

	// 2. Gemini 解码提取 responseId；编码与非流式聚合透传合法 ID、拦截非法 ID。
	gemChunks, err := DecodeGeminiChunk([]byte(`{"responseId":"resp_gem_1","modelVersion":"gemini-2.5-pro","candidates":[{"content":{"parts":[{"text":"ok"}]}}]}`))
	if err != nil || len(gemChunks) < 1 || gemChunks[0].Kind != NeutralChunkMetadata || gemChunks[0].ResponseID != "resp_gem_1" {
		t.Fatalf("DecodeGeminiChunk metadata = %+v, err=%v", gemChunks, err)
	}

	enc := NewGeminiStreamEncoder(false)
	enc.Encode(NeutralChunk{Kind: NeutralChunkMetadata, ResponseID: "bad\nid"})
	enc.Encode(NeutralChunk{Kind: NeutralChunkMetadata, ResponseID: strings.Repeat("a", 257)})
	frames := enc.Finish()
	if strings.Contains(strings.Join(frames, ""), `"responseId"`) {
		t.Fatalf("invalid responseId leaked into Gemini stream: %v", frames)
	}

	badRes, err := EncodeNeutralNonStreamRaw([]NeutralChunk{
		{Kind: NeutralChunkMetadata, ResponseID: "has space"},
		{Kind: NeutralChunkText, Text: "hi"},
	}, DownstreamGemini, false, "m")
	if err != nil || strings.Contains(string(badRes.Payload), `"responseId"`) {
		t.Fatalf("invalid responseId leaked into Gemini non-stream: %s, err=%v", badRes.Payload, err)
	}

	goodRes, err := EncodeNeutralNonStreamRaw([]NeutralChunk{
		{Kind: NeutralChunkMetadata, ResponseID: "resp_safe-123"},
		{Kind: NeutralChunkText, Text: "hi"},
	}, DownstreamGemini, false, "m")
	if err != nil || !strings.Contains(string(goodRes.Payload), `"responseId":"resp_safe-123"`) {
		t.Fatalf("valid responseId missing in Gemini non-stream: %s, err=%v", goodRes.Payload, err)
	}
}

func TestGeminiInlineTextAttachmentDecoding(t *testing.T) {
	// 1. 兼容无 padding / URL-safe / 含空白 base64 与扩展 MIME。
	urlSafeNoPad := base64.RawURLEncoding.EncodeToString([]byte("key: <?>>\n"))
	withSpaces := urlSafeNoPad[:4] + "\n " + urlSafeNoPad[4:]
	part, err := parseGeminiInlineData(jsonwire.Object{
		"mimeType": jsonwire.Scalar("application/x-yaml"),
		"data":     jsonwire.Scalar(withSpaces),
	}, nil, "contents[0].parts[0]")
	if err != nil || part.Kind != NeutralContentText || !strings.Contains(part.Text, "key: <?>>") {
		t.Fatalf("parseGeminiInlineData(yaml/url-safe/no-pad) = %+v, err=%v", part, err)
	}
	for _, mimeType := range []string{
		"application/problem+json", "application/atom+xml", "application/yaml",
		"application/toml", "application/typescript", "application/x-sh",
	} {
		if !isTextInlineMime(mimeType) {
			t.Fatalf("expected %q to be treated as text inline mime", mimeType)
		}
	}

	// 2. 超过 2 MiB 解码上限拒绝。
	oversized := base64.StdEncoding.EncodeToString(make([]byte, maxGeminiTextInlineBytes+1))
	if _, err := parseGeminiInlineData(jsonwire.Object{"mimeType": jsonwire.Scalar("text/plain"), "data": jsonwire.Scalar(oversized)}, nil, "p"); err == nil {
		t.Fatal("expected oversized text inline attachment error")
	}

	// 3. utf16 / utf32 / utf32le / utf32be 字符集别名。
	utf16BE := []byte{0x00, 'A', 0x00, 'B'}
	if got, warn := decodeTextAttachmentBytes(utf16BE, "utf16"); got != "AB" || warn != "" {
		t.Fatalf("utf16 = %q warn=%q", got, warn)
	}
	utf32LE := make([]byte, 8)
	binary.LittleEndian.PutUint32(utf32LE[0:4], 'H')
	binary.LittleEndian.PutUint32(utf32LE[4:8], 'i')
	if got, warn := decodeTextAttachmentBytes(utf32LE, "utf32le"); got != "Hi" || warn != "" {
		t.Fatalf("utf32le = %q warn=%q", got, warn)
	}
	utf32BE := make([]byte, 8)
	binary.BigEndian.PutUint32(utf32BE[0:4], 'O')
	binary.BigEndian.PutUint32(utf32BE[4:8], 'K')
	for _, cs := range []string{"utf32", "utf32be"} {
		if got, warn := decodeTextAttachmentBytes(utf32BE, cs); got != "OK" || warn != "" {
			t.Fatalf("%s = %q warn=%q", cs, got, warn)
		}
	}
}

func TestInboundToolChoiceParsing(t *testing.T) {
	for _, tc := range []struct {
		name     string
		proto    DownstreamProtocol
		body     string
		wantMode NeutralToolChoiceMode
		wantTool string
		wantList []string
	}{
		{"gemini unrestricted", DownstreamGemini, `{"contents":[],"toolConfig":{"functionCallingConfig":{"mode":"ANY"}}}`, NeutralToolChoiceRequired, "", nil},
		{"gemini empty", DownstreamGemini, `{"contents":[],"toolConfig":{"functionCallingConfig":{"mode":"ANY","allowedFunctionNames":[]}}}`, NeutralToolChoiceRequired, "", []string{}},
		{"gemini implicit auto", DownstreamGemini, `{"contents":[],"tool_config":{"function_calling_config":{"allowed_function_names":[" "]}}}`, NeutralToolChoiceAuto, "", []string{}},
		{"chat empty", DownstreamOpenAIChat, `{"messages":[],"tool_choice":{"type":"allowed_tools","allowed_tools":{"mode":"required","tools":[]}}}`, NeutralToolChoiceRequired, "", []string{}},
		{"responses empty", DownstreamOpenAIResponses, `{"input":"hi","tool_choice":{"type":"allowed_tools","tools":[]}}`, NeutralToolChoiceAuto, "", []string{}},
		{"missing name", DownstreamAnthropic, `{"messages":[],"tool_choice":{"type":"tool","name":" "}}`, NeutralToolChoiceTool, "", nil},
		{"chat none", DownstreamOpenAIChat, `{"messages":[{"role":"user","content":"hi"}],"tool_choice":"none"}`, NeutralToolChoiceNone, "", nil},
		{"chat specific", DownstreamOpenAIChat, `{"messages":[{"role":"user","content":"hi"}],"tool_choice":{"type":"function","function":{"name":"lookup"}}}`, NeutralToolChoiceTool, "lookup", nil},
		{"chat allowed_tools", DownstreamOpenAIChat, `{"messages":[{"role":"user","content":"hi"}],"tool_choice":{"type":"allowed_tools","allowed_tools":{"mode":"required","tools":[{"type":"function","function":{"name":"a"}},{"type":"function","function":{"name":"b"}}]}}}`, NeutralToolChoiceRequired, "", []string{"a", "b"}},
		{"responses required", DownstreamOpenAIResponses, `{"input":"hi","tool_choice":"required"}`, NeutralToolChoiceRequired, "", nil},
		{"responses function", DownstreamOpenAIResponses, `{"input":"hi","tool_choice":{"type":"function","name":"search"}}`, NeutralToolChoiceTool, "search", nil},
		{"responses allowed_tools", DownstreamOpenAIResponses, `{"input":"hi","tool_choice":{"type":"allowed_tools","mode":"auto","tools":[{"type":"function","name":"x"}]}}`, NeutralToolChoiceAuto, "", []string{"x"}},
		{"anthropic any", DownstreamAnthropic, `{"messages":[{"role":"user","content":"hi"}],"tool_choice":{"type":"any"}}`, NeutralToolChoiceRequired, "", nil},
		{"anthropic tool", DownstreamAnthropic, `{"messages":[{"role":"user","content":"hi"}],"tool_choice":{"type":"tool","name":"calc"}}`, NeutralToolChoiceTool, "calc", nil},
		{"anthropic none", DownstreamAnthropic, `{"messages":[{"role":"user","content":"hi"}],"tool_choice":{"type":"none"}}`, NeutralToolChoiceNone, "", nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			req, err := ParseInboundRequestWithDiagnostics([]byte(tc.body), false, nil, tc.proto)
			if err != nil {
				t.Fatalf("ParseInboundRequestWithDiagnostics: %v", err)
			}
			if req.ToolChoice == nil || req.ToolChoice.Mode != tc.wantMode || req.ToolChoice.ToolName != tc.wantTool ||
				!reflect.DeepEqual(req.ToolChoice.AllowedNames, tc.wantList) {
				t.Fatalf("ToolChoice = %+v, want mode=%q tool=%q allowed=%v", req.ToolChoice, tc.wantMode, tc.wantTool, tc.wantList)
			}
		})
	}
}

func TestToolChoiceEmptySelection(t *testing.T) {
	tools := []NeutralToolDefinition{{Name: "lookup"}, {Name: "custom", Kind: NeutralToolCustom}}
	for _, tc := range []struct {
		name   string
		tools  []NeutralToolDefinition
		choice NeutralToolChoice
	}{
		{"auto empty", tools, NeutralToolChoice{Mode: NeutralToolChoiceAuto, AllowedNames: []string{}}},
		{"auto disjoint", tools, NeutralToolChoice{Mode: NeutralToolChoiceAuto, AllowedNames: []string{"removed"}}},
		{"required empty", tools, NeutralToolChoice{Mode: NeutralToolChoiceRequired, AllowedNames: []string{}}},
		{"required disjoint", tools, NeutralToolChoice{Mode: NeutralToolChoiceRequired, AllowedNames: []string{"removed"}}},
		{"required without tools", nil, NeutralToolChoice{Mode: NeutralToolChoiceRequired}},
		{"required unsupported", tools, NeutralToolChoice{Mode: NeutralToolChoiceRequired, AllowedNames: []string{"custom"}}},
		{"missing name", tools, NeutralToolChoice{Mode: NeutralToolChoiceTool}},
		{"undeclared", tools, NeutralToolChoice{Mode: NeutralToolChoiceTool, ToolName: "removed"}},
		{"excluded", tools, NeutralToolChoice{Mode: NeutralToolChoiceTool, ToolName: "lookup", AllowedNames: []string{"other"}}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			wantErr := tc.choice.Mode != NeutralToolChoiceAuto
			for _, dst := range []struct {
				protocol, disabled string
				official           bool
			}{
				{model.ProtocolGeminiGenerateContent, `"functionCallingConfig":{"mode":"NONE"}`, false},
				{model.ProtocolOpenAIChatCompletions, `"tool_choice":"none"`, false},
				{model.ProtocolAnthropicMessages, `"tool_choice":{"type":"none"}`, false},
				{model.ProtocolOpenAIResponses, `"tool_choice":"none"`, false},
				{model.ProtocolOpenAIResponses, `"tool_choice":"none"`, true},
			} {
				req := &NeutralRequest{Tools: tc.tools, ToolChoice: &tc.choice, OfficialOpenAI: dst.official}
				raw, err := protocolAdapters[dst.protocol].BuildUpstreamBody(req, nil, nil)
				if (err != nil) != wantErr || (!wantErr && !strings.Contains(string(raw), dst.disabled)) {
					t.Errorf("%s official=%t: body=%s err=%v", dst.protocol, dst.official, raw, err)
				}
			}
			req := &NeutralRequest{Tools: tc.tools, ToolChoice: &tc.choice}
			if err := ValidateToolChoice(req); (err != nil) != wantErr || (!wantErr && req.ToolChoice.Mode != NeutralToolChoiceNone) {
				t.Fatalf("预校验后 choice=%+v err=%v", req.ToolChoice, err)
			}
		})
	}
}

func TestValidateToolChoiceKeepsOnlyCallableNames(t *testing.T) {
	req := &NeutralRequest{
		Tools: []NeutralToolDefinition{{Name: "lookup"}, {Name: "custom", Kind: NeutralToolCustom}},
		ToolChoice: &NeutralToolChoice{
			Mode:         NeutralToolChoiceRequired,
			AllowedNames: []string{"custom", "missing", "lookup", "lookup"},
		},
	}
	if err := ValidateToolChoice(req); err != nil || !reflect.DeepEqual(req.ToolChoice.AllowedNames, []string{"lookup"}) {
		t.Fatalf("预校验后 choice=%+v err=%v", req.ToolChoice, err)
	}
}

func TestGeminiToolChoiceFromChat(t *testing.T) {
	for _, tc := range []struct {
		choice, config string
		filtered       bool
	}{
		{`"none"`, `{"mode":"NONE"}`, false},
		{`"required"`, `{"mode":"ANY"}`, false},
		{`{"type":"function","function":{"name":"lookup"}}`, `{"allowedFunctionNames":["lookup"],"mode":"ANY"}`, true},
		{`{"type":"allowed_tools","allowed_tools":{"mode":"required","tools":[{"name":"lookup"},{"name":"removed"},{"name":"lookup"}]}}`, `{"allowedFunctionNames":["lookup"],"mode":"ANY"}`, true},
		{`{"type":"allowed_tools","allowed_tools":{"mode":"auto","tools":[{"name":"lookup"}]}}`, `{"mode":"AUTO"}`, true},
	} {
		raw := `{"messages":[],"tools":[{"type":"function","function":{"name":"lookup"}},{"type":"function","function":{"name":"other"}}],"tool_choice":` + tc.choice + `}`
		req, err := ParseInboundRequestWithDiagnostics([]byte(raw), false, nil, DownstreamOpenAIChat)
		if err != nil {
			t.Fatal(err)
		}
		req.ExtraBody = jsonwire.Object{"toolConfig": jsonwire.Scalar("override"), "tool_config": jsonwire.Scalar("override")}
		if err := ValidateToolChoice(req); err != nil {
			t.Fatal(err)
		}
		body, err := BuildGeminiRequestBody(req, nil)
		if err != nil {
			t.Fatal(err)
		}
		got := string(body)
		if !strings.Contains(got, `"toolConfig":{"functionCallingConfig":`+tc.config+`}`) || strings.Contains(got, "override") ||
			!strings.Contains(got, `"name":"lookup"`) || strings.Contains(got, `"name":"other"`) == tc.filtered {
			t.Errorf("tool_choice=%s, Gemini=%s", tc.choice, got)
		}
	}
}

func TestAnthropicToolSchemaAndPromptCacheBreakpoints(t *testing.T) {
	// 1. 覆盖 Gemini parameters 大写枚举、缺失顶层 type、以及 parametersJsonSchema 含大写 + $ref。
	inbound := `{
		"model":"claude",
		"request":{
			"systemInstruction":{"parts":[{"text":"sys prompt"}]},
			"contents":[
				{"role":"user","parts":[{"text":"u1"}]},
				{"role":"model","parts":[{"functionCall":{"id":"c1","name":"t_upper","args":{"a":"x"}}}]},
				{"role":"user","parts":[{"functionResponse":{"id":"c1","name":"t_upper","response":{"ok":true}}}]},
				{"role":"model","parts":[{"text":"a2"}]},
				{"role":"user","parts":[{"text":"u3"}]}
			],
			"tools":[{
				"functionDeclarations":[
					{"name":"t_upper","parameters":{"type":"OBJECT","properties":{"a":{"type":"STRING"}}}},
					{"name":"t_no_type","parameters":{"properties":{"b":{"type":"INTEGER"}}}},
					{"name":"t_empty","parameters":{}},
					{"name":"t_raw","parametersJsonSchema":{"type":"OBJECT","properties":{"name":{"$ref":"#/definitions/Nm"}},"definitions":{"Nm":{"type":"STRING"}}}}
				]
			}]
		}
	}`
	req, err := ParseInboundRequestWithDiagnostics([]byte(inbound), false, nil, DownstreamGemini)
	if err != nil {
		t.Fatalf("ParseInboundRequestWithDiagnostics: %v", err)
	}
	req.TargetModelID = "claude-opus"

	// EnablePromptCache=false 时保持字符串 system 且不注入 cache_control（如工具探测/辅助任务）。
	plainRaw, err := BuildAnthropicRequestBody(req, nil, nil)
	if err != nil {
		t.Fatalf("BuildAnthropicRequestBody(plain): %v", err)
	}
	if strings.Contains(string(plainRaw), `"cache_control"`) || !strings.Contains(string(plainRaw), `"system":"sys prompt"`) {
		t.Fatalf("plain Anthropic body unexpectedly injected cache_control: %s", plainRaw)
	}

	// EnablePromptCache=true 时注入最多 4 个断点（tools 末项 + system + 最近 2 条 user 消息）。
	req.EnablePromptCache = true
	cachedRaw, err := BuildAnthropicRequestBody(req, nil, nil)
	if err != nil {
		t.Fatalf("BuildAnthropicRequestBody(cached): %v", err)
	}
	var body jsonwire.Object
	if err := json.Unmarshal(cachedRaw, &body); err != nil {
		t.Fatal(err)
	}
	tools := body.Objects("tools")
	if len(tools) != 4 {
		t.Fatalf("tools len = %d", len(tools))
	}
	// 检查每个工具的 input_schema
	for idx, want := range []struct {
		name  string
		check func(schema jsonwire.Object)
	}{
		{"t_upper", func(s jsonwire.Object) {
			if s.Text("type") != "object" || s.Object("properties").Object("a").Text("type") != "string" {
				t.Errorf("t_upper schema = %+v", s)
			}
		}},
		{"t_no_type", func(s jsonwire.Object) {
			if s.Text("type") != "object" || s.Object("properties").Object("b").Text("type") != "integer" {
				t.Errorf("t_no_type schema = %+v", s)
			}
		}},
		{"t_empty", func(s jsonwire.Object) {
			if s.Text("type") != "object" {
				t.Errorf("t_empty schema = %+v", s)
			}
			if s.Object("properties") == nil {
				t.Errorf("t_empty missing properties: %+v", s)
			}
		}},
		{"t_raw", func(s jsonwire.Object) {
			if s.Text("type") != "object" {
				t.Errorf("t_raw type = %v, want object", s.Text("type"))
			}
			if ref := s.Object("properties").Object("name").Text("$ref"); ref != "#/definitions/Nm" {
				t.Errorf("t_raw lost $ref: %+v", s)
			}
			if defType := s.Object("definitions").Object("Nm").Text("type"); defType != "string" {
				t.Errorf("t_raw definition type = %v, want string", defType)
			}
		}},
	} {
		toolObj := tools[idx]
		if toolObj.Text("name") != want.name {
			t.Fatalf("tools[%d].name = %v, want %s", idx, toolObj.Text("name"), want.name)
		}
		want.check(toolObj.Object("input_schema"))
		_, hasCC := toolObj["cache_control"]
		if (idx == len(tools)-1) != hasCC {
			t.Errorf("tools[%d] cache_control presence = %t", idx, hasCC)
		}
	}

	// 检查总断点数恰好为 4：tools[-1](1) + system[0](1) + messages[2](tool_result,1) + messages[4](u3,1)，messages[0](u1) 不再打断点。
	if gotCount := strings.Count(string(cachedRaw), `"cache_control"`); gotCount != 4 {
		t.Fatalf("cache_control count = %d, want 4: %s", gotCount, cachedRaw)
	}
	msgs := body.Objects("messages")
	u1Block := msgs[0].Objects("content")[0]
	u2Block := msgs[2].Objects("content")[0]
	u3Block := msgs[4].Objects("content")[0]
	if _, has := u1Block["cache_control"]; has {
		t.Fatalf("oldest user message should not carry cache_control: %+v", u1Block)
	}
	if u2Block.Text("type") != "tool_result" || !u2Block.Present("cache_control") || !u3Block.Present("cache_control") {
		t.Fatalf("expected cache_control on last 2 user messages (including tool_result): u2=%+v u3=%+v", u2Block, u3Block)
	}

	// 2. ObservePrefix 在多轮滑动 cache_control 断点时应保持前缀匹配数正确。
	var cache PromptStabilityCache
	opts := PromptStabilityOptions{Enabled: true, CatalogKey: "anthropic", SessionID: "s1"}
	turn1Req := &NeutralRequest{
		TargetModelID:     "claude-opus",
		SystemPrompt:      "sys prompt",
		EnablePromptCache: true,
		Messages:          []NeutralMessage{{Role: NeutralRoleUser, Contents: []NeutralContent{{Kind: NeutralContentText, Text: "u1"}}}},
	}
	turn1Raw, err := BuildAnthropicRequestBody(turn1Req, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	cache.ObservePrefix(turn1Raw, opts).Commit()
	turn2Res := cache.ObservePrefix(cachedRaw, opts)
	if turn2Res.Diagnostics == nil || turn2Res.Diagnostics.SystemChanged || turn2Res.Diagnostics.Matched != 1 {
		t.Fatalf("ObservePrefix misclassified sliding cache_control: %+v", turn2Res.Diagnostics)
	}
}

func TestResponsesReplaySurvivesFrameReuse(t *testing.T) {
	frame := []byte(`{"output":[{"type":"reasoning","id":"r1","encrypted_content":"ciphertext","metadata":{"z":9007199254740993,"b":0,"b":1.00,"a":"\ud800"}}]}`)
	chunks, err := DecodeResponsesResponse(frame)
	if err != nil {
		t.Fatal(err)
	}
	clear(frame)
	for _, chunk := range chunks {
		if chunk.Kind != NeutralChunkReasoningState {
			continue
		}
		if chunk.RawItem.Text("encrypted_content") != "ciphertext" || string(chunk.RawItem["metadata"]) != `{"a":"�","b":1,"z":9007199254740992}` {
			t.Fatalf("corrupted replay %s", chunk.RawItem)
		}
		return
	}
	t.Fatal("missing reasoning state")
}

func TestGeminiFlushToolsKeepsSelectionAndBounds(t *testing.T) {
	enc := NewGeminiStreamEncoder(false)
	for _, pair := range [][2]int{{2, 4}, {0, 4}, {1, 4}, {0, 1}} {
		enc.Encode(NeutralChunk{Kind: NeutralChunkToolCall, Index: pair[0], ToolIndex: pair[1], ToolName: "read"})
	}
	enc.Encode(NeutralChunk{Kind: NeutralChunkCompleted, Index: 1, FinishReason: new("length")})
	if len(enc.flushTools(1, 4)) != 0 || len(enc.flushTools(0, 99)) != 0 {
		t.Fatal("受限或不存在的工具被发送")
	}
	if got := enc.flushTools(-2, 4); len(got) != 2 || !strings.Contains(got[0], `"index":0`) || !strings.Contains(got[1], `"index":2`) {
		t.Fatalf("跨候选选择或排序错误: %v", got)
	}
	if len(enc.flushTools(0, 4)) != 0 || len(enc.flushTools(0, -2)) != 1 || len(enc.flushTools(-1, -1)) != 0 {
		t.Fatal("通配时重复发送或丢失待发工具")
	}
	enc = NewGeminiStreamEncoder(false)
	for i := range maxGeminiPendingTools {
		if len(enc.Encode(NeutralChunk{Kind: NeutralChunkToolCall, ToolIndex: i, ToolName: "read", IsComplete: true})) != 1 {
			t.Fatal("工具未按索引即时发送")
		}
	}
	enc.Encode(NeutralChunk{Kind: NeutralChunkToolCall, ToolIndex: maxGeminiPendingTools, ToolName: "extra"})
	if enc.Failure() == nil || len(enc.Finish()) != 0 {
		t.Fatal("已发工具必须计入条目上限")
	}
}

func TestBuildUpstreamHistoryKeepsOriginalAndBoundaries(t *testing.T) {
	request := func() *NeutralRequest {
		return &NeutralRequest{Messages: []NeutralMessage{
			{Role: NeutralRoleUser, Contents: []NeutralContent{{Kind: NeutralContentText, Text: "start"}}},
			{Role: NeutralRoleAssistant, Contents: []NeutralContent{{Kind: NeutralContentThinking, Text: "private"}}},
			{Role: NeutralRoleUser},
			{Role: NeutralRoleAssistant, Contents: []NeutralContent{{Kind: NeutralContentThinking, Text: "private"}, {Kind: NeutralContentText, Text: "reply"}}},
			{Role: NeutralRoleUser, Contents: []NeutralContent{{Kind: NeutralContentText, Text: "end"}}},
		}, HistoryUpdates: []NeutralHistoryUpdate{{AfterIndex: 2, Text: "first"}, {AfterIndex: 4, Text: "second"}}}
	}
	req := request()
	diag := model.NewDiagnosticCollector()
	body, err := BuildUpstreamBody(model.ProtocolOpenAIChatCompletions, req, nil, diag)
	var decoded struct{ Messages []struct{ Content string } }
	if err != nil || json.Unmarshal(body, &decoded) != nil || len(decoded.Messages) != 5 || !reflect.DeepEqual(req, request()) {
		t.Fatalf("历史构造失败或污染原请求: %v %s", err, body)
	}
	for i, want := range []string{"start", "first", "reply", "second", "end"} {
		if decoded.Messages[i].Content != want {
			t.Fatalf("历史边界错位: %s", body)
		}
	}
	if d := diag.GetAll(); len(d) != 1 || d[0].Code != model.DiagnosticHistoryReasoningStripped {
		t.Fatalf("应只提示一次私有思考裁剪: %v", d)
	}
}

func TestChatFrameDecoderDoesNotLeakPreviousFields(t *testing.T) {
	adapter, _ := LookupProtocolAdapter(model.ProtocolOpenAIChatCompletions)
	frames := adapter.NewFrameDecoder()
	owned := adapter.NewDecoder()
	first := []byte(`{"id":"a","choices":[{"delta":{"content":"one"}}]}`)
	retained, err := owned.Decode(first)
	if err != nil || len(retained) != 2 {
		t.Fatal("缺少首帧")
	}
	for _, data := range [][]byte{first, []byte(`{"choices":[{}, {"delta":{"content":"two"},"finish_reason":"stop"}]}`), []byte(`{"choices":[],"usage":{"total_tokens":1}}`)} {
		want, err := owned.Decode(data)
		got, frameErr := frames.Decode(data)
		if err != nil || frameErr != nil || !reflect.DeepEqual(got, want) {
			t.Fatalf("帧复用改变了解码结果 %v %v", err, frameErr)
		}
	}
	if retained[1].Text != "one" || retained[0].ResponseID != "a" {
		t.Fatal("独立解码结果被后续帧覆盖")
	}
}
