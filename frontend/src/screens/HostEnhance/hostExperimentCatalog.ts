import type { I18nKey } from '../../i18n/types';
import type { HostExperimentsConfig } from '../../types/ipc';

export type HostExperimentGroup = 'workflow' | 'browser_ui' | 'advanced';

export interface HostExperimentPreset {
  id: string;
  group: HostExperimentGroup;
  flags: readonly string[];
  applyValue: boolean;
  titleKey: I18nKey;
  descKey: I18nKey;
  requiresRestart?: boolean;
  macOSOnly?: boolean;
  experimental?: boolean;
  developer?: boolean;
}

export interface NormalizedHostExperimentsConfig {
  enabled: boolean;
  overrides: Record<string, boolean>;
}

const FLAG_KEY_RE = /^[a-zA-Z0-9][a-zA-Z0-9._-]{0,127}$/;

export const HOST_EXPERIMENT_GROUPS: readonly { id: HostExperimentGroup; titleKey: I18nKey }[] = [
  { id: 'workflow', titleKey: 'hostExpGroupWorkflow' },
  { id: 'browser_ui', titleKey: 'hostExpGroupBrowserUi' },
  { id: 'advanced', titleKey: 'hostExpGroupAdvanced' },
];

export const HOST_EXPERIMENT_PRESETS: readonly HostExperimentPreset[] = [
  {
    id: 'conversation_forking',
    group: 'workflow',
    flags: [
      'enable-conversation-forking',
      'enable-fork-at-historical-step',
      'enable-fork-in-new-worktree',
    ],
    applyValue: true,
    titleKey: 'hostExpPresetConversationForkingTitle',
    descKey: 'hostExpPresetConversationForkingDesc',
  },
  {
    id: 'conversation_groups',
    group: 'workflow',
    flags: ['enable-conversation-groups'],
    applyValue: true,
    titleKey: 'hostExpPresetConversationGroupsTitle',
    descKey: 'hostExpPresetConversationGroupsDesc',
  },
  {
    id: 'move_conversation_to_project',
    group: 'workflow',
    flags: ['enable-move-conversation-to-project'],
    applyValue: true,
    titleKey: 'hostExpPresetMoveConversationToProjectTitle',
    descKey: 'hostExpPresetMoveConversationToProjectDesc',
  },
  {
    id: 'bottom_terminal',
    group: 'workflow',
    flags: ['enable-bottom-terminal-panel'],
    applyValue: true,
    titleKey: 'hostExpPresetBottomTerminalTitle',
    descKey: 'hostExpPresetBottomTerminalDesc',
  },
  {
    id: 'file_explorer_tab',
    group: 'workflow',
    flags: ['enable-file-explorer-tab'],
    applyValue: true,
    titleKey: 'hostExpPresetFileExplorerTabTitle',
    descKey: 'hostExpPresetFileExplorerTabDesc',
  },
  {
    id: 'resource_manager',
    group: 'workflow',
    flags: ['enable-resource-manager'],
    applyValue: true,
    titleKey: 'hostExpPresetResourceManagerTitle',
    descKey: 'hostExpPresetResourceManagerDesc',
  },
  {
    id: 'pane_selection_actions',
    group: 'browser_ui',
    flags: ['enable-pane-selection-actions'],
    applyValue: true,
    titleKey: 'hostExpPresetPaneSelectionActionsTitle',
    descKey: 'hostExpPresetPaneSelectionActionsDesc',
  },
  {
    id: 'paste_text_as_snippet',
    group: 'browser_ui',
    flags: ['enable-paste-text-as-snippet'],
    applyValue: true,
    titleKey: 'hostExpPresetPasteTextAsSnippetTitle',
    descKey: 'hostExpPresetPasteTextAsSnippetDesc',
  },
  {
    id: 'configure_artifact_width',
    group: 'browser_ui',
    flags: ['configure-artifact-width'],
    applyValue: true,
    titleKey: 'hostExpPresetConfigureArtifactWidthTitle',
    descKey: 'hostExpPresetConfigureArtifactWidthDesc',
  },
  {
    id: 'open_with',
    group: 'browser_ui',
    flags: ['enable-open-with'],
    applyValue: true,
    titleKey: 'hostExpPresetOpenWithTitle',
    descKey: 'hostExpPresetOpenWithDesc',
  },
  {
    id: 'chrome_cookie_import',
    group: 'browser_ui',
    flags: ['enable-browser-chrome-cookie-import'],
    applyValue: true,
    titleKey: 'hostExpPresetChromeCookieImportTitle',
    descKey: 'hostExpPresetChromeCookieImportDesc',
  },
  {
    id: 'browser_site_data_controls',
    group: 'browser_ui',
    flags: ['enable-browser-site-data-controls'],
    applyValue: true,
    titleKey: 'hostExpPresetBrowserSiteDataControlsTitle',
    descKey: 'hostExpPresetBrowserSiteDataControlsDesc',
  },
  {
    id: 'hide_upgrade_prompts',
    group: 'browser_ui',
    flags: ['enable-model-selector-upgrade-prompts'],
    applyValue: false,
    titleKey: 'hostExpPresetHideUpgradePromptsTitle',
    descKey: 'hostExpPresetHideUpgradePromptsDesc',
  },
  {
    id: 'disable_holiday_frost',
    group: 'browser_ui',
    flags: ['enable-holiday-frost'],
    applyValue: false,
    titleKey: 'hostExpPresetDisableHolidayFrostTitle',
    descKey: 'hostExpPresetDisableHolidayFrostDesc',
  },
  {
    id: 'computer_use_macos',
    group: 'advanced',
    flags: ['enable-agy-hub-cua-macos'],
    applyValue: true,
    titleKey: 'hostExpPresetComputerUseMacOSTitle',
    descKey: 'hostExpPresetComputerUseMacOSDesc',
    requiresRestart: true,
    macOSOnly: true,
  },
  {
    id: 'swarm_raw_tab',
    group: 'advanced',
    flags: ['enable-swarm-raw-tab'],
    applyValue: true,
    titleKey: 'hostExpPresetSwarmRawTabTitle',
    descKey: 'hostExpPresetSwarmRawTabDesc',
    experimental: true,
  },
  {
    id: 'input_autocomplete',
    group: 'advanced',
    flags: ['enable-input-autocomplete'],
    applyValue: true,
    titleKey: 'hostExpPresetInputAutocompleteTitle',
    descKey: 'hostExpPresetInputAutocompleteDesc',
    experimental: true,
  },
  {
    id: 'developer_mode',
    group: 'advanced',
    flags: ['enable-developer-mode'],
    applyValue: true,
    titleKey: 'hostExpPresetDeveloperModeTitle',
    descKey: 'hostExpPresetDeveloperModeDesc',
    developer: true,
  },
];

export function normalizeHostExperimentsConfig(
  cfg?: HostExperimentsConfig | null,
): NormalizedHostExperimentsConfig {
  const overrides: Record<string, boolean> = {};
  if (cfg?.overrides) {
    for (const [k, v] of Object.entries(cfg.overrides)) {
      const trimmed = k.trim();
      if (trimmed) {
        overrides[trimmed] = Boolean(v);
      }
    }
  }
  return {
    enabled: Boolean(cfg?.enabled),
    overrides,
  };
}

export function isPresetEnabled(
  overrides: Record<string, boolean>,
  preset: HostExperimentPreset,
): boolean {
  return preset.flags.every((flag) => overrides[flag] === preset.applyValue);
}

export function togglePresetOverride(
  config: NormalizedHostExperimentsConfig,
  preset: HostExperimentPreset,
  nextOn: boolean,
): NormalizedHostExperimentsConfig {
  const nextOverrides = { ...config.overrides };
  if (nextOn) {
    for (const flag of preset.flags) {
      nextOverrides[flag] = preset.applyValue;
    }
    return {
      enabled: true,
      overrides: nextOverrides,
    };
  }
  for (const flag of preset.flags) {
    delete nextOverrides[flag];
  }
  return {
    enabled: config.enabled,
    overrides: nextOverrides,
  };
}

export function extractCustomFlagEntries(
  overrides: Record<string, boolean>,
): Array<{ key: string; value: boolean }> {
  const activePresetFlags = new Set<string>();
  for (const preset of HOST_EXPERIMENT_PRESETS) {
    if (isPresetEnabled(overrides, preset)) {
      for (const flag of preset.flags) {
        activePresetFlags.add(flag);
      }
    }
  }
  return Object.entries(overrides)
    .filter(([key]) => !activePresetFlags.has(key))
    .sort(([a], [b]) => a.localeCompare(b))
    .map(([key, value]) => ({ key, value }));
}

export function validateCustomFlagKey(
  raw: string,
): { ok: true; key: string } | { ok: false; reason: 'empty' | 'invalid' } {
  const key = raw.trim();
  if (!key) {
    return { ok: false, reason: 'empty' };
  }
  if (!FLAG_KEY_RE.test(key)) {
    return { ok: false, reason: 'invalid' };
  }
  return { ok: true, key };
}
