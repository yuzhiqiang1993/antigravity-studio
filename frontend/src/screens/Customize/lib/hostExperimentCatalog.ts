import type { AppConfig } from '../../../types';
import type { HostExperimentsConfig } from '../../../types/ipc';
import type { I18nKey } from '../../../i18n';

type HostExperimentGroupId = 'featured' | 'workspace' | 'editing' | 'browserRemote';

export type HostExperimentIconId =
  | 'flask'
  | 'languages'
  | 'palette'
  | 'cua'
  | 'cookie'
  | 'terminal'
  | 'folderTree'
  | 'fileDiff'
  | 'activity'
  | 'folderInput'
  | 'inbox'
  | 'search'
  | 'externalLink'
  | 'save'
  | 'fileCode'
  | 'sparkles'
  | 'moveHorizontal'
  | 'scrollText'
  | 'eyeOff'
  | 'blocks'
  | 'fileText'
  | 'cast'
  | 'import';

export interface HostExperimentItem {
  id: string;
  group: HostExperimentGroupId;
  flags: readonly string[];
  /** 开启该开关时写入的值，默认为 true；减噪类反向开关设为 false。 */
  applyValue?: boolean;
  icon: HostExperimentIconId;
  titleKey: I18nKey;
  descKey: I18nKey;
  requiresRestart?: boolean;
}

export interface HostExperimentGroup {
  id: HostExperimentGroupId;
  titleKey: I18nKey;
  items: readonly HostExperimentItem[];
}

/** 面向已接管代理的 Antigravity App（2.42+）的精选实验开关清单。 */
export const HOST_EXPERIMENT_ITEMS: readonly HostExperimentItem[] = [
  // 常用推荐（4 项 2×2 对称置顶）
  {
    id: 'developer-mode',
    group: 'featured',
    flags: ['enable-developer-mode'],
    icon: 'flask',
    titleKey: 'settingsHostDevModeTitle',
    descKey: 'settingsHostDevModeDesc',
  },
  {
    id: 'native-i18n',
    group: 'featured',
    flags: ['enable-i18n'],
    icon: 'languages',
    titleKey: 'settingsHostI18nTitle',
    descKey: 'settingsHostI18nDesc',
  },
  {
    id: 'plugin-themes',
    group: 'featured',
    flags: ['enable-plugin-themes'],
    icon: 'palette',
    titleKey: 'settingsHostPluginThemesTitle',
    descKey: 'settingsHostPluginThemesDesc',
  },
  {
    id: 'computer-use',
    group: 'featured',
    flags: ['enable-agy-hub-cua-macos', 'enable-agy-hub-cua-windows'],
    icon: 'cua',
    titleKey: 'settingsHostCuaTitle',
    descKey: 'settingsHostCuaDesc',
    requiresRestart: true,
  },

  // 界面与会话（8 项）
  {
    id: 'bottom-terminal',
    group: 'workspace',
    flags: ['enable-bottom-terminal-panel'],
    icon: 'terminal',
    titleKey: 'settingsHostBottomTerminalTitle',
    descKey: 'settingsHostBottomTerminalDesc',
  },
  {
    id: 'file-explorer',
    group: 'workspace',
    flags: ['enable-file-explorer-tab'],
    icon: 'folderTree',
    titleKey: 'settingsHostFileExplorerTitle',
    descKey: 'settingsHostFileExplorerDesc',
  },
  {
    id: 'enhanced-file-viewer',
    group: 'workspace',
    flags: ['enable-enhanced-file-viewer'],
    icon: 'fileDiff',
    titleKey: 'settingsHostEnhancedFileViewerTitle',
    descKey: 'settingsHostEnhancedFileViewerDesc',
  },
  {
    id: 'resource-manager',
    group: 'workspace',
    flags: ['enable-resource-manager'],
    icon: 'activity',
    titleKey: 'settingsHostResourceManagerTitle',
    descKey: 'settingsHostResourceManagerDesc',
  },
  {
    id: 'conversation-organization',
    group: 'workspace',
    flags: ['enable-conversation-groups', 'enable-move-conversation-to-project'],
    icon: 'folderInput',
    titleKey: 'settingsHostConvoOrgTitle',
    descKey: 'settingsHostConvoOrgDesc',
  },
  {
    id: 'sidebar-inbox',
    group: 'workspace',
    flags: ['enable-sidebar-inbox-mode', 'enable-sidebar-redesign'],
    icon: 'inbox',
    titleKey: 'settingsHostSidebarInboxTitle',
    descKey: 'settingsHostSidebarInboxDesc',
  },
  {
    id: 'unified-search',
    group: 'workspace',
    flags: ['enable-unified-search'],
    icon: 'search',
    titleKey: 'settingsHostUnifiedSearchTitle',
    descKey: 'settingsHostUnifiedSearchDesc',
  },
  {
    id: 'open-with',
    group: 'workspace',
    flags: ['enable-open-with'],
    icon: 'externalLink',
    titleKey: 'settingsHostOpenWithTitle',
    descKey: 'settingsHostOpenWithDesc',
  },

  // 输入与体验（6 项）
  {
    id: 'input-draft-persistence',
    group: 'editing',
    flags: ['enable-input-draft-persistence'],
    icon: 'save',
    titleKey: 'settingsHostInputDraftPersistenceTitle',
    descKey: 'settingsHostInputDraftPersistenceDesc',
  },
  {
    id: 'paste-snippet',
    group: 'editing',
    flags: ['enable-paste-text-as-snippet'],
    icon: 'fileCode',
    titleKey: 'settingsHostPasteSnippetTitle',
    descKey: 'settingsHostPasteSnippetDesc',
  },
  {
    id: 'input-autocomplete',
    group: 'editing',
    flags: ['enable-input-autocomplete'],
    icon: 'sparkles',
    titleKey: 'settingsHostInputAutocompleteTitle',
    descKey: 'settingsHostInputAutocompleteDesc',
  },
  {
    id: 'configure-artifact-width',
    group: 'editing',
    flags: ['configure-artifact-width'],
    icon: 'moveHorizontal',
    titleKey: 'settingsHostArtifactWidthTitle',
    descKey: 'settingsHostArtifactWidthDesc',
  },
  {
    id: 'markdown-virtualize',
    group: 'editing',
    flags: ['markdown-virtualize-long-documents'],
    icon: 'scrollText',
    titleKey: 'settingsHostMarkdownVirtualizeTitle',
    descKey: 'settingsHostMarkdownVirtualizeDesc',
  },
  {
    id: 'hide-upgrade-prompts',
    group: 'editing',
    flags: ['enable-model-selector-upgrade-prompts'],
    applyValue: false,
    icon: 'eyeOff',
    titleKey: 'settingsHostHideUpgradePromptsTitle',
    descKey: 'settingsHostHideUpgradePromptsDesc',
  },

  // 浏览器与迁移（5 项）
  {
    id: 'chrome-cookie-import',
    group: 'browserRemote',
    flags: ['enable-browser-chrome-cookie-import'],
    icon: 'cookie',
    titleKey: 'settingsHostChromeCookieTitle',
    descKey: 'settingsHostChromeCookieDesc',
  },
  {
    id: 'browser-webmcp',
    group: 'browserRemote',
    flags: ['enable-browser-subagent-webmcp'],
    icon: 'blocks',
    titleKey: 'settingsHostBrowserWebMcpTitle',
    descKey: 'settingsHostBrowserWebMcpDesc',
  },
  {
    id: 'browser-inline-pdf',
    group: 'browserRemote',
    flags: ['enable-browser-subagent-inline-pdf'],
    icon: 'fileText',
    titleKey: 'settingsHostBrowserInlinePdfTitle',
    descKey: 'settingsHostBrowserInlinePdfDesc',
  },
  {
    id: 'remote-browser-stream',
    group: 'browserRemote',
    flags: ['remote-control-setting-enabled', 'enable-remote-control-hub-browser-stream'],
    icon: 'cast',
    titleKey: 'settingsHostRemoteBrowserStreamTitle',
    descKey: 'settingsHostRemoteBrowserStreamDesc',
  },
  {
    id: 'external-agent-migration',
    group: 'browserRemote',
    flags: ['enable-external-agent-migration'],
    icon: 'import',
    titleKey: 'settingsHostExternalMigrationTitle',
    descKey: 'settingsHostExternalMigrationDesc',
  },
];

export const HOST_EXPERIMENT_GROUPS: readonly HostExperimentGroup[] = [
  {
    id: 'featured',
    titleKey: 'settingsHostFlagGroupFeatured',
    items: HOST_EXPERIMENT_ITEMS.filter((item) => item.group === 'featured'),
  },
  {
    id: 'workspace',
    titleKey: 'settingsHostFlagGroupWorkspace',
    items: HOST_EXPERIMENT_ITEMS.filter((item) => item.group === 'workspace'),
  },
  {
    id: 'editing',
    titleKey: 'settingsHostFlagGroupEditing',
    items: HOST_EXPERIMENT_ITEMS.filter((item) => item.group === 'editing'),
  },
  {
    id: 'browserRemote',
    titleKey: 'settingsHostFlagGroupBrowserRemote',
    items: HOST_EXPERIMENT_ITEMS.filter((item) => item.group === 'browserRemote'),
  },
];

export function isHostExperimentItemEnabled(
  config: AppConfig | null,
  item: HostExperimentItem,
): boolean {
  const exp = config?.host_experiments;
  const expected = item.applyValue ?? true;
  return Boolean(exp?.enabled && item.flags.every((flag) => exp.overrides?.[flag] === expected));
}

export function buildNextHostExperimentsConfig(
  config: AppConfig | null,
  item: HostExperimentItem,
  next: boolean,
): HostExperimentsConfig {
  return buildBatchHostExperimentsConfig(config, [item], next);
}

export function buildBatchHostExperimentsConfig(
  config: AppConfig | null,
  items: readonly HostExperimentItem[],
  next: boolean,
): HostExperimentsConfig {
  const current = config?.host_experiments;
  const overrides: Record<string, boolean> =
    current?.enabled && current.overrides ? { ...current.overrides } : {};
  for (const item of items) {
    const targetValue = item.applyValue ?? true;
    for (const flag of item.flags) {
      if (next) {
        overrides[flag] = targetValue;
      } else {
        delete overrides[flag];
      }
    }
  }
  return {
    enabled: Object.keys(overrides).length > 0,
    overrides,
  };
}

export function matchesHostExperimentQuery(
  item: HostExperimentItem,
  rawQuery: string,
  title: string,
  description: string,
): boolean {
  const q = rawQuery.trim().toLowerCase();
  if (!q) return true;
  if (title.toLowerCase().includes(q) || description.toLowerCase().includes(q)) {
    return true;
  }
  return item.flags.some((flag) => flag.toLowerCase().includes(q));
}
