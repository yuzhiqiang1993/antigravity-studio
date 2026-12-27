package update

import (
	"fmt"
	"regexp"
	"strings"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

// ChangelogSection 表示 CHANGELOG.md 中的单个版本记录。
type ChangelogSection struct {
	Version         string
	PreviousVersion string
	RawNotes        string
}

var changelogHeadingPattern = regexp.MustCompile(`^##\s+\[([^\]]+)\](?:\s*[-—–]\s*(.+))?$`)

// NormalizeReleaseVersion 规范化并校验语义化版本号（自动去除前缀 v/V）。
func NormalizeReleaseVersion(raw string) (string, error) {
	clean := strings.TrimSpace(raw)
	clean = strings.TrimPrefix(strings.TrimPrefix(clean, "v"), "V")
	if !releaseVersionPattern.MatchString(clean) {
		return "", fmt.Errorf("无效的版本号 %q，示例格式：2.0.0 或 v1.28.0", raw)
	}
	return clean, nil
}

// ParseChangelog 解析 CHANGELOG.md 中按时间倒序排列的全部版本节。
func ParseChangelog(raw string) []ChangelogSection {
	if strings.TrimSpace(raw) == "" {
		return nil
	}
	var sections []ChangelogSection
	var current *ChangelogSection
	var buf strings.Builder
	flush := func() {
		if current == nil {
			return
		}
		current.RawNotes = strings.TrimSpace(buf.String())
		sections = append(sections, *current)
		buf.Reset()
		current = nil
	}
	for line := range strings.SplitSeq(strings.ReplaceAll(raw, "\r\n", "\n"), "\n") {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "## ") {
			if m := changelogHeadingPattern.FindStringSubmatch(trimmed); m != nil {
				if ver, err := NormalizeReleaseVersion(m[1]); err == nil {
					flush()
					current = &ChangelogSection{Version: ver}
					continue
				}
			}
			flush()
			continue
		}
		if current != nil {
			buf.WriteString(line)
			buf.WriteByte('\n')
		}
	}
	flush()
	for i := 0; i+1 < len(sections); i++ {
		sections[i].PreviousVersion = sections[i+1].Version
	}
	return sections
}

// FindChangelogVersion 在已解析的版本节中查找指定版本。
func FindChangelogVersion(sections []ChangelogSection, version string) (ChangelogSection, bool) {
	target, err := NormalizeReleaseVersion(version)
	if err != nil {
		return ChangelogSection{}, false
	}
	for _, sec := range sections {
		if sec.Version == target {
			return sec, true
		}
	}
	return ChangelogSection{}, false
}

// SelectChangelogLanguage 按指定语言（zh / en / all）筛选更新说明并移除冗余下载清单尾注。
func SelectChangelogLanguage(raw, lang string) (text, resolved string, available []string) {
	cleaned := stripDownloadFooter(raw)
	zh, en, bilingual := splitChangelogBilingual(cleaned)
	if bilingual {
		available = []string{"zh", "en"}
	}
	want := strings.ToLower(strings.TrimSpace(lang))
	switch {
	case want == "all":
		return strings.TrimSpace(cleaned), "all", available
	case want == "zh" || want == "zh-cn" || want == "zh-tw":
		if bilingual {
			return zh, "zh", available
		}
		return strings.TrimSpace(cleaned), "all", available
	case want == "en" || want == "en-us":
		if bilingual {
			return en, "en", available
		}
		return strings.TrimSpace(cleaned), "all", available
	default:
		if bilingual {
			return zh, "zh", available
		}
		return strings.TrimSpace(cleaned), "all", available
	}
}

// SummarizeChangelogNotes 提取更新说明的首条核心要点作为简短摘要。
func SummarizeChangelogNotes(notes string) string {
	for line := range strings.SplitSeq(notes, "\n") {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" || strings.HasPrefix(trimmed, "#") || strings.HasPrefix(trimmed, "---") {
			continue
		}
		trimmed = strings.TrimPrefix(strings.TrimPrefix(trimmed, "- "), "* ")
		if trimmed == "" {
			continue
		}
		runes := []rune(trimmed)
		if len(runes) > 140 {
			return string(runes[:140]) + "…"
		}
		return trimmed
	}
	return ""
}

// BuildChangelogEntry 组装带仓库、Release 与 Compare 链接的版本变更结构。
func BuildChangelogEntry(version, prevVersion, source, publishedAt, releaseURL, rawNotes, lang string, isCurrent, isLatest bool) model.ReleaseChangelogEntry {
	notes, resolvedLang, avail := SelectChangelogLanguage(rawNotes, lang)
	tag := "v" + version
	if strings.TrimSpace(releaseURL) == "" {
		releaseURL = model.UpdateReleasesPageURL + "/tag/" + tag
	}
	compareURL := ""
	if strings.TrimSpace(prevVersion) != "" && prevVersion != version {
		compareURL = model.UpdateRepositoryURL + "/compare/v" + prevVersion + "..." + tag
	}
	return model.ReleaseChangelogEntry{
		Version:            version,
		PreviousVersion:    prevVersion,
		IsCurrent:          isCurrent,
		IsLatest:           isLatest,
		Source:             source,
		PublishedAt:        strings.TrimSpace(publishedAt),
		ReleaseURL:         releaseURL,
		RepoURL:            model.UpdateRepositoryURL,
		CompareURL:         compareURL,
		CommitsURL:         model.UpdateRepositoryURL + "/commits/" + tag,
		ThemesRepoURL:      model.ThemesRepositoryURL,
		Language:           resolvedLang,
		AvailableLanguages: avail,
		Summary:            SummarizeChangelogNotes(notes),
		Notes:              notes,
	}
}

func stripDownloadFooter(raw string) string {
	norm := strings.ReplaceAll(raw, "\r\n", "\n")
	if idx := strings.Index(norm, "\n---\n\n### 下载指引"); idx >= 0 {
		return strings.TrimSpace(norm[:idx])
	}
	if idx := strings.Index(norm, "\n### 下载指引"); idx >= 0 {
		return strings.TrimSpace(norm[:idx])
	}
	return strings.TrimSpace(norm)
}

func splitChangelogBilingual(raw string) (zh, en string, ok bool) {
	var zhBuf, enBuf strings.Builder
	var cur *strings.Builder
	for line := range strings.SplitSeq(raw, "\n") {
		trimmed := strings.TrimSpace(line)
		if title, found := strings.CutPrefix(trimmed, "###"); found {
			lower := strings.ToLower(title)
			switch {
			case strings.Contains(title, "🇨🇳") || strings.Contains(title, "中文"):
				cur = &zhBuf
				continue
			case strings.Contains(title, "🌐") || strings.Contains(lower, "english"):
				cur = &enBuf
				continue
			}
		}
		if cur != nil {
			cur.WriteString(line)
			cur.WriteByte('\n')
		}
	}
	zh, en = strings.TrimSpace(zhBuf.String()), strings.TrimSpace(enBuf.String())
	if zh == "" || en == "" {
		return strings.TrimSpace(raw), strings.TrimSpace(raw), false
	}
	return zh, en, true
}
