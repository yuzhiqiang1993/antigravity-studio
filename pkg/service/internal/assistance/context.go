package assistance

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/network"
)

const (
	optimizeContextTimeout       = 1800 * time.Millisecond
	optimizeContextGitTimeout    = 900 * time.Millisecond
	optimizeWorkspaceBudgetRunes = 1300
	optimizeRulesBudgetRunes     = 1600
	optimizeHistoryBudgetRunes   = 1600
	optimizeTotalContextRunes    = 4400
	optimizeRuleFileMaxReadBytes = 24 * 1024
	optimizeMaxTopEntries        = 18
	optimizeMaxGitChangedFiles   = 14
	optimizeMaxRuleFiles         = 2
)

var (
	optimizeStackMarkers = []struct {
		file  string
		label string
	}{
		{"go.mod", "Go"},
		{"tsconfig.json", "TypeScript"},
		{"pyproject.toml", "Python"},
		{"requirements.txt", "Python"},
		{"Cargo.toml", "Rust"},
		{"pom.xml", "Java/Maven"},
		{"build.gradle", "Gradle"},
		{"build.gradle.kts", "Gradle/Kotlin"},
		{"CMakeLists.txt", "C/C++ (CMake)"},
		{"Package.swift", "Swift"},
		{"pubspec.yaml", "Dart/Flutter"},
		{"composer.json", "PHP"},
		{"Gemfile", "Ruby"},
		{"Dockerfile", "Docker"},
	}
	optimizeNotableJSDeps = []string{
		"typescript", "react", "next", "vue", "nuxt", "svelte", "astro",
		"vite", "tailwindcss", "electron", "express", "fastify", "hono",
		"vitest", "jest", "playwright",
	}
	optimizeRuleCandidates = []string{
		"AGENTS.md",
		"CLAUDE.md",
		"GEMINI.md",
		".cursorrules",
		filepath.Join(".github", "copilot-instructions.md"),
	}
	optimizeSkipTopEntries = map[string]bool{
		".git": true, "node_modules": true, "dist": true, "build": true,
		"target": true, "vendor": true, ".venv": true, "venv": true,
		"__pycache__": true, ".idea": true, ".vscode": true, ".next": true,
		".nuxt": true, ".turbo": true, "coverage": true, ".cache": true,
	}
	redactBearerRe    = regexp.MustCompile(`(?i)\b(Bearer\s+)[A-Za-z0-9._~+/=-]{12,}`)
	redactKnownKeyRe  = regexp.MustCompile(`\b(?:sk-[A-Za-z0-9_-]{16,}|gh[pousr]_[A-Za-z0-9]{16,}|github_pat_[A-Za-z0-9_]{20,}|AIza[0-9A-Za-z_-]{20,}|AKIA[0-9A-Z]{16}|xox[baprs]-[0-9A-Za-z-]{16,})`)
	redactAssignKeyRe = regexp.MustCompile(`(?i)\b((?:api[_-]?key|access[_-]?token|refresh[_-]?token|secret[_-]?key|client[_-]?secret|password|passwd|token)\s*[:=]\s*["']?)([^\s"'` + "`" + `,;]{8,})(["']?)`)
)

func (s *Service) buildOptimizeContext(
	ctx context.Context,
	cfg model.ComposerHUDConfig,
	convID, lang string,
) string {
	includeWorkspace := cfg.IncludeOptimizeWorkspace()
	includeRules := cfg.IncludeOptimizeRules()
	includeHistory := cfg.IncludeOptimizeHistory()
	if !includeWorkspace && !includeRules && !includeHistory {
		return ""
	}
	if ctx != nil && ctx.Err() != nil {
		return ""
	}
	subCtx, cancel := context.WithTimeout(ctx, optimizeContextTimeout)
	defer cancel()

	var workspaceDir string
	if (includeWorkspace || includeRules) && convID != "" && s.Sessions != nil {
		workspaceDir = s.Sessions.SessionWorkspacePath(convID)
	}

	isZh := !model.IsEnglishLanguage(lang)
	var sections []string
	if includeWorkspace && workspaceDir != "" {
		if ws := collectWorkspaceLightContext(subCtx, workspaceDir, isZh); ws != "" {
			sections = append(sections, ws)
		}
	}
	if includeRules && workspaceDir != "" {
		if rules := collectWorkspaceRulesContext(workspaceDir, isZh); rules != "" {
			sections = append(sections, rules)
		}
	}
	if includeHistory && convID != "" && s.Sessions != nil && subCtx.Err() == nil {
		if hist := s.Sessions.OptimizeHistorySummary(subCtx, convID, isZh); hist != "" {
			cleaned := truncateContextRunes(redactOptimizeContext(hist), optimizeHistoryBudgetRunes)
			if cleaned != "" {
				header := model.LocalizedText(lang, "【近期会话摘要】", "[Recent Session Summary]")
				sections = append(sections, header+"\n"+cleaned)
			}
		}
	}
	if len(sections) == 0 {
		return ""
	}
	return truncateContextRunes(strings.Join(sections, "\n\n"), optimizeTotalContextRunes)
}

func collectWorkspaceLightContext(ctx context.Context, workspaceDir string, isZh bool) string {
	entries, err := os.ReadDir(workspaceDir)
	if err != nil {
		return ""
	}
	present := make(map[string]bool, len(entries))
	topItems := make([]string, 0, optimizeMaxTopEntries)
	for _, entry := range entries {
		name := entry.Name()
		present[name] = true
		if isSensitiveEntryName(name) || optimizeSkipTopEntries[name] || strings.HasPrefix(name, ".") {
			continue
		}
		label := name
		if entry.IsDir() {
			label += "/"
		}
		topItems = append(topItems, label)
	}
	sort.Strings(topItems)
	if len(topItems) > optimizeMaxTopEntries {
		topItems = topItems[:optimizeMaxTopEntries]
	}

	stacks := detectWorkspaceTechStack(workspaceDir, present)
	branch, changed := collectWorkspaceGitSummary(ctx, workspaceDir)
	header := "[Workspace Overview]"
	if isZh {
		header = "【工作区概况】"
	}
	lines := []string{header}
	if projectName := filepath.Base(workspaceDir); projectName != "" && projectName != "." {
		lines = append(lines, formatContextKV(isZh, "项目", "Project", projectName))
	}
	lines = append(lines, formatContextKV(isZh, "系统", "OS", runtime.GOOS))
	if len(stacks) > 0 {
		lines = append(lines, formatContextKV(isZh, "技术栈", "Stack", strings.Join(stacks, "; ")))
	}
	if branch != "" {
		lines = append(lines, formatContextKV(isZh, "Git 分支", "Git Branch", branch))
	}
	if len(changed) > 0 {
		lines = append(lines, formatContextKV(isZh, "近期变更文件", "Changed Files", strings.Join(changed, ", ")))
	}
	if len(topItems) > 0 {
		lines = append(lines, formatContextKV(isZh, "顶层结构", "Top-level", strings.Join(topItems, ", ")))
	}
	return truncateContextRunes(redactOptimizeContext(strings.Join(lines, "\n")), optimizeWorkspaceBudgetRunes)
}

func detectWorkspaceTechStack(workspaceDir string, present map[string]bool) []string {
	var stacks []string
	hasTS := false
	if present["package.json"] {
		if summary, ts := inspectPackageJSONStack(workspaceDir); summary != "" {
			stacks = append(stacks, summary)
			hasTS = ts
		} else {
			stacks = append(stacks, "Node/JS/TS")
		}
	}
	seen := make(map[string]bool)
	for _, marker := range optimizeStackMarkers {
		if !present[marker.file] || seen[marker.label] {
			continue
		}
		if marker.label == "TypeScript" && hasTS {
			continue
		}
		seen[marker.label] = true
		stacks = append(stacks, marker.label)
	}
	return stacks
}

func inspectPackageJSONStack(workspaceDir string) (string, bool) {
	raw := readSafeWorkspaceFile(workspaceDir, "package.json")
	if raw == "" {
		return "", false
	}
	var pkg struct {
		Type            string            `json:"type"`
		Dependencies    map[string]string `json:"dependencies"`
		DevDependencies map[string]string `json:"devDependencies"`
		Scripts         map[string]string `json:"scripts"`
	}
	if json.Unmarshal([]byte(raw), &pkg) != nil {
		return "", false
	}
	parts := []string{"Node.js"}
	if pkg.Type == "module" {
		parts = append(parts, "ESM")
	}
	var deps []string
	hasTS := false
	for _, name := range optimizeNotableJSDeps {
		if _, ok := pkg.Dependencies[name]; !ok {
			if _, okDev := pkg.DevDependencies[name]; !okDev {
				continue
			}
		}
		if name == "typescript" {
			hasTS = true
		}
		deps = append(deps, name)
		if len(deps) >= 8 {
			break
		}
	}
	if len(deps) > 0 {
		parts = append(parts, strings.Join(deps, ", "))
	}
	if len(pkg.Scripts) > 0 {
		names := make([]string, 0, len(pkg.Scripts))
		for k := range pkg.Scripts {
			if trimmed := strings.TrimSpace(k); trimmed != "" {
				names = append(names, trimmed)
			}
		}
		sort.Strings(names)
		if len(names) > 8 {
			names = names[:8]
		}
		if len(names) > 0 {
			parts = append(parts, "scripts: "+strings.Join(names, ", "))
		}
	}
	return strings.Join(parts, " | "), hasTS
}

// collectWorkspaceGitSummary 通过单次无锁 NUL 分隔 git status 提取分支名和变更文件路径。
func collectWorkspaceGitSummary(ctx context.Context, workspaceDir string) (string, []string) {
	if _, err := os.Stat(filepath.Join(workspaceDir, ".git")); err != nil {
		return "", nil
	}
	gitCtx, cancel := context.WithTimeout(ctx, optimizeContextGitTimeout)
	defer cancel()

	cmd := exec.CommandContext(
		gitCtx, "git", "-C", workspaceDir,
		"--no-optional-locks", "-c", "core.fsmonitor=false",
		"status", "--porcelain=v1", "-z", "-b", "--untracked-files=no",
	)
	network.HideCommandWindow(cmd)
	out, err := cmd.Output()
	if err != nil || len(out) == 0 {
		return "", nil
	}
	records := bytes.Split(out, []byte{0})
	var branch string
	var changed []string
	for i := 0; i < len(records); i++ {
		rec := string(records[i])
		if strings.HasPrefix(rec, "## ") {
			branch = parseGitBranchHeader(rec[3:])
			continue
		}
		if len(rec) < 4 || rec[2] != ' ' {
			continue
		}
		status := rec[:2]
		pathPart := rec[3:]
		if (status[0] == 'R' || status[0] == 'C' || status[1] == 'R' || status[1] == 'C') && i+1 < len(records) {
			i++
		}
		if pathPart == "" || isSensitiveRelativePath(pathPart) {
			continue
		}
		changed = append(changed, pathPart)
		if len(changed) >= optimizeMaxGitChangedFiles {
			break
		}
	}
	return branch, changed
}

func parseGitBranchHeader(raw string) string {
	b := strings.TrimSpace(raw)
	if idx := strings.Index(b, "..."); idx >= 0 {
		b = b[:idx]
	}
	b = strings.TrimPrefix(b, "No commits yet on ")
	b = strings.TrimSpace(b)
	if b == "" || b == "HEAD" || strings.HasPrefix(b, "HEAD ") {
		return ""
	}
	return b
}

func collectWorkspaceRulesContext(workspaceDir string, isZh bool) string {
	var blocks []string
	remaining := optimizeRulesBudgetRunes
	for _, relPath := range optimizeRuleCandidates {
		if len(blocks) >= optimizeMaxRuleFiles || remaining < 120 {
			break
		}
		content := readSafeWorkspaceFile(workspaceDir, relPath)
		if content == "" {
			continue
		}
		cleaned := truncateContextRunes(redactOptimizeContext(content), remaining)
		if cleaned == "" {
			continue
		}
		label := filepath.ToSlash(relPath)
		blocks = append(blocks, "### "+label+"\n"+cleaned)
		remaining -= utf8.RuneCountInString(cleaned) + len(label) + 6
	}
	if len(blocks) == 0 {
		return ""
	}
	header := "[Project Rules Excerpt]"
	if isZh {
		header = "【项目规则摘要】"
	}
	return truncateContextRunes(header+"\n"+strings.Join(blocks, "\n\n"), optimizeRulesBudgetRunes)
}

func readSafeWorkspaceFile(workspaceDir, relPath string) string {
	if isSensitiveRelativePath(relPath) {
		return ""
	}
	rootReal, err := filepath.EvalSymlinks(workspaceDir)
	if err != nil {
		return ""
	}
	fullPath := filepath.Join(workspaceDir, relPath)
	lstat, err := os.Lstat(fullPath)
	if err != nil || lstat.Mode()&os.ModeSymlink != 0 || !lstat.Mode().IsRegular() {
		return ""
	}
	targetReal, err := filepath.EvalSymlinks(fullPath)
	if err != nil || !isPathInsideRoot(rootReal, targetReal) {
		return ""
	}
	f, err := os.Open(targetReal)
	if err != nil {
		return ""
	}
	defer func() { _ = f.Close() }()
	data, err := io.ReadAll(io.LimitReader(f, optimizeRuleFileMaxReadBytes))
	if err != nil || len(data) == 0 || bytes.IndexByte(data, 0) >= 0 {
		return ""
	}
	return strings.TrimSpace(strings.ToValidUTF8(string(data), ""))
}

func isPathInsideRoot(rootReal, targetReal string) bool {
	rel, err := filepath.Rel(rootReal, targetReal)
	if err != nil || rel == "" || rel == "." || rel == ".." {
		return false
	}
	return !strings.HasPrefix(rel, ".."+string(filepath.Separator)) && !filepath.IsAbs(rel)
}

func isSensitiveRelativePath(relPath string) bool {
	cleaned := filepath.ToSlash(strings.TrimSpace(relPath))
	if cleaned == "" || strings.HasPrefix(cleaned, "/") || strings.Contains(cleaned, "..") {
		return true
	}
	for _, seg := range strings.Split(cleaned, "/") {
		if isSensitiveEntryName(seg) {
			return true
		}
	}
	return false
}

func isSensitiveEntryName(name string) bool {
	lower := strings.ToLower(strings.TrimSpace(name))
	if lower == "" {
		return true
	}
	if lower == ".env" || strings.HasPrefix(lower, ".env.") {
		return true
	}
	for _, ext := range []string{".pem", ".key", ".p12", ".pfx", ".jks", ".keystore"} {
		if strings.HasSuffix(lower, ext) {
			return true
		}
	}
	return false
}

func redactOptimizeContext(text string) string {
	if text == "" {
		return ""
	}
	out := redactBearerRe.ReplaceAllString(text, "${1}[REDACTED]")
	out = redactKnownKeyRe.ReplaceAllString(out, "[REDACTED]")
	out = redactAssignKeyRe.ReplaceAllString(out, "${1}[REDACTED]${3}")
	return strings.TrimSpace(out)
}

func truncateContextRunes(text string, limit int) string {
	trimmed := strings.TrimSpace(text)
	if limit <= 0 || trimmed == "" || utf8.RuneCountInString(trimmed) <= limit {
		return trimmed
	}
	runes := []rune(trimmed)
	cut := string(runes[:limit])
	if lastNL := strings.LastIndex(cut, "\n"); lastNL >= len(cut)*65/100 {
		cut = cut[:lastNL]
	}
	return strings.TrimSpace(cut) + "…"
}

func formatContextKV(isZh bool, zhKey, enKey, value string) string {
	if isZh {
		return "- " + zhKey + "：" + value
	}
	return "- " + enKey + ": " + value
}
