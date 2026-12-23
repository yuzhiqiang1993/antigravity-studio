import React, { useEffect, useState } from 'react';
import { copyTextToClipboard } from '../../utils/clipboard';
import { SlidersHorizontal } from 'lucide-react';
import { clsx } from 'clsx';
import { useTranslation } from '../../i18n';
import type { ComposerHUDConfig, HostComposerPetPreview } from '../../types/ipc';
import { normalizePetSizeScale, normalizePetSpeedScale } from '../../domain/host/cdpLogic';
import { StudioSwitch } from '../ui/StudioSwitch';
import { StudioTooltip } from '../ui/StudioTooltip';
import { resolveStagePair } from './HostPetStageEditor';
import { HostPetTuningDialog, formatSpeedMultiplier } from './HostPetTuningDialog';

export { resolveStagePair, updateStagePairAt } from './HostPetStageEditor';
export { formatSpeedMultiplier } from './HostPetTuningDialog';

export interface HostPetSettingRowProps {
  config: ComposerHUDConfig;
  activePet?: HostComposerPetPreview | null;
  activePetLoaded?: boolean;
  isSavingConfig: boolean;
  onSaveConfigPatch: (patch: Partial<ComposerHUDConfig>) => void | Promise<void>;
}

/** 根据当前宠物状态与配置生成摘要芯片文本，仅展示当前生效的指标。 */
export function buildPetSummaryMeta(
  config: ComposerHUDConfig,
  hasStages: boolean,
): string {
  const size = normalizePetSizeScale(config.pet_size_scale) ?? 100;
  const speed = normalizePetSpeedScale(config.pet_speed_scale) ?? 100;
  const pair = hasStages ? resolveStagePair(config.pet_stage_thresholds) : null;
  const parts = [`${size}%`, formatSpeedMultiplier(speed)];
  if (pair) parts.push(`${pair[0]}/${pair[1]}%`);
  return parts.join(' · ');
}

function resolvePetAvailability(activePet: HostComposerPetPreview | null | undefined, loaded: boolean) {
  if (!loaded && !activePet) return { supported: false, hasStages: false, reason: 'loading' as const };
  if (activePet?.status === 'supported' && activePet.pet) {
    const slot = activePet.pet.light || activePet.pet.dark;
    return { supported: true, hasStages: Boolean(slot?.stages && slot.stages.length > 0), reason: 'supported' as const };
  }
  if (activePet?.status === 'no_pet') return { supported: false, hasStages: false, reason: 'no_pet' as const };
  if (activePet?.status === 'discovery_disabled') return { supported: false, hasStages: false, reason: 'discovery_disabled' as const };
  return { supported: false, hasStages: false, reason: 'no_theme' as const };
}

function usePetRowDescription(
  reason: ReturnType<typeof resolvePetAvailability>['reason'],
  themeName?: string,
): string {
  const { s, t } = useTranslation();
  if (reason === 'loading') return s.composerHudOctopusDesc;
  if (reason === 'supported') {
    return themeName ? t('composerHudPetActiveThemeDesc', { name: themeName }) : s.composerHudOctopusDesc;
  }
  if (reason === 'no_pet') {
    return themeName ? t('composerHudPetUnsupportedThemeNamed', { name: themeName }) : s.composerHudPetUnsupportedTheme;
  }
  if (reason === 'discovery_disabled') return s.composerHudPetDiscoveryDisabled;
  return s.composerHudPetNoThemeHint;
}

/** 方案 03 紧凑主行：与宠物开关同行展示“外观与节奏”入口，未启用带宠物主题时清晰提示并禁用全部宠物配置。 */
export const HostPetSettingRow: React.FC<HostPetSettingRowProps> = ({
  config,
  activePet = null,
  activePetLoaded = true,
  isSavingConfig,
  onSaveConfigPatch,
}) => {
  const { s } = useTranslation();
  const [dialogOpen, setDialogOpen] = useState(false);

  const avail = resolvePetAvailability(activePet, activePetLoaded);
  const petEnabled = !config.hide_octopus;
  const canTune = avail.supported && petEnabled && !isSavingConfig;
  const description = usePetRowDescription(avail.reason, activePet?.theme_name);
  const summaryMeta = buildPetSummaryMeta(config, avail.hasStages);
  const unavailableTooltip = avail.reason === 'supported'
    ? (petEnabled ? undefined : s.composerHudPetTurnOnFirstHint)
    : description;

  useEffect(() => {
    if (!avail.supported || !petEnabled) setDialogOpen(false);
  }, [avail.supported, petEnabled]);

  const chipButton = (
    <button
      type="button"
      data-testid="pet-tuning-trigger"
      aria-haspopup="dialog"
      disabled={!canTune}
      onClick={() => setDialogOpen(true)}
      className={clsx(
        'inline-flex h-8 shrink-0 items-center gap-1.5 rounded-[10px] border px-2.5 text-[12px] font-semibold transition-colors',
        canTune
          ? 'cursor-pointer border-[var(--studio-badge-active-border)] bg-[var(--studio-badge-active-bg)] text-[var(--studio-badge-active-fg)] hover:bg-[var(--studio-badge-active-hover-bg)]'
          : 'cursor-not-allowed border-[var(--md-sys-color-outline-variant)]/75 bg-[var(--md-sys-color-surface-container-low)] text-[var(--studio-text-muted)] opacity-60',
      )}
    >
      <SlidersHorizontal size={12.5} className="shrink-0" />
      <span>{s.composerHudPetTuneTitle}</span>
      {avail.supported && (
        <span className="font-mono text-[11px] font-medium tabular-nums opacity-85">{summaryMeta}</span>
      )}
    </button>
  );

  return (
    <>
      <div className="flex flex-wrap items-center justify-between gap-3 border-t border-[var(--md-sys-color-outline-variant)]/55 pt-2.5">
        <div className="min-w-0 flex-1">
          <div className="flex flex-wrap items-center gap-2">
            <span className="text-[13px] font-semibold text-[var(--studio-text-primary)]">
              {s.composerHudOctopusLabel}
            </span>
            {avail.reason !== 'loading' && !avail.supported && (
              <span
                data-testid="pet-unavailable-badge"
                className="inline-flex items-center rounded-full border border-[var(--studio-badge-neutral-border)] bg-[var(--studio-badge-neutral-bg)] px-2 py-0.5 text-[10.5px] font-medium text-[var(--studio-badge-neutral-fg)]"
              >
                {s.composerHudPetUnavailableBadge}
              </span>
            )}
          </div>
          <p className="mt-0.5 text-[11.5px] leading-relaxed text-[var(--studio-text-muted)]">{description}</p>
          {avail.reason !== 'loading' && (!avail.supported || !petEnabled || !avail.hasStages) && (
            <button type="button" className="mt-1 cursor-pointer text-xs text-[var(--studio-text-accent)] hover:underline"
              onClick={() => void copyTextToClipboard(s.assistantPetCheck, s.assistantCheckCopied)}>
              {s.assistantCopyCheck}
            </button>
          )}
        </div>

        <div className="flex shrink-0 items-center gap-2.5">
          {unavailableTooltip ? (
            <StudioTooltip text={unavailableTooltip} position="above" delay={180}>
              <span className="inline-flex">{chipButton}</span>
            </StudioTooltip>
          ) : chipButton}
          <StudioSwitch
            ariaLabel={s.composerHudOctopusLabel}
            checked={avail.supported && petEnabled}
            disabled={isSavingConfig || !avail.supported}
            onChange={(checked) => void onSaveConfigPatch({ hide_octopus: !checked })}
          />
        </div>
      </div>

      {dialogOpen && avail.supported && activePet && (
        <HostPetTuningDialog
          config={config}
          activePet={activePet}
          isSavingConfig={isSavingConfig}
          onSaveConfigPatch={onSaveConfigPatch}
          onDismiss={() => setDialogOpen(false)}
        />
      )}
    </>
  );
};
