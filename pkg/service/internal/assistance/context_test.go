package assistance

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

func TestBuildOptimizeContextDisabledAndGracefulFallback(t *testing.T) {
	defaultCfg := model.ComposerHUDConfig{}
	if !defaultCfg.IncludeOptimizeWorkspace() || defaultCfg.IncludeOptimizeRules() || !defaultCfg.IncludeOptimizeHistory() {
		t.Fatalf("unexpected default context flags: ws=%v rules=%v hist=%v",
			defaultCfg.IncludeOptimizeWorkspace(), defaultCfg.IncludeOptimizeRules(), defaultCfg.IncludeOptimizeHistory())
	}
	svc := &Service{}
	allOff := model.ComposerHUDConfig{
		OptimizeDisableWorkspace: true,
		OptimizeIncludeRules:     false,
		OptimizeDisableHistory:   true,
	}
	if got := svc.buildOptimizeContext(context.Background(), allOff, "conv-1", "zh-CN"); got != "" {
		t.Fatalf("expected empty context when all toggles off, got %q", got)
	}
	// 无会话或无 Sessions 依赖时默认开启也应静默降级为空串
	got := svc.buildOptimizeContext(context.Background(), model.ComposerHUDConfig{
		OptimizeIncludeRules: true,
	}, "", "zh-CN")
	if got != "" {
		t.Fatalf("expected graceful empty fallback without conversation, got %q", got)
	}
}

func TestCollectWorkspaceLightAndRulesContextWithRedaction(t *testing.T) {
	dir := t.TempDir()
	for name, body := range map[string]string{
		"go.mod":         "module example.com/demo\n",
		"package.json":   `{"name":"demo","type":"module","dependencies":{"react":"^19.0.0"},"devDependencies":{"typescript":"^5.8.0","vite":"^8.0.0"},"scripts":{"build":"vite build","test":"bun test"}}`,
		".env":           "API_KEY=sk-should-never-appear-1234567890",
		"secret.pem":     "PRIVATE KEY",
		"AGENTS.md":      "# Rules\nUse Go.\nAuthorization: Bearer super_secret_token_value_123\napi_key=my_real_secret_key_99\n",
		"CLAUDE.md":      strings.Repeat("规则条款。", 600),
		"changed_中文.txt": "v1\n",
	} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o644); err != nil {
			t.Fatalf("write %s: %v", name, err)
		}
	}
	if err := os.MkdirAll(filepath.Join(dir, "pkg"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(dir, "node_modules"), 0o755); err != nil {
		t.Fatal(err)
	}
	if runtime.GOOS != "windows" {
		outside := filepath.Join(t.TempDir(), "escape.md")
		_ = os.WriteFile(outside, []byte("OUTSIDE_SECRET_CONTENT"), 0o644)
		_ = os.Symlink(outside, filepath.Join(dir, "GEMINI.md"))
	}

	// 初始化最小 git 仓库验证分支名和中文变更文件名提取
	if _, err := exec.LookPath("git"); err == nil {
		runGit := func(args ...string) {
			cmd := exec.Command("git", append([]string{"-C", dir}, args...)...)
			cmd.Env = append(os.Environ(),
				"GIT_AUTHOR_NAME=test",
				"GIT_AUTHOR_EMAIL=test@example.com",
				"GIT_COMMITTER_NAME=test",
				"GIT_COMMITTER_EMAIL=test@example.com",
			)
			if out, err := cmd.CombinedOutput(); err != nil {
				t.Fatalf("git %v failed: %v (%s)", args, err, string(out))
			}
		}
		runGit("init", "-b", "feat/prompt-opt")
		runGit("add", "go.mod", "changed_中文.txt")
		runGit("commit", "-m", "init")
		if err := os.WriteFile(filepath.Join(dir, "changed_中文.txt"), []byte("v2\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	ws := collectWorkspaceLightContext(context.Background(), dir, "zh-CN")
	for _, want := range []string{"【工作区概况】", "Go", "Node.js", "react", "vite", "scripts: build, test", "pkg/"} {
		if !strings.Contains(ws, want) {
			t.Fatalf("workspace context missing %q:\n%s", want, ws)
		}
	}
	for _, forbid := range []string{".env", "secret.pem", "node_modules"} {
		if strings.Contains(ws, forbid) {
			t.Fatalf("workspace context must exclude %q:\n%s", forbid, ws)
		}
	}
	if _, err := exec.LookPath("git"); err == nil {
		if !strings.Contains(ws, "feat/prompt-opt") || !strings.Contains(ws, "changed_中文.txt") {
			t.Fatalf("expected git branch and utf-8 changed file in workspace context:\n%s", ws)
		}
	}

	rules := collectWorkspaceRulesContext(dir, "zh-CN")
	if !strings.Contains(rules, "AGENTS.md") || !strings.Contains(rules, "[REDACTED]") {
		t.Fatalf("expected rules excerpt with redacted credentials, got:\n%s", rules)
	}
	for _, secret := range []string{"super_secret_token_value_123", "my_real_secret_key_99", "OUTSIDE_SECRET_CONTENT"} {
		if strings.Contains(rules, secret) {
			t.Fatalf("rules context leaked sensitive text %q:\n%s", secret, rules)
		}
	}
	if utf8.RuneCountInString(rules) > optimizeRulesBudgetRunes+2 {
		t.Fatalf("rules context exceeded budget: %d", utf8.RuneCountInString(rules))
	}

	// 未填自定义指令且未选场景预设时，自动回落到通用默认提示词；自定义指令优先级高于默认提示词（不混入默认文本）
	if gotDefaultZh := model.MergePromptOptimizeInstructions("", nil, true); gotDefaultZh != model.DefaultPromptOptimizeInstructionZh {
		t.Fatalf("expected default zh instruction, got %q", gotDefaultZh)
	}
	if gotDefaultEn := model.MergePromptOptimizeInstructions("   ", []string{"invalid_only"}, false); gotDefaultEn != model.DefaultPromptOptimizeInstructionEn {
		t.Fatalf("expected default en instruction, got %q", gotDefaultEn)
	}
	if gotCustom := model.MergePromptOptimizeInstructions("仅输出英文分点需求", nil, true); gotCustom != "仅输出英文分点需求" || strings.Contains(gotCustom, "删掉废话") {
		t.Fatalf("custom prompt must override default without mixing default text, got %q", gotCustom)
	}

	// 白名单预设合并：过滤非法 ID 并去重
	merged := model.MergePromptOptimizeInstructions(
		"查报错或修 Bug 时，先找真正原因再做最小改动，别靠兜底把错吞掉，最后写清楚怎么复现和验证。",
		[]string{"bugfix", "injected_evil_prompt", "minimal", "minimal"},
		true,
	)
	if strings.Contains(merged, "injected_evil_prompt") || strings.Count(merged, "先找真正原因") != 1 || !strings.Contains(merged, "越短越好") {
		t.Fatalf("unexpected merged preset instructions: %q", merged)
	}
}
