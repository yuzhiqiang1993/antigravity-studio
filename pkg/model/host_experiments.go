package model

import (
	"fmt"
	"maps"
	"regexp"
	"strings"
)

// MaxHostExperimentOverrides 单次配置允许保存的宿主实验标志覆写上限。
const MaxHostExperimentOverrides = 128

var hostExperimentFlagPattern = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9._-]{0,127}$`)

// HostExperimentCatalogItem 描述一项 Studio 内置可开关的宿主实验特性。
type HostExperimentCatalogItem struct {
	ID         string   `json:"id"`
	Group      string   `json:"group"`
	I18nKey    string   `json:"-"`
	TitleZh    string   `json:"title_zh"`
	TitleEn    string   `json:"title_en"`
	Flags      []string `json:"flags"`
	Inverted   bool     `json:"inverted,omitempty"`
	Restart    bool     `json:"restart_required,omitempty"`
	HighImpact bool     `json:"high_impact,omitempty"`
}

// HostExperimentCatalogGroup 按界面分组聚合内置宿主实验项。
type HostExperimentCatalogGroup struct {
	ID      string                      `json:"id"`
	I18nKey string                      `json:"-"`
	TitleZh string                      `json:"title_zh"`
	TitleEn string                      `json:"title_en"`
	Items   []HostExperimentCatalogItem `json:"items"`
}

// HostExperimentCatalog 返回 4 组 28 项内置宿主实验标志真源，供原生界面与控制面共享。
func HostExperimentCatalog() []HostExperimentCatalogGroup {
	return []HostExperimentCatalogGroup{
		{ID: "featured", I18nKey: "settingsHostFlagGroupFeatured", TitleZh: "精选推荐", TitleEn: "Featured", Items: []HostExperimentCatalogItem{
			{ID: "developer_mode", Group: "featured", I18nKey: "settingsHostDevMode", TitleZh: "开发者模式", TitleEn: "Developer Mode", Flags: []string{"enable-developer-mode"}},
			{ID: "i18n", Group: "featured", I18nKey: "settingsHostI18n", TitleZh: "多语言界面", TitleEn: "Multilingual UI", Flags: []string{"enable-i18n"}},
			{ID: "native_memory", HighImpact: true, Group: "featured", I18nKey: "settingsHostNativeMemory", TitleZh: "原生记忆", TitleEn: "Native Memory", Flags: []string{"enable-native-memory", "enable-native-memory-consolidation"}},
			{ID: "cua", HighImpact: true, Group: "featured", I18nKey: "settingsHostCua", TitleZh: "CUA 桌面控制", TitleEn: "Computer Use (CUA)", Flags: []string{"enable-agy-hub-cua-macos", "enable-agy-hub-cua-windows"}, Restart: true},
		}},
		{ID: "workspace", I18nKey: "settingsHostFlagGroupWorkspace", TitleZh: "工作区与导航", TitleEn: "Workspace & Navigation", Items: []HostExperimentCatalogItem{
			{ID: "bottom_terminal", Group: "workspace", I18nKey: "settingsHostBottomTerminal", TitleZh: "底部终端", TitleEn: "Bottom Terminal", Flags: []string{"enable-bottom-terminal-panel"}},
			{ID: "file_explorer", Group: "workspace", I18nKey: "settingsHostFileExplorer", TitleZh: "文件浏览器标签", TitleEn: "File Explorer Tab", Flags: []string{"enable-file-explorer-tab"}},
			{ID: "resource_manager", Group: "workspace", I18nKey: "settingsHostResourceManager", TitleZh: "资源管理器", TitleEn: "Resource Manager", Flags: []string{"enable-resource-manager"}},
			{ID: "conversation_groups", Group: "workspace", I18nKey: "settingsHostConvoOrg", TitleZh: "对话分组", TitleEn: "Conversation Groups", Flags: []string{"enable-conversation-groups"}},
			{ID: "sidebar_inbox", Group: "workspace", I18nKey: "settingsHostSidebarInbox", TitleZh: "侧边栏收件箱模式", TitleEn: "Sidebar Inbox Mode", Flags: []string{"enable-sidebar-inbox-mode"}},
			{ID: "unified_search", Group: "workspace", I18nKey: "settingsHostUnifiedSearch", TitleZh: "统一搜索", TitleEn: "Unified Search", Flags: []string{"enable-unified-search"}},
			{ID: "open_with", Group: "workspace", I18nKey: "settingsHostOpenWith", TitleZh: "打开方式菜单", TitleEn: "Open With Menu", Flags: []string{"enable-open-with"}},
			{ID: "conversation_scoped_permissions", Group: "workspace", I18nKey: "settingsHostConvoScopedPerm", TitleZh: "会话级权限", TitleEn: "Conversation-Scoped Permissions", Flags: []string{"enable-conversation-scoped-permissions"}},
			{ID: "plugin_market_tools", Group: "workspace", I18nKey: "settingsHostPluginMarketTools", TitleZh: "插件市场工具", TitleEn: "Plugin Market Tools", Flags: []string{"enable-plugin-updates-menu", "enable-add-marketplace", "enable-customizations-header-add-menu"}},
		}},
		{ID: "editing", I18nKey: "settingsHostFlagGroupEditing", TitleZh: "编辑与交互", TitleEn: "Editing & Interaction", Items: []HostExperimentCatalogItem{
			{ID: "response_language", Group: "editing", I18nKey: "settingsHostResponseLanguage", TitleZh: "回复语言", TitleEn: "Response Language", Flags: []string{"enable-response-language"}},
			{ID: "queued_messages", Group: "editing", I18nKey: "settingsHostQueuedMessages", TitleZh: "排队消息重设计", TitleEn: "Queued Messages Redesign", Flags: []string{"enable-queued-messages-redesign"}},
			{ID: "dictation_rework", Group: "editing", I18nKey: "settingsHostDictationRework", TitleZh: "语音听写重做", TitleEn: "Dictation Rework", Flags: []string{"enable-dictation-rework"}},
			{ID: "input_draft_persistence", Group: "editing", I18nKey: "settingsHostInputDraftPersistence", TitleZh: "输入草稿持久化", TitleEn: "Input Draft Persistence", Flags: []string{"enable-input-draft-persistence"}},
			{ID: "paste_snippet", Group: "editing", I18nKey: "settingsHostPasteSnippet", TitleZh: "粘贴文本转片段", TitleEn: "Paste Text as Snippet", Flags: []string{"enable-paste-text-as-snippet"}},
			{ID: "input_autocomplete", Group: "editing", I18nKey: "settingsHostInputAutocomplete", TitleZh: "输入自动补全", TitleEn: "Input Autocomplete", Flags: []string{"enable-input-autocomplete"}},
			{ID: "artifact_width", Group: "editing", I18nKey: "settingsHostArtifactWidth", TitleZh: "产物宽度配置", TitleEn: "Artifact Width Configuration", Flags: []string{"configure-artifact-width"}},
			{ID: "markdown_virtualize", Group: "editing", I18nKey: "settingsHostMarkdownVirtualize", TitleZh: "Markdown 长文档虚拟化", TitleEn: "Markdown Virtualization", Flags: []string{"markdown-virtualize-long-documents"}},
			{ID: "markdown_image_autoload", Group: "editing", I18nKey: "settingsHostMarkdownImageAutoload", TitleZh: "Markdown 外链图片自动加载", TitleEn: "Markdown External Image Autoload", Flags: []string{"markdown-external-image-autoload"}},
			{ID: "hide_upgrade_prompts", Group: "editing", I18nKey: "settingsHostHideUpgradePrompts", TitleZh: "隐藏模型选择器升级提示", TitleEn: "Hide Model Upgrade Prompts", Flags: []string{"enable-model-selector-upgrade-prompts"}, Inverted: true},
		}},
		{ID: "browser_remote", I18nKey: "settingsHostFlagGroupBrowserRemote", TitleZh: "浏览器与远程", TitleEn: "Browser & Remote", Items: []HostExperimentCatalogItem{
			{ID: "chrome_cookie_import", Group: "browser_remote", I18nKey: "settingsHostChromeCookie", TitleZh: "Chrome Cookie 导入", TitleEn: "Chrome Cookie Import", Flags: []string{"enable-browser-chrome-cookie-import"}},
			{ID: "browser_webmcp", Group: "browser_remote", I18nKey: "settingsHostBrowserWebMcp", TitleZh: "浏览器子代理 WebMCP", TitleEn: "Browser Subagent WebMCP", Flags: []string{"enable-browser-subagent-webmcp"}},
			{ID: "browser_inline_pdf", Group: "browser_remote", I18nKey: "settingsHostBrowserInlinePdf", TitleZh: "浏览器子代理内联 PDF", TitleEn: "Browser Subagent Inline PDF", Flags: []string{"enable-browser-subagent-inline-pdf"}},
			{ID: "remote_browser_stream", HighImpact: true, Group: "browser_remote", I18nKey: "settingsHostRemoteBrowserStream", TitleZh: "远程浏览器流", TitleEn: "Remote Browser Stream", Flags: []string{"remote-control-setting-enabled", "enable-remote-control-hub-browser-stream", "enable-desktop-remote-control-federation", "remote-control-session-visibility"}},
			{ID: "external_agent_migration", HighImpact: true, Group: "browser_remote", I18nKey: "settingsHostExternalMigration", TitleZh: "外部代理迁移", TitleEn: "External Agent Migration", Flags: []string{"enable-external-agent-migration"}},
		}},
	}
}

// FindHostExperimentItem 按内置项 ID 或任一底层标志名查找内置实验定义。
func FindHostExperimentItem(idOrFlag string) (HostExperimentCatalogItem, bool) {
	needle := strings.ToLower(strings.TrimSpace(idOrFlag))
	if needle == "" {
		return HostExperimentCatalogItem{}, false
	}
	for _, g := range HostExperimentCatalog() {
		for _, item := range g.Items {
			if strings.ToLower(item.ID) == needle {
				return item, true
			}
			for _, f := range item.Flags {
				if strings.ToLower(f) == needle {
					return item, true
				}
			}
		}
	}
	return HostExperimentCatalogItem{}, false
}

// IsEnabled 判断内置实验项在当前配置下是否全部满足期望覆写值。
func (i HostExperimentCatalogItem) IsEnabled(cfg HostExperimentsConfig) bool {
	if !cfg.Enabled {
		return false
	}
	expected := !i.Inverted
	for _, key := range i.Flags {
		if value, ok := cfg.Overrides[key]; !ok || value != expected {
			return false
		}
	}
	return true
}

// HostExperimentsConfig 控制本地网关对宿主 /v1internal:listExperiments 响应的实验标志覆写规则。
type HostExperimentsConfig struct {
	Enabled   bool            `json:"enabled"`
	Overrides map[string]bool `json:"overrides,omitempty"`
}

// HostExperimentChange 只记录实际修改过的布尔值。新增标志没有上游原值。
type HostExperimentChange struct {
	Name   string `json:"name"`
	Source string `json:"source"`
	From   *bool  `json:"from"`
	To     bool   `json:"to"`
	Added  bool   `json:"added"`
}

// HostExperimentsStatus 区分当前保存的配置和最近一次请求的实际改写。
type HostExperimentsStatus struct {
	RelayProxyRunning     bool                   `json:"relay_proxy_running"`
	Enabled               bool                   `json:"enabled"`
	ActiveOverrideCount   int                    `json:"active_override_count"`
	SavedOverrides        map[string]bool        `json:"saved_overrides,omitempty"`
	InterceptCount        int64                  `json:"intercept_count"`
	LastInterceptedAtMs   int64                  `json:"last_intercepted_at_ms"`
	LastAppliedCount      int                    `json:"last_applied_count"`
	LastChanges           []HostExperimentChange `json:"last_changes"`
	LastUpstreamFlagCount int                    `json:"last_upstream_flag_count"`
	LastClientSource      string                 `json:"last_client_source,omitempty"`
	LastError             string                 `json:"last_error,omitempty"`
}

func (status HostExperimentsStatus) WithExperimentConfig(cfg HostExperimentsConfig) HostExperimentsStatus {
	status.Enabled = cfg.Enabled
	status.SavedOverrides = maps.Clone(cfg.Overrides)
	if status.LastChanges == nil {
		status.LastChanges = []HostExperimentChange{}
	}
	status.ActiveOverrideCount = 0
	if cfg.Enabled {
		status.ActiveOverrideCount = len(cfg.Overrides)
	}
	return status
}

// IsValidHostExperimentFlagName 校验实验标志名是否为受支持的合法标识符。
func IsValidHostExperimentFlagName(name string) bool {
	return hostExperimentFlagPattern.MatchString(name)
}

// NormalizeHostExperimentsConfig 校验并规范化宿主实验标志覆写配置，非法键名或超限时返回明确错误。
func NormalizeHostExperimentsConfig(cfg HostExperimentsConfig) (HostExperimentsConfig, error) {
	if len(cfg.Overrides) == 0 {
		cfg.Overrides = nil
		return cfg, nil
	}
	normalized := make(map[string]bool, len(cfg.Overrides))
	for rawKey, val := range cfg.Overrides {
		key := strings.TrimSpace(rawKey)
		if key == "" {
			return cfg, fmt.Errorf("实验标志名不能为空")
		}
		if !IsValidHostExperimentFlagName(key) {
			return cfg, fmt.Errorf("实验标志名 %q 格式无效，仅支持字母、数字、点、下划线和连字符", key)
		}
		normalized[key] = val
	}
	if len(normalized) > MaxHostExperimentOverrides {
		return cfg, fmt.Errorf("实验标志覆写数量不能超过 %d 项", MaxHostExperimentOverrides)
	}
	if len(normalized) == 0 {
		cfg.Overrides = nil
		return cfg, nil
	}
	cfg.Overrides = normalized
	return cfg, nil
}

// SanitizeHostExperimentsConfig 在读取磁盘历史配置时清洗异常字段，避免损坏配置阻断启动。
func SanitizeHostExperimentsConfig(cfg HostExperimentsConfig) HostExperimentsConfig {
	if len(cfg.Overrides) == 0 {
		cfg.Overrides = nil
		return cfg
	}
	sanitized := make(map[string]bool, min(len(cfg.Overrides), MaxHostExperimentOverrides))
	for rawKey, val := range cfg.Overrides {
		key := strings.TrimSpace(rawKey)
		if !IsValidHostExperimentFlagName(key) {
			continue
		}
		sanitized[key] = val
		if len(sanitized) >= MaxHostExperimentOverrides {
			break
		}
	}
	if len(sanitized) == 0 {
		cfg.Overrides = nil
		return cfg
	}
	cfg.Overrides = sanitized
	return cfg
}
