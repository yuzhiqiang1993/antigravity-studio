package session

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

type titleTestToolCall struct {
	Name string            `json:"name"`
	Args map[string]string `json:"args"`
}

type titleTestLine struct {
	StepIndex       int                 `json:"step_index"`
	Type            string              `json:"type"`
	Content         string              `json:"content"`
	TruncatedFields []string            `json:"truncated_fields,omitempty"`
	ToolCalls       []titleTestToolCall `json:"tool_calls,omitempty"`
}

func mustTitleJSONLine(t *testing.T, line titleTestLine) string {
	t.Helper()
	raw, err := json.Marshal(line)
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

func TestExtractTitleContextPreservesOrderUnwrapsToolsAndFiltersChatter(t *testing.T) {
	dir := t.TempDir()
	transcript := filepath.Join(dir, "transcript.jsonl")
	transcriptFull := filepath.Join(dir, "transcript_full.jsonl")

	// 构造真实 Antigravity 转录形态：
	// - 第 0 步为较长的截断输入（需要原地还原，不得跳到末尾覆盖后续诉求）；
	// - 中间夹杂过程短语（1、push、/git-commit-helper、提交并 push）；
	// - 工具参数采用二次 JSON 编码的 Path / CommandLine / steps。
	lines := []string{
		mustTitleJSONLine(t, titleTestLine{
			StepIndex:       0,
			Type:            "USER_INPUT",
			Content:         "<USER_REQUEST>\n实现提示词优化的自定义模板...",
			TruncatedFields: []string{"content"},
		}),
		mustTitleJSONLine(t, titleTestLine{
			StepIndex: 1,
			Type:      "PLANNER_RESPONSE",
			Content:   "已完成后端提示词模板与预设白名单设计，支持默认提示词回落及优先级覆盖。",
			ToolCalls: []titleTestToolCall{
				{Name: "edit_file", Args: map[string]string{"Path": `"/repo/pkg/auxiliary/prompt_optimizer_prompt.go"`}},
				{Name: "edit_file", Args: map[string]string{"Path": `"/repo/pkg/auxiliary/prompt_optimizer_prompt.go"`}},
				{Name: "read_file", Args: map[string]string{"Path": `"/repo/README.md"`}},
				{Name: "update_steps", Args: map[string]string{"steps": `[{"status":"done","title":"统一前后端预设模板白名单"},{"status":"in_progress","title":"实现 Alt+P 跨平台快捷键"}]`}},
				{Name: "run_command", Args: map[string]string{"CommandLine": `"cd /repo && git commit -m \"feat(optimize): 支持自定义优化模板与预设芯片\""`}},
			},
		}),
		mustTitleJSONLine(t, titleTestLine{
			StepIndex: 2,
			Type:      "USER_INPUT",
			Content:   "<USER_REQUEST>\n再加一个跨平台自定义快捷键，默认用 Alt+P\n</USER_REQUEST>\n<ADDITIONAL_METADATA>\nThe current local time is: 2026-12-24\n</ADDITIONAL_METADATA>",
		}),
		mustTitleJSONLine(t, titleTestLine{
			StepIndex: 3,
			Type:      "USER_INPUT",
			Content:   "<USER_REQUEST>\n/git-commit-helper \n</USER_REQUEST>",
		}),
		mustTitleJSONLine(t, titleTestLine{
			StepIndex: 4,
			Type:      "USER_INPUT",
			Content:   "<USER_REQUEST>\n1\n</USER_REQUEST>",
		}),
		mustTitleJSONLine(t, titleTestLine{
			StepIndex: 5,
			Type:      "USER_INPUT",
			Content:   "<USER_REQUEST>\n提交并 push\n</USER_REQUEST>",
		}),
	}
	fullLines := []string{
		mustTitleJSONLine(t, titleTestLine{
			StepIndex: 0,
			Type:      "USER_INPUT",
			Content:   "<USER_REQUEST>\n实现提示词优化的自定义模板与场景预设芯片，并支持默认提示词回落\n</USER_REQUEST>",
		}),
	}
	if err := os.WriteFile(transcript, []byte(strings.Join(lines, "\n")+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(transcriptFull, []byte(strings.Join(fullLines, "\n")+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	got := ExtractTitleContext(TitleContextOptions{
		Ctx:                context.Background(),
		TranscriptPath:     transcript,
		TranscriptFullPath: transcriptFull,
		WorkspaceName:      "antigravity-studio",
		IsZh:               true,
	})

	// 1. 截断的第 0 步应被原地还原并排在第 2 步之前
	posFirst := strings.Index(got, "实现提示词优化的自定义模板与场景预设芯片")
	posSecond := strings.Index(got, "默认用 Alt+P")
	if posFirst < 0 || posSecond < 0 || posFirst >= posSecond {
		t.Fatalf("expected restored step 0 before step 2, got:\n%s", got)
	}

	// 2. 纯过程短语应被过滤，不挤占上下文
	for _, noise := range []string{"提交并 push", "/git-commit-helper", "The current local time is"} {
		if strings.Contains(got, noise) {
			t.Fatalf("unexpected procedural noise %q in context:\n%s", noise, got)
		}
	}

	// 3. 二次 JSON 编码的改动文件、Git 提交与任务阶段应成功解码并进入辅助证据
	for _, want := range []string{
		"feat(optimize): 支持自定义优化模板与预设芯片",
		"prompt_optimizer_prompt.go",
		"统一前后端预设模板白名单",
		"实现 Alt+P 跨平台快捷键",
		"已完成后端提示词模板与预设白名单设计",
	} {
		if !strings.Contains(got, want) {
			t.Fatalf("missing extracted evidence %q in context:\n%s", want, got)
		}
	}
	if strings.Contains(got, `prompt_optimizer_prompt.go"`) {
		t.Fatalf("double-encoded trailing quote leaked into filename:\n%s", got)
	}
}

func TestExtractTitleContextKeepsOpeningRequestOnLongSession(t *testing.T) {
	dir := t.TempDir()
	transcript := filepath.Join(dir, "transcript.jsonl")

	var lines []string
	lines = append(lines, mustTitleJSONLine(t, titleTestLine{
		StepIndex: 0,
		Type:      "USER_INPUT",
		Content:   "<USER_REQUEST>\n重构主题广场的排序策略与创作者贡献墙，并接入互动宠物协议\n</USER_REQUEST>",
	}))
	for i := 1; i <= 25; i++ {
		lines = append(lines, mustTitleJSONLine(t, titleTestLine{
			StepIndex: i,
			Type:      "USER_INPUT",
			Content:   "<USER_REQUEST>\n第 " + string(rune('A'+i%26)) + " 轮" + strings.Repeat("细节打磨说明", 25) + " 调整边距和间距\n</USER_REQUEST>",
		}))
	}
	lines = append(lines, mustTitleJSONLine(t, titleTestLine{
		StepIndex: 26,
		Type:      "USER_INPUT",
		Content:   "<USER_REQUEST>\n重新设计创作者榜横条与完整榜单弹窗\n</USER_REQUEST>",
	}))
	if err := os.WriteFile(transcript, []byte(strings.Join(lines, "\n")+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	got := ExtractTitleContext(TitleContextOptions{
		Ctx:            context.Background(),
		TranscriptPath: transcript,
		WorkspaceName:  "antigravity-studio",
		IsZh:           true,
	})
	if !strings.Contains(got, "【初始核心诉求（会话开端）】") || !strings.Contains(got, "重构主题广场的排序策略与创作者贡献墙") {
		t.Fatalf("expected long session to retain opening core request, got:\n%s", got)
	}
	if !strings.Contains(got, "重新设计创作者榜横条与完整榜单弹窗") {
		t.Fatalf("expected long session to retain latest request, got:\n%s", got)
	}
}
