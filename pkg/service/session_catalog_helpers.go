package service

import (
	"strings"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/host"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/session"
)

// resolveSessionSource 判定会话真实宿主来源。
func resolveSessionSource(
	root sessionRoot,
	custom sessionCustomMeta,
	id string,
	vsCodeHelper *host.VsCodeSessionStorageHelper,
) (model.SessionSourceType, string) {
	sourceType := root.sourceType
	hostDetail := sessionSourceDisplayName(sourceType)

	if custom.HostClient != "" {
		parsed := sessionSourceTypeFromClientMeta(custom.HostClient)
		if parsed != "" && sessionSourceCompatible(parsed, root.sourceType) {
			sourceType = parsed
			hostDetail = firstNonEmpty(custom.HostDetail, sessionSourceDisplayName(parsed))
		} else {
			hostDetail = firstNonEmpty(custom.HostDetail, sessionSourceDisplayName(root.sourceType))
		}
	}

	// App 根目录上的 VS Code 指纹覆盖。
	if root.sourceType == model.SessionSourceStandaloneApp {
		if strings.EqualFold(custom.HostClient, "vscode") ||
			(sourceType != model.SessionSourceVSCode && vsCodeHelper != nil && vsCodeHelper.IsKnownVsCodeSession(id)) {
			sourceType = model.SessionSourceVSCode
			hostDetail = firstNonEmpty(custom.HostDetail, sessionSourceDisplayName(model.SessionSourceVSCode))
		}
	}
	return sourceType, hostDetail
}

// sessionSourceCompatible 判定宿主声明是否与物理存储根目录兼容。
func sessionSourceCompatible(declared, physical model.SessionSourceType) bool {
	switch physical {
	case model.SessionSourceStandaloneApp:
		return declared == model.SessionSourceStandaloneApp || declared == model.SessionSourceVSCode
	case model.SessionSourceIDE:
		return declared == model.SessionSourceIDE
	case model.SessionSourceCLI:
		return declared == model.SessionSourceCLI
	default:
		return declared == physical
	}
}

// declaredSessionSource accepts known four-host declarations only.
func declaredSessionSource(raw string) model.SessionSourceType {
	return parseFourHostSessionSource(raw)
}

// sessionSourceTypeFromClientMeta 解析 custom-meta 中的宿主声明；未知客户端回退为空以交由物理根判定。
func sessionSourceTypeFromClientMeta(raw string) model.SessionSourceType {
	return parseFourHostSessionSource(raw)
}

// parseFourHostSessionSource 严格收紧为四宿主边界（Antigravity App / IDE / CLI / VS Code），
// 不将 Cursor/Windsurf/VSCodium 等第三方编辑器混入 VS Code，也不解析已废弃的非四宿主别名。
func parseFourHostSessionSource(raw string) model.SessionSourceType {
	normalized := strings.Join(strings.Fields(strings.ToLower(strings.TrimSpace(raw))), "_")
	normalized = strings.ReplaceAll(normalized, "-", "_")
	switch normalized {
	case "standalone_app", "standalone", "app", "antigravity", "antigravity_2.0", "antigravity2.0", "antigravity_2", "antigravity2", "antigravity_2_0", "antigravity_app", "antigravityapp", "agyhub", "agy_hub", "hub":
		return model.SessionSourceStandaloneApp
	case "cli", "antigravity_cli", "antigravitycli", "agy", "terminal", "cortex_trajectory_source_cli":
		return model.SessionSourceCLI
	case "vscode", "vs_code", "visual_studio_code", "visual_studio", "visualstudio", "extension", "vscode_extension", "code":
		return model.SessionSourceVSCode
	case "ide", "antigravity_ide", "antigravityide", "cockpit", "cockpit_plugin", "plugin", "cortex_trajectory_source_ide":
		return model.SessionSourceIDE
	default:
		return ""
	}
}

// sessionSourceDisplayName 四宿主来源品牌展示名。
func sessionSourceDisplayName(sourceType model.SessionSourceType) string {
	switch sourceType {
	case model.SessionSourceStandaloneApp:
		return "Antigravity App"
	case model.SessionSourceIDE:
		return "Antigravity IDE"
	case model.SessionSourceCLI:
		return "Antigravity CLI"
	case model.SessionSourceVSCode:
		return "VS Code"
	default:
		return sourceType
	}
}

func sessionCandidateSubagents(s *StudioService, candidates []sessionCandidate) map[string]bool {
	children, _ := sessionCandidateSubagentsWithStatus(s, candidates)
	return children
}

// sessionCandidateSubagentsWithStatus 预扫描各根的子代理元数据。
func sessionCandidateSubagentsWithStatus(s *StudioService, candidates []sessionCandidate) (map[string]bool, bool) {
	scan := scanSessionSubagentLinks(s, candidates)
	return scan.children, scan.incomplete
}

func selectSessionAuthoritativeTitle(
	custom sessionCustomMeta,
	annotationTitle string, annotationModMs int64,
	indexTitle string, indexModMs int64,
	rowTitle string, rowModMs int64,
) string {
	customTitle := strings.TrimSpace(custom.Title)
	if customTitle == "" {
		return firstNonEmpty(annotationTitle, indexTitle, rowTitle)
	}
	if custom.TitleUpdatedAt > 0 {
		for _, candidate := range []struct {
			title string
			modMs int64
		}{
			{annotationTitle, annotationModMs},
			{indexTitle, indexModMs},
			{rowTitle, rowModMs},
		} {
			if t := strings.TrimSpace(candidate.title); t != "" && t != customTitle && candidate.modMs > custom.TitleUpdatedAt {
				return t
			}
		}
	}
	return customTitle
}

func sessionCLITitle(candidate sessionCandidate) string {
	if candidate.cli != nil && strings.TrimSpace(candidate.cli.Title) != "" {
		return candidate.cli.Title
	}
	return ""
}

func transcriptMetaTitle(meta *session.TranscriptMeta) string {
	if meta == nil {
		return ""
	}
	return meta.Title
}

func sessionRowTitle(row *appSessionRow) string {
	if row == nil {
		return ""
	}
	return firstNonEmpty(row.Title, row.Preview)
}

// cleanSessionDisplayTitle 剔除 XML 残留与换行，保证主列表标题干净。
func cleanSessionDisplayTitle(raw string) string {
	title := strings.TrimSpace(session.SanitizeUTF8(raw))
	if title == "" {
		return ""
	}
	if strings.ContainsAny(title, "<>") {
		title = strings.TrimSpace(session.CleanRawPrompt(title))
	}
	title = strings.TrimSpace(strings.SplitN(title, "\n", 2)[0])
	return title
}

func dedupeSessionPaths(paths []string) []string {
	seen := make(map[string]bool, len(paths))
	out := make([]string, 0, len(paths))
	for _, path := range paths {
		if path == "" || seen[path] {
			continue
		}
		seen[path] = true
		out = append(out, path)
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

func parseSessionTimestampMillis(raw string) int64 {
	if strings.TrimSpace(raw) == "" {
		return 0
	}
	layouts := []string{time.RFC3339Nano, "2006-01-02 15:04:05.999999999-07:00", "2006-01-02 15:04:05"}
	for _, layout := range layouts {
		if parsed, err := time.Parse(layout, raw); err == nil {
			return parsed.UnixMilli()
		}
	}
	return 0
}

func shortSessionID(id string) string {
	if len(id) <= 8 {
		return id
	}
	return id[:8]
}

func firstNonEmpty(values ...string) string {
	for _, value := range values {
		if trimmed := strings.TrimSpace(value); trimmed != "" {
			return trimmed
		}
	}
	return ""
}
