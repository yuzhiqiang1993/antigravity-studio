import React, { useEffect, useState } from 'react';
import { Check, Plus, RotateCcw, SlidersHorizontal } from 'lucide-react';
import { clsx } from 'clsx';
import { useTranslation } from '../../i18n';
import type { ComposerHUDConfig } from '../../types/ipc';
import {
  PROMPT_OPTIMIZE_CUSTOM_PROMPT_MAX_RUNES,
  countOptimizeContextSources,
  hasCustomOptimizePreferences,
  isOptimizeHistoryEnabled,
  isOptimizeRulesEnabled,
  isOptimizeWorkspaceEnabled,
  normalizeOptimizeCustomPrompt,
} from '../../domain/host/cdpLogic';
import {
  OPTIMIZE_SCENE_PRESETS,
  isDefaultOptimizePromptText,
  isOptimizePresetActive,
  resolveDefaultOptimizePrompt,
  resolveEditableOptimizePrompt,
  resolveOptimizePresetInstruction,
  resolveOptimizePresetLabel,
  serializeOptimizePromptForSave,
  toggleOptimizePresetInPrompt,
} from '../../domain/host/optimizePresets';
import { normalizeOptimizeShortcut } from '../../domain/host/optimizeShortcut';
import { StudioButton } from '../ui/StudioButton';
import { StudioDialogScaffold } from '../ui/StudioDialogScaffold';
import { StudioSwitch } from '../ui/StudioSwitch';
import { HostOptimizeShortcutRow } from './HostOptimizeShortcutRow';

export type SaveComposerConfigPatch = (patch: Partial<ComposerHUDConfig>) => void | Promise<boolean | void>;

interface OptimizeSettingsDraft {
  customPrompt: string;
  shortcut: string;
  includeWorkspace: boolean;
  includeRules: boolean;
  includeHistory: boolean;
}

function readOptimizeSettingsDraft(config: ComposerHUDConfig, language: string): OptimizeSettingsDraft {
  return {
    customPrompt: resolveEditableOptimizePrompt(config.optimize_custom_prompt, language),
    shortcut: normalizeOptimizeShortcut(config.optimize_shortcut),
    includeWorkspace: isOptimizeWorkspaceEnabled(config),
    includeRules: isOptimizeRulesEnabled(config),
    includeHistory: isOptimizeHistoryEnabled(config),
  };
}

/** 生成提示词优化设置的紧凑状态摘要。 */
export function buildOptimizeSettingsSummaryMeta(
  config: ComposerHUDConfig,
  customLabel: string,
  plainLabel: string,
  formatContextCount: (count: number) => string,
  defaultLabel?: string,
): string {
  const parts: string[] = [];
  if (normalizeOptimizeCustomPrompt(config.optimize_custom_prompt)) {
    parts.push(customLabel);
  } else if (defaultLabel) {
    parts.push(defaultLabel);
  }
  const ctxCount = countOptimizeContextSources(config);
  parts.push(ctxCount > 0 ? formatContextCount(ctxCount) : plainLabel);
  return parts.join(' · ');
}

interface HostOptimizeSettingsDialogProps {
  config: ComposerHUDConfig;
  isSavingConfig: boolean;
  onSaveConfigPatch: SaveComposerConfigPatch;
  onDismiss: () => void;
}

function useOptimizeSettingsDraft(config: ComposerHUDConfig, language: string) {
  const savedCustomPrompt = normalizeOptimizeCustomPrompt(config.optimize_custom_prompt);
  const savedShortcut = normalizeOptimizeShortcut(config.optimize_shortcut);
  const savedWorkspace = isOptimizeWorkspaceEnabled(config);
  const savedRules = isOptimizeRulesEnabled(config);
  const savedHistory = isOptimizeHistoryEnabled(config);
  const [draft, setDraft] = useState<OptimizeSettingsDraft>(() => readOptimizeSettingsDraft(config, language));

  useEffect(() => {
    setDraft(readOptimizeSettingsDraft(config, language));
  }, [
    config.optimize_custom_prompt,
    config.optimize_shortcut,
    config.optimize_disable_workspace,
    config.optimize_include_rules,
    config.optimize_disable_history,
    language,
  ]);

  const serializedDraftPrompt = serializeOptimizePromptForSave(draft.customPrompt);
  const normalizedDraftShortcut = normalizeOptimizeShortcut(draft.shortcut);
  const charCount = Array.from(draft.customPrompt.replace(/\r\n?/g, '\n')).length;
  const isDirty = serializedDraftPrompt !== savedCustomPrompt
    || normalizedDraftShortcut !== savedShortcut
    || draft.includeWorkspace !== savedWorkspace
    || draft.includeRules !== savedRules
    || draft.includeHistory !== savedHistory;
  const hasAnyCustom = serializedDraftPrompt !== ''
    || normalizedDraftShortcut !== ''
    || !draft.includeWorkspace
    || draft.includeRules
    || !draft.includeHistory;

  const toPatch = (next: OptimizeSettingsDraft): Partial<ComposerHUDConfig> => ({
    optimize_custom_prompt: serializeOptimizePromptForSave(next.customPrompt),
    optimize_shortcut: normalizeOptimizeShortcut(next.shortcut),
    optimize_disable_workspace: !next.includeWorkspace,
    optimize_include_rules: next.includeRules,
    optimize_disable_history: !next.includeHistory,
  });

  return { draft, setDraft, charCount, isDirty, hasAnyCustom, toPatch };
}

function OptimizeScenePresetChips({
  customPrompt,
  disabled,
  onToggle,
}: {
  customPrompt: string;
  disabled: boolean;
  onToggle: (nextPrompt: string) => void;
}) {
  const { s, language } = useTranslation();
  return (
    <div className="flex flex-col gap-1.5 pt-1">
      <span className="text-[11px] font-medium text-[var(--studio-text-secondary)]">
        {s.composerHudOptimizePresetsLabel}
      </span>
      <div className="grid grid-cols-2 gap-1.5 sm:grid-cols-3">
        {OPTIMIZE_SCENE_PRESETS.map((preset) => {
          const active = isOptimizePresetActive(customPrompt, preset);
          const label = resolveOptimizePresetLabel(preset, language);
          const tip = resolveOptimizePresetInstruction(preset, language);
          return (
            <button
              key={preset.id}
              type="button"
              data-optimize-preset={preset.id}
              aria-pressed={active}
              title={tip}
              disabled={disabled}
              onClick={() => onToggle(toggleOptimizePresetInPrompt(customPrompt, preset, language))}
              className={clsx(
                'inline-flex h-7 cursor-pointer items-center justify-center gap-1 rounded-lg border px-2 text-[11.5px] font-medium transition-colors disabled:cursor-not-allowed disabled:opacity-45',
                active
                  ? 'border-[var(--studio-badge-active-border)] bg-[var(--studio-badge-active-bg)] text-[var(--studio-badge-active-fg)] hover:bg-[var(--studio-badge-active-hover-bg)]'
                  : 'border-[var(--md-sys-color-outline-variant)]/85 bg-[var(--md-sys-color-surface)] text-[var(--studio-text-secondary)] hover:border-[var(--md-sys-color-outline)] hover:bg-[var(--md-sys-color-surface-container-high)] hover:text-[var(--studio-text-primary)]',
              )}
            >
              {active ? <Check size={11.5} className="shrink-0" /> : <Plus size={11.5} className="shrink-0 opacity-65" />}
              <span className="truncate">{label}</span>
            </button>
          );
        })}
      </div>
    </div>
  );
}

function OptimizeContextSwitchesSection({
  draft,
  disabled,
  onChange,
}: {
  draft: OptimizeSettingsDraft;
  disabled: boolean;
  onChange: (patch: Partial<OptimizeSettingsDraft>) => void;
}) {
  const { s } = useTranslation();
  return (
    <section className="flex flex-col gap-2.5 border-t border-[var(--md-sys-color-outline-variant)]/55 pt-3.5">
      <h4 className="text-[12.5px] font-semibold text-[var(--studio-text-primary)]">
        {s.composerHudOptimizeContextSectionTitle}
      </h4>

      <div className="flex flex-col divide-y divide-[var(--md-sys-color-outline-variant)]/45 rounded-xl border border-[var(--md-sys-color-outline-variant)]/75 bg-[var(--md-sys-color-surface-container-low)]/55 px-3.5">
        <div className="py-2.5">
          <StudioSwitch
            label={s.composerHudOptimizeContextWorkspaceLabel}
            ariaLabel={s.composerHudOptimizeContextWorkspaceLabel}
            description={s.composerHudOptimizeContextWorkspaceDesc}
            className="w-full"
            checked={draft.includeWorkspace}
            disabled={disabled}
            onChange={(checked) => onChange({ includeWorkspace: checked })}
          />
        </div>
        <div className="py-2.5">
          <StudioSwitch
            label={s.composerHudOptimizeContextRulesLabel}
            ariaLabel={s.composerHudOptimizeContextRulesLabel}
            description={s.composerHudOptimizeContextRulesDesc}
            className="w-full"
            checked={draft.includeRules}
            disabled={disabled}
            onChange={(checked) => onChange({ includeRules: checked })}
          />
        </div>
        <div className="py-2.5">
          <StudioSwitch
            label={s.composerHudOptimizeContextHistoryLabel}
            ariaLabel={s.composerHudOptimizeContextHistoryLabel}
            description={s.composerHudOptimizeContextHistoryDesc}
            className="w-full"
            checked={draft.includeHistory}
            disabled={disabled}
            onChange={(checked) => onChange({ includeHistory: checked })}
          />
        </div>
      </div>

      <p className="text-[11px] leading-relaxed text-[var(--studio-text-muted)]">
        {s.composerHudOptimizeContextFallbackHint}
      </p>
    </section>
  );
}

/** 提示词优化自定义指令与可选上下文配置正文（支持弹窗与静态渲染测试复用）。 */
export const HostOptimizeSettingsDialogBody: React.FC<{
  draft: OptimizeSettingsDraft;
  charCount: number;
  disabled: boolean;
  recordingShortcut?: boolean;
  onRecordingShortcutChange?: (recording: boolean) => void;
  onChange: (patch: Partial<OptimizeSettingsDraft>) => void;
}> = ({
  draft,
  charCount,
  disabled,
  recordingShortcut = false,
  onRecordingShortcutChange,
  onChange,
}) => {
  const { s, language } = useTranslation();
  const limit = PROMPT_OPTIMIZE_CUSTOM_PROMPT_MAX_RUNES;
  const overLimit = charCount > limit;
  const defaultPrompt = resolveDefaultOptimizePrompt(language);
  const isCustomPrompt = !isDefaultOptimizePromptText(draft.customPrompt);
  const canRestoreDefaultPrompt = normalizeOptimizeCustomPrompt(draft.customPrompt) !== defaultPrompt;

  return (
    <div className="flex flex-col gap-4">
      <section className="flex flex-col gap-1.5">
        <div className="flex items-center justify-between gap-2">
          <div className="flex items-center gap-1.5">
            <label
              htmlFor="composer-hud-custom-optimize-prompt"
              className="text-[12.5px] font-semibold text-[var(--studio-text-primary)]"
            >
              {s.composerHudOptimizeCustomPromptLabel}
            </label>
            <span
              data-testid="optimize-prompt-mode-badge"
              className={clsx(
                'inline-flex items-center rounded-md px-1.5 py-0.5 text-[10.5px] font-medium leading-none',
                isCustomPrompt
                  ? 'border border-[var(--studio-badge-active-border)] bg-[var(--studio-badge-active-bg)] text-[var(--studio-badge-active-fg)]'
                  : 'bg-[var(--md-sys-color-surface-container-high)] text-[var(--studio-text-secondary)]',
              )}
            >
              {isCustomPrompt ? s.composerHudOptimizePromptStatusCustom : s.composerHudOptimizePromptStatusDefault}
            </span>
          </div>
          <div className="flex items-center gap-2">
            {canRestoreDefaultPrompt && (
              <button
                type="button"
                data-testid="restore-default-optimize-prompt"
                disabled={disabled}
                onClick={() => onChange({ customPrompt: defaultPrompt })}
                className="inline-flex cursor-pointer items-center gap-1 rounded px-1.5 py-0.5 text-[11px] font-medium text-[var(--studio-text-accent)] transition-colors hover:bg-[var(--md-sys-color-surface-container-high)] disabled:opacity-45"
              >
                <RotateCcw size={11} className="shrink-0" />
                <span>{s.composerHudOptimizeRestoreDefaultPromptBtn}</span>
              </button>
            )}
            <span
              className={clsx(
                'font-mono text-[11px] tabular-nums',
                overLimit ? 'text-[var(--md-sys-color-error)]' : 'text-[var(--studio-text-muted)]',
              )}
            >
              {charCount}/{limit}
            </span>
          </div>
        </div>

        <textarea
          id="composer-hud-custom-optimize-prompt"
          rows={5}
          value={draft.customPrompt}
          disabled={disabled}
          maxLength={limit}
          placeholder={s.composerHudOptimizeCustomPromptPlaceholder}
          onChange={(e) => onChange({ customPrompt: e.target.value })}
          className="w-full resize-y rounded-xl border border-[var(--md-sys-color-outline-variant)] bg-[var(--md-sys-color-surface-container-low)] px-3 py-2.5 text-[12.5px] leading-relaxed text-[var(--studio-text-primary)] placeholder:text-[var(--studio-text-muted)]/75 focus:border-[var(--md-sys-color-primary)] focus:outline-none disabled:opacity-60"
        />
        <OptimizeScenePresetChips
          customPrompt={draft.customPrompt}
          disabled={disabled}
          onToggle={(nextPrompt) => onChange({ customPrompt: nextPrompt })}
        />
        <p className="text-[11px] leading-relaxed text-[var(--studio-text-muted)]">
          {s.composerHudOptimizeCustomPromptHint}
        </p>
      </section>

      <HostOptimizeShortcutRow
        shortcut={draft.shortcut}
        disabled={disabled}
        recording={recordingShortcut}
        onRecordingChange={(next) => onRecordingShortcutChange?.(next)}
        onChange={(nextShortcut) => onChange({ shortcut: nextShortcut })}
      />

      <OptimizeContextSwitchesSection draft={draft} disabled={disabled} onChange={onChange} />
    </div>
  );
};

export const HostOptimizeSettingsDialog: React.FC<HostOptimizeSettingsDialogProps> = ({
  config,
  isSavingConfig,
  onSaveConfigPatch,
  onDismiss,
}) => {
  const { s, language } = useTranslation();
  const { draft, setDraft, charCount, isDirty, hasAnyCustom, toPatch } = useOptimizeSettingsDraft(config, language);
  const [recordingShortcut, setRecordingShortcut] = useState(false);

  const handleSave = async () => {
    setRecordingShortcut(false);
    const result = await onSaveConfigPatch(toPatch(draft));
    if (result !== false) onDismiss();
  };

  const handleReset = () => {
    setRecordingShortcut(false);
    setDraft({
      customPrompt: resolveDefaultOptimizePrompt(language),
      shortcut: '',
      includeWorkspace: true,
      includeRules: false,
      includeHistory: true,
    });
  };

  return (
    <StudioDialogScaffold
      title={s.composerHudOptimizeSettingsDialogTitle}
      subtitle={s.composerHudOptimizeSettingsDialogSubtitle}
      icon={<SlidersHorizontal size={17} className="text-[var(--studio-text-accent)]" />}
      maxWidth={520}
      maxHeight="88vh"
      zIndex={9995}
      disableEscapeKey={recordingShortcut}
      onDismiss={onDismiss}
      actionsClassName="justify-between"
      actions={
        <>
          <StudioButton
            size="xs"
            variant="text"
            icon={<RotateCcw size={12} />}
            disabled={isSavingConfig || !hasAnyCustom}
            onClick={handleReset}
          >
            {s.composerHudOptimizeResetBtn}
          </StudioButton>
          <div className="flex items-center gap-2">
            <StudioButton size="xs" variant="outlined" disabled={isSavingConfig} onClick={onDismiss}>
              {s.commonCancel}
            </StudioButton>
            <StudioButton
              size="xs"
              variant="primary"
              loading={isSavingConfig}
              disabled={isSavingConfig || !isDirty}
              onClick={() => void handleSave()}
            >
              {isSavingConfig ? s.composerHudOptimizeSavingBtn : s.composerHudOptimizeSaveBtn}
            </StudioButton>
          </div>
        </>
      }
    >
      <HostOptimizeSettingsDialogBody
        draft={draft}
        charCount={charCount}
        disabled={isSavingConfig}
        recordingShortcut={recordingShortcut}
        onRecordingShortcutChange={setRecordingShortcut}
        onChange={(patch) => setDraft((prev) => ({ ...prev, ...patch }))}
      />
    </StudioDialogScaffold>
  );
};

/** 紧凑设置入口芯片：与宠物调校芯片保持一致视觉语言，不撑乱主页面。 */
export const HostOptimizeSettingsTrigger: React.FC<{
  config: ComposerHUDConfig;
  isSavingConfig: boolean;
  onSaveConfigPatch: SaveComposerConfigPatch;
}> = ({ config, isSavingConfig, onSaveConfigPatch }) => {
  const { s, t } = useTranslation();
  const [open, setOpen] = useState(false);
  const summaryMeta = buildOptimizeSettingsSummaryMeta(
    config,
    s.composerHudOptimizeSettingsSummaryCustom,
    s.composerHudOptimizeSettingsSummaryPlain,
    (count) => t('composerHudOptimizeSettingsSummaryContext', { count }),
    s.composerHudOptimizeSettingsSummaryDefault,
  );
  const active = hasCustomOptimizePreferences(config);

  return (
    <>
      <button
        type="button"
        data-testid="optimize-settings-trigger"
        aria-haspopup="dialog"
        disabled={isSavingConfig}
        onClick={() => setOpen(true)}
        className={clsx(
          'inline-flex h-8 shrink-0 cursor-pointer items-center gap-1.5 rounded-[10px] border px-2.5 text-[12px] font-semibold transition-colors disabled:cursor-not-allowed disabled:opacity-55',
          active
            ? 'border-[var(--studio-badge-active-border)] bg-[var(--studio-badge-active-bg)] text-[var(--studio-badge-active-fg)] hover:bg-[var(--studio-badge-active-hover-bg)]'
            : 'border-[var(--md-sys-color-outline-variant)] bg-[var(--md-sys-color-surface-container-low)] text-[var(--studio-text-secondary)] hover:border-[var(--md-sys-color-outline)] hover:bg-[var(--md-sys-color-surface-container-high)] hover:text-[var(--studio-text-primary)]',
        )}
      >
        <SlidersHorizontal size={12.5} className="shrink-0" />
        <span className="whitespace-nowrap">{s.composerHudOptimizeSettingsBtn}</span>
        {summaryMeta && (
          <>
            <span aria-hidden="true" className="h-3 w-px bg-current opacity-25" />
            <span className="whitespace-nowrap font-mono text-[11px] font-medium tabular-nums opacity-90">{summaryMeta}</span>
          </>
        )}
      </button>

      {open && (
        <HostOptimizeSettingsDialog
          config={config}
          isSavingConfig={isSavingConfig}
          onSaveConfigPatch={onSaveConfigPatch}
          onDismiss={() => setOpen(false)}
        />
      )}
    </>
  );
};
