package service

import (
	"os"
	"path/filepath"
	"sort"
	"testing"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
)

// ──────────────────────────────────────────────
// 会话目录构建测试（三端扫描 / 子代理 / 墓碑 / 幽灵行 / 来源判定）
// ──────────────────────────────────────────────

func pbVarintBytes(value uint64) []byte {
	var out []byte
	for value > 0x7F {
		out = append(out, byte(value&0x7F)|0x80)
		value >>= 7
	}
	return append(out, byte(value))
}

func pbLengthDelimited(field int, data []byte) []byte {
	out := pbVarintBytes(uint64(field)<<3 | 2)
	out = append(out, pbVarintBytes(uint64(len(data)))...)
	return append(out, data...)
}

func pbString(field int, value string) []byte {
	return pbLengthDelimited(field, []byte(value))
}

func pbVarintField(field int, value uint64) []byte {
	out := pbVarintBytes(uint64(field) << 3)
	return append(out, pbVarintBytes(value)...)
}

func writeAgyHubIndex(t *testing.T, rootDir string, entries []struct {
	ID         string
	Title      string
	StepCount  uint64
	IsSubagent bool
}) {
	t.Helper()
	var body []byte
	for _, entry := range entries {
		var summary []byte
		summary = append(summary, pbString(1, entry.Title)...)
		summary = append(summary, pbVarintField(2, entry.StepCount)...)
		if entry.IsSubagent {
			summary = append(summary, pbVarintField(23, 1)...)
		}
		var item []byte
		item = append(item, pbString(1, entry.ID)...)
		item = append(item, pbLengthDelimited(2, summary)...)
		body = append(body, pbLengthDelimited(1, item)...)
	}
	if err := os.WriteFile(filepath.Join(rootDir, "agyhub_summaries_proto.pb"), body, 0o644); err != nil {
		t.Fatal(err)
	}
}

func writeFileAt(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func writeTranscript(t *testing.T, rootDir, sessionID string, userInputs int, extra string) {
	t.Helper()
	content := ""
	for i := 0; i < userInputs; i++ {
		content += `{"type":"USER_INPUT","content":"第` + string(rune('A'+i)) + `次提问"}` + "\n"
	}
	content += extra
	writeFileAt(t, filepath.Join(rootDir, "brain", sessionID, ".system_generated", "logs", "transcript.jsonl"), content)
}

func newSessionCatalogTestService(t *testing.T) (*StudioService, string) {
	t.Helper()
	svc, _, cleanup := setupTestStudioService(t)
	t.Cleanup(cleanup)

	base := t.TempDir()
	appDir := filepath.Join(base, "antigravity")
	ideDir := filepath.Join(base, "antigravity-ide")
	cliDir := filepath.Join(base, "antigravity-cli")
	for _, dir := range []string{appDir, ideDir, cliDir} {
		if err := os.MkdirAll(filepath.Join(dir, "conversations"), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	svc.sessionRootsOverride = []sessionRoot{
		{sourceType: model.SessionSourceStandaloneApp, rootDir: appDir},
		{sourceType: model.SessionSourceIDE, rootDir: ideDir},
		{sourceType: model.SessionSourceCLI, rootDir: cliDir},
	}
	return svc, base
}

func TestBuildSessionCatalogAppliesCMPFilters(t *testing.T) {
	svc, base := newSessionCatalogTestService(t)
	appDir := filepath.Join(base, "antigravity")
	ideDir := filepath.Join(base, "antigravity-ide")
	cliDir := filepath.Join(base, "antigravity-cli")

	ids := map[string]string{
		"main":       "11111111-1111-1111-1111-111111111111",
		"subFile":    "22222222-2222-2222-2222-222222222222",
		"subMeta":    "33333333-3333-3333-3333-333333333333",
		"deleted":    "44444444-4444-4444-4444-444444444444",
		"ghost":      "55555555-5555-5555-5555-555555555555",
		"indexOnly":  "66666666-6666-6666-6666-666666666666",
		"vscode":     "77777777-7777-7777-7777-777777777777",
		"cursor":     "88888888-8888-8888-8888-888888888888",
		"ideSession": "99999999-9999-9999-9999-999999999999",
		"markerSub":  "cccccccc-cccc-cccc-cccc-cccccccccccc",
		"cliEmpty":   "aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaaa",
		"cliTask":    "bbbbbbbb-bbbb-bbbb-bbbb-bbbbbbbbbbbb",
		"shell":      "eeeeeeee-eeee-eeee-eeee-eeeeeeeeeeee",
	}

	// 1. App 根目录：正常主会话（物理库 + 转录 + 两次用户输入）
	writeFileAt(t, filepath.Join(appDir, "conversations", ids["main"]+".db"), "")
	writeTranscript(t, appDir, ids["main"], 2, "")

	// 2. 子代理：subagents 元数据 + 转录子代理特征 + custom-meta 显式标记
	writeFileAt(t, filepath.Join(appDir, "conversations", ids["subFile"]+".db"), "")
	writeFileAt(t, filepath.Join(appDir, "brain", ids["main"], ".system_generated", "subagents", ids["subFile"]+".json"), "{}")

	writeFileAt(t, filepath.Join(appDir, "conversations", ids["subMeta"]+".db"), "")
	writeFileAt(t, filepath.Join(appDir, "brain", ids["subMeta"], "custom-meta.json"), `{"isSubagent":true}`)

	// 3. 子代理：转录首行特征（即使没有 subagents 元数据也要剔除）
	writeFileAt(t, filepath.Join(appDir, "conversations", ids["markerSub"]+".db"), "")
	writeFileAt(t, filepath.Join(appDir, "brain", ids["markerSub"], ".system_generated", "logs", "transcript.jsonl"),
		"You are an agent\nreply to your parent\n")

	// 4. 已删除墓碑
	writeFileAt(t, filepath.Join(appDir, "conversations", ids["deleted"]+".db"), "")
	writeFileAt(t, filepath.Join(appDir, ".trash", "deleted_sessions.txt"), ids["deleted"]+"\n")

	// 4. App 索引：ghost（无任何物理落盘）、indexOnly（仅索引 + brain 目录）、vscode/cursor 指纹
	writeAgyHubIndex(t, appDir, []struct {
		ID         string
		Title      string
		StepCount  uint64
		IsSubagent bool
	}{
		{ID: ids["ghost"], Title: "幽灵会话", StepCount: 3},
		{ID: ids["indexOnly"], Title: "索引会话", StepCount: 9},
		{ID: ids["vscode"], Title: "VS Code 会话", StepCount: 5},
		{ID: ids["cursor"], Title: "Cursor 会话", StepCount: 4},
	})
	if err := os.MkdirAll(filepath.Join(appDir, "brain", ids["indexOnly"]), 0o755); err != nil {
		t.Fatal(err)
	}

	writeFileAt(t, filepath.Join(appDir, "conversations", ids["vscode"]+".db"), "")
	writeFileAt(t, filepath.Join(appDir, "brain", ids["vscode"], "custom-meta.json"), `{"hostClient":"VSCODE","hostDetail":"VS Code"}`)

	writeFileAt(t, filepath.Join(appDir, "conversations", ids["cursor"]+".db"), "")
	writeFileAt(t, filepath.Join(appDir, "brain", ids["cursor"], "custom-meta.json"), `{"hostClient":"vscode","hostDetail":"Cursor"}`)

	// 5. IDE 根目录独立会话
	writeFileAt(t, filepath.Join(ideDir, "conversations", ids["ideSession"]+".db"), "")

	// 6. 空壳会话：只有会话库、无转录无索引（IDE 建了会话但从未发消息）
	shellPath := filepath.Join(appDir, "conversations", ids["shell"]+".db")
	writeFileAt(t, shellPath, "")
	shellMtime := time.Date(2026, 10, 18, 17, 38, 0, 0, time.Local)
	if err := os.Chtimes(shellPath, shellMtime, shellMtime); err != nil {
		t.Fatal(err)
	}

	// 7. CLI 根目录：一条空会话（无转录 → 0 步）与一条真实会话
	writeFileAt(t, filepath.Join(cliDir, "conversations", ids["cliEmpty"]+".db"), "")
	writeFileAt(t, filepath.Join(cliDir, "conversations", ids["cliTask"]+".db"), "")
	writeTranscript(t, cliDir, ids["cliTask"], 2, "")
	historyLines := `{"conversationId":"` + ids["cliEmpty"] + `","display":"空会话","timestamp":1700000000000}` + "\n" +
		`{"conversationId":"` + ids["cliTask"] + `","display":"真实 CLI 会话","timestamp":1700000001000}` + "\n"
	writeFileAt(t, filepath.Join(cliDir, "history.jsonl"), historyLines)

	// 默认口径（对齐 CMP）：只有 subagents 元数据、pb 未置 Field 23 的子会话会被 CMP 漏出，
	// Go 侧默认保持一致；开启严格模式后应一并剔除。
	byID := buildCatalogByID(t, svc, false)
	expectedParity := []string{
		ids["main"], ids["subFile"], ids["indexOnly"], ids["vscode"], ids["cursor"], ids["ideSession"], ids["cliTask"], ids["shell"],
	}
	if len(byID) != len(expectedParity) {
		t.Fatalf("catalog size = %d, want %d; got %v", len(byID), len(expectedParity), sortedKeys(byID))
	}
	for _, id := range expectedParity {
		if _, ok := byID[id]; !ok {
			t.Fatalf("missing expected session %s", id)
		}
	}
	for _, id := range []string{ids["subMeta"], ids["markerSub"], ids["deleted"], ids["ghost"], ids["cliEmpty"]} {
		if _, ok := byID[id]; ok {
			t.Fatalf("session %s should be filtered out", id)
		}
	}

	// 严格模式：连「仅 subagents 元数据标记」的子会话一起剔除。
	strictByID := buildCatalogByID(t, svc, true)
	if _, ok := strictByID[ids["subFile"]]; ok {
		t.Fatal("strict mode should drop metadata-only subagent")
	}
	if len(strictByID) != len(expectedParity)-1 {
		t.Fatalf("strict catalog size = %d, want %d", len(strictByID), len(expectedParity)-1)
	}

	// 来源分类：App 根目录默认 Antigravity 2.0，VS Code 指纹覆盖为 VSCODE
	if got := byID[ids["main"]].SourceType; got != model.SessionSourceStandaloneApp {
		t.Errorf("main sourceType = %q, want standalone_app", got)
	}
	if got := byID[ids["main"]].ClientSourceName; got != "Antigravity 2.0" {
		t.Errorf("main hostDetail = %q, want Antigravity 2.0", got)
	}
	if got := byID[ids["vscode"]].SourceType; got != model.SessionSourceVSCode {
		t.Errorf("vscode session sourceType = %q, want vscode", got)
	}
	if got := byID[ids["cursor"]].HostDetail; got == nil || *got != "Cursor" {
		t.Errorf("cursor hostDetail = %v, want Cursor", got)
	}
	if got := byID[ids["ideSession"]].SourceType; got != model.SessionSourceIDE {
		t.Errorf("ide session sourceType = %q, want ide", got)
	}
	if got := byID[ids["cliTask"]].SourceType; got != model.SessionSourceCLI {
		t.Errorf("cli session sourceType = %q, want cli", got)
	}

	// 索引 + brain 目录（无物理库）保留，并标记为异常
	indexOnly := byID[ids["indexOnly"]]
	if !indexOnly.IsAbnormal {
		t.Error("index-only session should be abnormal")
	}
	if indexOnly.Title != "索引会话" || indexOnly.StepCount != 9 {
		t.Errorf("index-only session title/steps = %q/%d", indexOnly.Title, indexOnly.StepCount)
	}

	// 空壳会话：时间回退到会话库文件 mtime，标题走 CMP 默认文案，绝不伪造“刚刚”
	shell := byID[ids["shell"]]
	if shell.UpdatedAtEpochMillis != shellMtime.UnixMilli() {
		t.Errorf("shell updatedAt = %d, want db mtime %d", shell.UpdatedAtEpochMillis, shellMtime.UnixMilli())
	}
	if want := "会话 " + ids["shell"][:8]; shell.Title != want {
		t.Errorf("shell title = %q, want %q", shell.Title, want)
	}
	if shell.IsAbnormal {
		t.Error("shell has a physical db, so it should not be abnormal")
	}

	// 无索引会话的步数取转录统计
	if got := byID[ids["main"]].StepCount; got != 2 {
		t.Errorf("main stepCount = %d, want 2", got)
	}
	if got := byID[ids["cliTask"]].StepCount; got != 2 {
		t.Errorf("cli stepCount = %d, want 2", got)
	}
}

// buildCatalogByID 按指定子代理口径构建目录，并恢复全局开关。
func buildCatalogByID(t *testing.T, svc *StudioService, strictSubagent bool) map[string]model.SessionItem {
	t.Helper()
	previous := sessionStrictSubagentFilter
	sessionStrictSubagentFilter = strictSubagent
	t.Cleanup(func() { sessionStrictSubagentFilter = previous })

	items := svc.buildSessionCatalog()
	byID := make(map[string]model.SessionItem, len(items))
	for _, item := range items {
		byID[item.ID] = item
	}
	return byID
}

func sortedKeys(items map[string]model.SessionItem) []string {
	keys := make([]string, 0, len(items))
	for key := range items {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	return keys
}
