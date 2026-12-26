// Package experiments 提供已接入本地网关的宿主实验开关面板。
package experiments

import (
	"maps"
	"strings"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

type item struct {
	key               string
	flags             []string
	inverted, restart bool
}

type group struct {
	key   string
	items []item
}

// 与 Customize/lib/hostExperimentCatalog.ts 的分组和联动项保持一致。推荐组只置顶，不自动启用。
var groups = []group{
	{key: "settingsHostFlagGroupFeatured", items: []item{
		{key: "settingsHostDevMode", flags: []string{"enable-developer-mode"}},
		{key: "settingsHostI18n", flags: []string{"enable-i18n"}},
		{key: "settingsHostNativeMemory", flags: []string{"enable-native-memory", "enable-native-memory-consolidation"}},
		{key: "settingsHostCua", flags: []string{"enable-agy-hub-cua-macos", "enable-agy-hub-cua-windows"}, restart: true},
	}},
	{key: "settingsHostFlagGroupWorkspace", items: []item{
		{key: "settingsHostBottomTerminal", flags: []string{"enable-bottom-terminal-panel"}},
		{key: "settingsHostFileExplorer", flags: []string{"enable-file-explorer-tab"}},
		{key: "settingsHostResourceManager", flags: []string{"enable-resource-manager"}},
		{key: "settingsHostConvoOrg", flags: []string{"enable-conversation-groups"}},
		{key: "settingsHostSidebarInbox", flags: []string{"enable-sidebar-inbox-mode"}},
		{key: "settingsHostUnifiedSearch", flags: []string{"enable-unified-search"}},
		{key: "settingsHostOpenWith", flags: []string{"enable-open-with"}},
		{key: "settingsHostConvoScopedPerm", flags: []string{"enable-conversation-scoped-permissions"}},
		{key: "settingsHostPluginMarketTools", flags: []string{"enable-plugin-updates-menu", "enable-add-marketplace", "enable-customizations-header-add-menu"}},
	}},
	{key: "settingsHostFlagGroupEditing", items: []item{
		{key: "settingsHostResponseLanguage", flags: []string{"enable-response-language"}},
		{key: "settingsHostQueuedMessages", flags: []string{"enable-queued-messages-redesign"}},
		{key: "settingsHostDictationRework", flags: []string{"enable-dictation-rework"}},
		{key: "settingsHostInputDraftPersistence", flags: []string{"enable-input-draft-persistence"}},
		{key: "settingsHostPasteSnippet", flags: []string{"enable-paste-text-as-snippet"}},
		{key: "settingsHostInputAutocomplete", flags: []string{"enable-input-autocomplete"}},
		{key: "settingsHostArtifactWidth", flags: []string{"configure-artifact-width"}},
		{key: "settingsHostMarkdownVirtualize", flags: []string{"markdown-virtualize-long-documents"}},
		{key: "settingsHostMarkdownImageAutoload", flags: []string{"markdown-external-image-autoload"}},
		{key: "settingsHostHideUpgradePrompts", flags: []string{"enable-model-selector-upgrade-prompts"}, inverted: true},
	}},
	{key: "settingsHostFlagGroupBrowserRemote", items: []item{
		{key: "settingsHostChromeCookie", flags: []string{"enable-browser-chrome-cookie-import"}},
		{key: "settingsHostBrowserWebMcp", flags: []string{"enable-browser-subagent-webmcp"}},
		{key: "settingsHostBrowserInlinePdf", flags: []string{"enable-browser-subagent-inline-pdf"}},
		{key: "settingsHostRemoteBrowserStream", flags: []string{"remote-control-setting-enabled", "enable-remote-control-hub-browser-stream", "enable-desktop-remote-control-federation", "remote-control-session-visibility"}},
		{key: "settingsHostExternalMigration", flags: []string{"enable-external-agent-migration"}},
	}},
}

var allItems = func() []item {
	var items []item
	for _, g := range groups {
		items = append(items, g.items...)
	}
	return items
}()

func (i item) enabled(cfg model.HostExperimentsConfig) bool {
	if !cfg.Enabled {
		return false
	}
	expected := !i.inverted
	for _, key := range i.flags {
		// 反向开关要求显式写入 false，缺失键意味着跟随宿主默认值。
		if value, ok := cfg.Overrides[key]; !ok || value != expected {
			return false
		}
	}
	return true
}

func countEnabled(cfg model.HostExperimentsConfig, items []item) int {
	n := 0
	for _, i := range items {
		if i.enabled(cfg) {
			n++
		}
	}
	return n
}

func (i item) matches(q, title, description string) bool {
	if q == "" || strings.Contains(strings.ToLower(title), q) || strings.Contains(strings.ToLower(description), q) {
		return true
	}
	for _, flag := range i.flags {
		if strings.Contains(flag, q) {
			return true
		}
	}
	return false
}

// 单项与分组只改选中项。总开关已关闭时，不能把历史覆盖值一起恢复。
func updated(cfg model.HostExperimentsConfig, items []item, enable bool) model.HostExperimentsConfig {
	next := make(map[string]bool)
	if cfg.Enabled {
		maps.Copy(next, cfg.Overrides)
	}
	for _, item := range items {
		for _, flag := range item.flags {
			if enable {
				next[flag] = !item.inverted
			} else {
				delete(next, flag)
			}
		}
	}
	return model.HostExperimentsConfig{Enabled: len(next) > 0, Overrides: next}
}
