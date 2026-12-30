package control

import (
	"bytes"
	"context"
	"encoding/json"
	"slices"
	"strings"
	"testing"
)

func TestMCPToolFilterProfilesDomainsAndSize(t *testing.T) {
	all := mcpToolDefinitions()
	if len(all) == 0 {
		t.Fatal("expected non-empty MCP tool definitions")
	}

	// 每个注册工具都必须归类到已知工具域
	for _, tool := range all {
		d := mcpToolDomain(tool.Name)
		if !slices.Contains(validMCPDomains, d) {
			t.Fatalf("tool %q mapped to invalid domain %q", tool.Name, d)
		}
	}

	fullTools := filteredMCPToolDefinitions(defaultMCPToolFilter())
	if len(fullTools) != len(all) {
		t.Fatalf("full profile returned %d tools, want %d", len(fullTools), len(all))
	}

	coreFilter, err := parseMCPFilterFromEnvAndFlags("core", "", "")
	if err != nil {
		t.Fatal(err)
	}
	coreTools := filteredMCPToolDefinitions(coreFilter)
	if len(coreTools) == 0 || len(coreTools) >= len(all)/3 {
		t.Fatalf("core profile expected compact subset, got %d / %d", len(coreTools), len(all))
	}
	fullBytes, _ := json.Marshal(fullTools)
	coreBytes, _ := json.Marshal(coreTools)
	if len(coreBytes)*4 >= len(fullBytes) {
		t.Fatalf("expected core tools/list JSON to shrink by >75%%: core=%dB full=%dB", len(coreBytes), len(fullBytes))
	}
	for _, tool := range coreTools {
		if tool.Name == "studio_theme_save" || tool.Name == "studio_browser_open" || tool.Name == "studio_sync" {
			t.Fatalf("core profile should not expose heavy optional tool %q", tool.Name)
		}
	}

	stdFilter, err := parseMCPFilterFromEnvAndFlags("standard", "", "")
	if err != nil {
		t.Fatal(err)
	}
	for _, tool := range filteredMCPToolDefinitions(stdFilter) {
		d := mcpToolDomain(tool.Name)
		if d == "browser" || d == "theme" || d == "sync" {
			t.Fatalf("standard profile should exclude %q tool %q", d, tool.Name)
		}
	}

	// 按域白名单 + 排除过滤 + 环境变量回退
	t.Setenv("STUDIO_MCP_DOMAINS", "core,network,theme")
	t.Setenv("STUDIO_MCP_EXCLUDE_DOMAINS", "theme")
	envFilter, err := parseMCPFilterFromEnvAndFlags("", "", "")
	if err != nil {
		t.Fatal(err)
	}
	envTools := filteredMCPToolDefinitions(envFilter)
	if len(envTools) == 0 {
		t.Fatal("expected non-empty filtered tools for core,network")
	}
	for _, tool := range envTools {
		d := mcpToolDomain(tool.Name)
		if d != "core" && d != "network" {
			t.Fatalf("unexpected domain %q for tool %q", d, tool.Name)
		}
	}

	if _, err := parseMCPFilterFromEnvAndFlags("unknown", "", ""); err == nil {
		t.Fatal("expected error for unknown profile")
	}
	if _, err := parseMCPFilterFromEnvAndFlags("", "not_a_domain", ""); err == nil {
		t.Fatal("expected error for unknown domain")
	}
}

func TestServeMCPStdioWithFilterRejectsDisabledTool(t *testing.T) {
	filter, err := parseMCPFilterFromEnvAndFlags("core", "", "")
	if err != nil {
		t.Fatal(err)
	}
	reqLines := strings.Join([]string{
		`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{}}`,
		`{"jsonrpc":"2.0","id":2,"method":"tools/list","params":{}}`,
		`{"jsonrpc":"2.0","id":3,"method":"tools/call","params":{"name":"studio_theme_list","arguments":{}}}`,
	}, "\n") + "\n"

	var out bytes.Buffer
	if err := ServeMCPStdioWithFilter(context.Background(), NewClient(WithAutoStart(false)), strings.NewReader(reqLines), &out, filter); err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimSpace(out.String()), "\n")
	if len(lines) != 3 {
		t.Fatalf("expected 3 JSON-RPC responses, got %d: %s", len(lines), out.String())
	}

	var initResp, listResp, callResp jsonRPCResponse
	if err := json.Unmarshal([]byte(lines[0]), &initResp); err != nil || initResp.Result == nil || len(initResp.Result.Instructions) >= len(mcpFullInstructions)/2 {
		t.Fatalf("core profile should emit compact instructions: %s", lines[0])
	}
	if err := json.Unmarshal([]byte(lines[1]), &listResp); err != nil || listResp.Result == nil || len(listResp.Result.Tools) != len(mcpCoreProfileTools) {
		t.Fatalf("unexpected tools/list count: %s", lines[1])
	}
	if err := json.Unmarshal([]byte(lines[2]), &callResp); err != nil || callResp.Error == nil || !strings.Contains(callResp.Error.Message, "disabled by MCP filter") {
		t.Fatalf("expected disabled tool call to be rejected, got: %s", lines[2])
	}
}
