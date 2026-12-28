package session

import (
	"encoding/json"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/jsonwire"
)

var (
	predictionSensitiveNameRe = regexp.MustCompile(`(?i)(?:^|[._-])(env|secret|token|password|passwd|credential|private|apikey|api_key|pem|key)(?:$|[._-])`)
	predictionSensitiveCmdRe  = regexp.MustCompile(`(?i)(private\s+key|bearer\s+|authorization|api[_-]?key|secret|password|passwd|token\s*=|--token\b|--password\b|\bcurl\b|\bwget\b|\benv\b|\bprintenv\b)`)
	predictionTestCmdRe       = regexp.MustCompile(`(?i)\b(go\s+(?:test|vet)|bun\s+(?:test|run\s+(?:test|check|lint|verify|build))|(?:npm|pnpm|yarn)\s+(?:test|run\s+(?:test|check|lint|verify|build))|pytest|vitest|jest|cargo\s+(?:test|check|clippy)|eslint|tsc|check-format)\b`)
	predictionGitCommitRe     = regexp.MustCompile(`(?i)\bgit(?:\s+-C\s+\S+)?\s+commit\b`)
	predictionGitPushRe       = regexp.MustCompile(`(?i)\bgit(?:\s+-C\s+\S+)?\s+push\b`)
	predictionKeepCmdRe       = regexp.MustCompile(`(?i)^(?:git|go|bun|npm|pnpm|yarn|node|python3?|pytest|cargo|make|task|gh|docker|xcodebuild|swift|gradle|mvn)\b`)
)

func extractPredictionUserRequest(raw string) string {
	text := raw
	if _, request, ok := strings.Cut(text, "<USER_REQUEST>"); ok {
		text = request
		text, _, _ = strings.Cut(text, "</USER_REQUEST>")
	}
	return text
}

func isIgnoredPredictionSlashCommand(text string) bool {
	if !strings.HasPrefix(text, "/") {
		return false
	}
	fields := strings.Fields(text)
	if len(fields) != 1 {
		return false
	}
	switch strings.ToLower(fields[0]) {
	case "/clear", "/compact", "/exit", "/quit", "/help", "/reset":
		return true
	default:
		return false
	}
}

func collectPredictionToolCalls(summary *PredictionActionSummary, calls []predictionToolCall) {
	for _, call := range calls {
		if call.Args == nil {
			continue
		}
		name := strings.ToLower(strings.TrimSpace(call.Name))
		switch {
		case name == "update_steps":
			summary.PendingSteps = extractPredictionPendingSteps(call.Args)
		case isWriteToolName(name):
			for _, key := range []string{"Path", "TargetFile", "AbsolutePath", "targetFile", "file", "path"} {
				if raw := readToolArgString(call.Args, key); raw != "" {
					if safe := sanitizePredictionFileName(raw); safe != "" {
						summary.EditedFiles = appendUniqueLimit(summary.EditedFiles, safe, 6)
					}
					break
				}
			}
		default:
			cmd := readToolArgString(call.Args, "CommandLine")
			if cmd == "" {
				cmd = readToolArgString(call.Args, "command")
			}
			if cmd != "" {
				collectPredictionCommandSignal(summary, cmd)
			}
		}
	}
}

func extractPredictionPendingSteps(args jsonwire.Object) []string {
	raw, exists := args["steps"]
	if !exists || len(raw) == 0 {
		return nil
	}
	payload := raw
	if encoded, ok := args.String("steps"); ok {
		payload = []byte(encoded)
	}
	var steps []struct {
		Title  string `json:"title"`
		Status string `json:"status"`
	}
	if json.Unmarshal(payload, &steps) != nil {
		return nil
	}
	out := make([]string, 0, 4)
	for _, st := range steps {
		status := strings.ToLower(strings.TrimSpace(st.Status))
		if status != "pending" && status != "in_progress" {
			continue
		}
		title := strings.TrimSpace(st.Title)
		if title == "" {
			continue
		}
		out = appendUniqueLimit(out, TruncateRunes(title, 48), 4)
	}
	return out
}

func sanitizePredictionFileName(raw string) string {
	name := cleanTitleFileName(raw)
	if name == "" || predictionSensitiveNameRe.MatchString(name) {
		return ""
	}
	return TruncateRunes(name, 48)
}

func collectPredictionCommandSignal(summary *PredictionActionSummary, raw string) {
	if predictionGitCommitRe.MatchString(raw) {
		summary.HasCommit = true
	}
	if predictionGitPushRe.MatchString(raw) {
		summary.HasPush = true
	}
	if predictionTestCmdRe.MatchString(raw) {
		summary.HasTestRun = true
	}
	if predictionSensitiveCmdRe.MatchString(raw) {
		return
	}
	firstLine, _, _ := strings.Cut(strings.TrimSpace(raw), "\n")
	firstSeg := strings.TrimSpace(firstLine)
	if !predictionKeepCmdRe.MatchString(firstSeg) {
		return
	}
	// 仅保留简洁命令概览，避免把长提交信息或脚本正文塞进预测上下文。
	if idx := strings.Index(firstSeg, " -m "); idx > 0 && strings.HasPrefix(strings.ToLower(firstSeg), "git ") {
		firstSeg = strings.TrimSpace(firstSeg[:idx])
	}
	firstSeg = strings.Join(strings.Fields(firstSeg), " ")
	if firstSeg != "" {
		summary.Commands = appendUniqueLimit(summary.Commands, TruncateRunes(firstSeg, 64), 4)
	}
}

func appendUniqueLimit(list []string, item string, limit int) []string {
	if item == "" || len(list) >= limit {
		return list
	}
	for _, existing := range list {
		if existing == item {
			return list
		}
	}
	return append(list, item)
}

func predictionExcerpt(text string, limit int, tailBias bool) string {
	if strings.Contains(text, "PRIVATE KEY-----") || strings.Contains(text, "data:image/") {
		return ""
	}
	text = predictionThinkRe.ReplaceAllString(text, " ")
	if strings.Contains(text, "<think>") {
		text, _, _ = strings.Cut(text, "<think>")
	}
	text = titleMetadataBlockRe.ReplaceAllString(text, " ")
	text = titleCodeBlockRegex.ReplaceAllString(text, " [code] ")
	if strings.Contains(text, "```") {
		text, _, _ = strings.Cut(text, "```")
	}
	text = titleHTMLTagRegex.ReplaceAllString(text, " ")
	text = strings.Join(strings.Fields(text), " ")
	return trimPredictionRunes(text, limit, tailBias)
}

func trimPredictionRunes(text string, limit int, tailBias bool) string {
	runes := []rune(text)
	if len(runes) <= limit {
		return text
	}
	if limit < 16 {
		return string(runes[:limit])
	}
	headLen := limit / 2
	if tailBias {
		headLen = limit * 35 / 100
	}
	tailLen := limit - headLen
	return string(runes[:headLen]) + "…" + string(runes[len(runes)-tailLen:])
}

// FormatSafePromptInput 对全部片段执行调用方脱敏与硬密钥拦截后，输出结构化高信噪比纯文本上下文。
func (p *PredictionContext) FormatSafePromptInput(sanitize func(string) (string, bool)) (string, bool) {
	if p == nil || len(p.Turns) == 0 {
		return "", false
	}
	clean := func(raw string) (string, bool) {
		if raw == "" || sanitize == nil {
			return raw, true
		}
		return sanitize(raw)
	}

	var b strings.Builder
	if p.OriginalGoal != "" && p.userTurnsSeen > len(p.Turns) {
		goal, ok := clean(p.OriginalGoal)
		if !ok {
			return "", false
		}
		if goal != "" {
			b.WriteString("[Original Goal]\n")
			b.WriteString(goal)
			b.WriteString("\n\n")
		}
	}

	lastIdx := len(p.Turns) - 1
	if lastIdx > 0 {
		b.WriteString("[Recent Conversation]\n")
		for i := 0; i < lastIdx; i++ {
			u, ok := clean(trimPredictionRunes(p.Turns[i].User, 300, false))
			if !ok {
				return "", false
			}
			a, ok := clean(trimPredictionRunes(p.Turns[i].Assistant, 460, true))
			if !ok {
				return "", false
			}
			b.WriteString("Turn ")
			b.WriteString(strconv.Itoa(i + 1))
			b.WriteString(":\nUser: ")
			b.WriteString(u)
			b.WriteString("\nAssistant: ")
			b.WriteString(a)
			b.WriteString("\n\n")
		}
	}

	lastUser, ok := clean(p.Turns[lastIdx].User)
	if !ok {
		return "", false
	}
	lastAssistant, ok := clean(p.Turns[lastIdx].Assistant)
	if !ok || lastAssistant == "" {
		return "", false
	}

	actionLine, ok := formatPredictionActionsLine(p.Actions, clean)
	if !ok {
		return "", false
	}

	b.WriteString("[Latest Turn]\nUser: ")
	b.WriteString(lastUser)
	if actionLine != "" {
		b.WriteString("\nTools in this turn: ")
		b.WriteString(actionLine)
	}
	b.WriteString("\nAssistant: ")
	b.WriteString(lastAssistant)
	return strings.TrimSpace(b.String()), utf8.RuneCountInString(lastAssistant) > 0
}

func formatPredictionActionsLine(a PredictionActionSummary, clean func(string) (string, bool)) (string, bool) {
	var parts []string
	if len(a.EditedFiles) > 0 {
		files, ok := cleanSlice(a.EditedFiles, clean)
		if !ok {
			return "", false
		}
		if len(files) > 0 {
			parts = append(parts, "edited: "+strings.Join(files, ", "))
		}
	}
	if len(a.Commands) > 0 {
		cmds, ok := cleanSlice(a.Commands, clean)
		if !ok {
			return "", false
		}
		if len(cmds) > 0 {
			parts = append(parts, "commands: "+strings.Join(cmds, "; "))
		}
	}
	var flags []string
	if a.HasTestRun {
		flags = append(flags, "tests/checks already run")
	}
	if a.HasCommit {
		flags = append(flags, "git commit already done")
	}
	if a.HasPush {
		flags = append(flags, "git push already done")
	}
	if len(flags) > 0 {
		parts = append(parts, "completed: "+strings.Join(flags, ", "))
	}
	if len(a.PendingSteps) > 0 {
		steps, ok := cleanSlice(a.PendingSteps, clean)
		if !ok {
			return "", false
		}
		if len(steps) > 0 {
			parts = append(parts, "pending steps: "+strings.Join(steps, " -> "))
		}
	}
	return strings.Join(parts, " | "), true
}

func cleanSlice(items []string, clean func(string) (string, bool)) ([]string, bool) {
	out := make([]string, 0, len(items))
	for _, item := range items {
		safe, ok := clean(item)
		if !ok {
			return nil, false
		}
		if safe != "" {
			out = append(out, safe)
		}
	}
	return out, true
}
