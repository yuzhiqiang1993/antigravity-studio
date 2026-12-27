package update

import (
	"strings"
	"testing"
)

func TestParseAndSelectChangelog(t *testing.T) {
	const sample = `# 更新日志

## [2.0.0]

### 🇨🇳 中文

#### 新增与改进
- 原生界面切换完成。
- AI 控制面升级。

### 🌐 English

#### Added & Changed
- Migrated to native UI.

---

### 下载指引

- macOS: dmg

## [1.28.0]

### 🇨🇳 中文

#### 修复
- 修复 X-High 档位问题。

### 🌐 English

#### Fixed
- Fixed X-High variant mapping.
`
	sections := ParseChangelog(sample)
	if len(sections) != 2 {
		t.Fatalf("expected 2 sections, got %d", len(sections))
	}
	if sections[0].Version != "2.0.0" || sections[0].PreviousVersion != "1.28.0" {
		t.Fatalf("unexpected first section: %+v", sections[0])
	}
	sec, ok := FindChangelogVersion(sections, "v1.28.0")
	if !ok || sec.Version != "1.28.0" {
		t.Fatalf("failed to find v1.28.0: ok=%v sec=%+v", ok, sec)
	}

	entryZh := BuildChangelogEntry(sections[0].Version, sections[0].PreviousVersion, "embedded_changelog", "", "", sections[0].RawNotes, "zh", true, true)
	if entryZh.Language != "zh" || !strings.Contains(entryZh.Notes, "原生界面切换完成") || strings.Contains(entryZh.Notes, "Migrated to native UI") || strings.Contains(entryZh.Notes, "下载指引") {
		t.Fatalf("unexpected zh notes: %+v", entryZh)
	}
	if !strings.HasSuffix(entryZh.CompareURL, "/compare/v1.28.0...v2.0.0") || !strings.HasSuffix(entryZh.CommitsURL, "/commits/v2.0.0") {
		t.Fatalf("unexpected repo links: compare=%q commits=%q", entryZh.CompareURL, entryZh.CommitsURL)
	}

	entryEn := BuildChangelogEntry(sections[0].Version, sections[0].PreviousVersion, "embedded_changelog", "", "", sections[0].RawNotes, "en", true, true)
	if entryEn.Language != "en" || !strings.Contains(entryEn.Notes, "Migrated to native UI") || strings.Contains(entryEn.Notes, "原生界面切换完成") {
		t.Fatalf("unexpected en notes: %+v", entryEn)
	}

	if _, err := NormalizeReleaseVersion("../2.0.0"); err == nil {
		t.Fatal("expected path traversal version to be rejected")
	}
}
