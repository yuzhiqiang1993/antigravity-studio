import React, { useEffect, useState } from 'react';
import { RotateCcw, X } from 'lucide-react';
import { clsx } from 'clsx';
import { useTranslation } from '../../i18n';
import { useIsDarkTheme } from '../../hooks/useIsDarkTheme';
import type { ComposerHUDConfig, HostComposerPetPreview } from '../../types/ipc';
import { normalizePetSizeScale, normalizePetSpeedScale } from '../../domain/host/cdpLogic';
import { StudioDialogScaffold } from '../ui/StudioDialogScaffold';
import { StudioSlider } from '../ui/StudioSlider';
import { DualStageSlider, StageNumberInput, resolveStagePair, updateStagePairAt } from './HostPetStageEditor';
import { HostPetPreviewStage, resolveActivePetPreviewModel, type ResolvedPetPreviewModel } from './HostPetPreviewStage';

export function formatSpeedMultiplier(scale: number): string {
  return `${(scale / 100).toFixed(1)}x`;
}

interface ScalePreset {
  label: string;
  value: number;
}

function PopoverMetricControl({
  label, min, max, step, value, formatValue, presets, disabled, onChange, onCommit,
}: {
  label: string;
  min: number;
  max: number;
  step: number;
  value: number;
  formatValue: (v: number) => string;
  presets: readonly ScalePreset[];
  disabled: boolean;
  onChange: (next: number) => void;
  onCommit: (next: number) => void;
}) {
  return (
    <div className="flex flex-col gap-2">
      <div className="flex items-center justify-between gap-2 text-[12.5px]">
        <span className="font-semibold text-[var(--studio-text-primary)]">{label}</span>
        <span className="font-mono font-semibold tabular-nums text-[var(--studio-text-accent)]">
          {formatValue(value)}
        </span>
      </div>
      <div className="grid grid-cols-4 gap-1.5">
        {presets.map((preset) => (
          <button
            key={preset.value}
            type="button"
            disabled={disabled}
            onClick={() => {
              onChange(preset.value);
              onCommit(preset.value);
            }}
            className={clsx(
              'h-7 cursor-pointer rounded-lg border text-[11.5px] font-medium transition-colors disabled:cursor-not-allowed disabled:opacity-45',
              value === preset.value
                ? 'border-[var(--md-sys-color-primary)] bg-[var(--md-sys-color-primary)] font-semibold text-[var(--md-sys-color-on-primary)]'
                : 'border-[var(--md-sys-color-outline-variant)] bg-[var(--md-sys-color-surface-container-low)] text-[var(--studio-text-secondary)] hover:bg-[var(--md-sys-color-surface-container-high)] hover:text-[var(--studio-text-primary)]',
            )}
          >
            {preset.label}
          </button>
        ))}
      </div>
      <StudioSlider
        min={min}
        max={max}
        step={step}
        value={value}
        disabled={disabled}
        ariaLabel={label}
        formatValue={formatValue}
        onChange={onChange}
        onCommit={onCommit}
      />
    </div>
  );
}

function DialogHeroBanner({
  heroSubtitle,
  hasAnyCustom,
  isSavingConfig,
  previewModel,
  previewStageIdx,
  sizeDraft,
  speedDraft,
  stageLabels,
  onSelectStage,
  onResetAll,
  onDismiss,
}: {
  heroSubtitle: string;
  hasAnyCustom: boolean;
  isSavingConfig: boolean;
  previewModel: ResolvedPetPreviewModel;
  previewStageIdx: number;
  sizeDraft: number;
  speedDraft: number;
  stageLabels: readonly string[];
  onSelectStage: (idx: number) => void;
  onResetAll: () => void;
  onDismiss: () => void;
}) {
  const { s } = useTranslation();
  return (
    <div
      className="flex flex-col gap-3 px-5 pt-4 pb-3.5 text-sky-50"
      style={{ background: 'linear-gradient(135deg, #0b2440 0%, #103a63 60%, #0e4f7a 100%)' }}
    >
      <div className="flex items-center justify-between gap-2">
        <div className="min-w-0">
          <h3 className="truncate text-[14.5px] font-semibold leading-snug text-white">
            {s.composerHudPetDialogTitle}
          </h3>
          <p className="mt-0.5 truncate text-[11px] text-sky-100/80">{heroSubtitle}</p>
        </div>
        <div className="flex shrink-0 items-center gap-1.5">
          {hasAnyCustom && (
            <button
              type="button"
              disabled={isSavingConfig}
              onClick={onResetAll}
              className="inline-flex cursor-pointer items-center gap-1 rounded-lg bg-white/15 px-2.5 py-1 text-[11.5px] font-medium text-sky-50 transition-colors hover:bg-white/25 disabled:opacity-45"
            >
              <RotateCcw size={11.5} />
              <span>{s.composerHudPetResetAll}</span>
            </button>
          )}
          <button
            type="button"
            aria-label={s.commonClose}
            onClick={onDismiss}
            className="inline-flex h-7 w-7 cursor-pointer items-center justify-center rounded-lg bg-white/10 text-sky-100 transition-colors hover:bg-white/20 hover:text-white"
          >
            <X size={15} />
          </button>
        </div>
      </div>

      <HostPetPreviewStage
        model={previewModel}
        activeStageIndex={previewStageIdx}
        sizeScale={sizeDraft}
        speedScale={speedDraft}
        stageLabels={stageLabels}
        onSelectStage={onSelectStage}
      />
    </div>
  );
}

function DialogStageSection({
  effectivePair,
  defaultPair,
  isCustomStages,
  isSavingConfig,
  onChangePair,
  onCommitPair,
}: {
  effectivePair: [number, number];
  defaultPair: [number, number];
  isCustomStages: boolean;
  isSavingConfig: boolean;
  onChangePair: (next: [number, number]) => void;
  onCommitPair: (next: [number, number] | null) => void;
}) {
  const { s } = useTranslation();
  return (
    <div className="flex flex-col gap-2.5 border-t border-[var(--md-sys-color-outline-variant)]/55 pt-3.5">
      <div className="flex items-center justify-between gap-2">
        <span className="text-[12.5px] font-semibold text-[var(--studio-text-primary)]">
          {s.composerHudPetStagesLabel}
        </span>
        <button
          type="button"
          disabled={isSavingConfig}
          onClick={() => onCommitPair(isCustomStages ? null : defaultPair)}
          className="cursor-pointer rounded-md px-1.5 py-0.5 text-[11.5px] font-medium text-[var(--studio-text-accent)] transition-colors hover:bg-[color-mix(in_srgb,var(--md-sys-color-primary)_10%,transparent)] disabled:opacity-45"
        >
          {isCustomStages ? s.composerHudPetStagesSwitchDefault : s.composerHudPetStagesSwitchCustom}
        </button>
      </div>

      <DualStageSlider
        pair={effectivePair}
        disabled={isSavingConfig || !isCustomStages}
        onChange={onChangePair}
        onCommit={onCommitPair}
      />

      <div className={clsx('grid grid-cols-2 gap-2 transition-opacity', !isCustomStages && 'opacity-50')}>
        <StageNumberInput
          label={s.composerHudPetStage2ThresholdLabel}
          value={effectivePair[0]}
          disabled={isSavingConfig || !isCustomStages}
          onCommit={(v) => onCommitPair(updateStagePairAt(effectivePair, 0, v))}
        />
        <StageNumberInput
          label={s.composerHudPetStage3ThresholdLabel}
          value={effectivePair[1]}
          disabled={isSavingConfig || !isCustomStages}
          onCommit={(v) => onCommitPair(updateStagePairAt(effectivePair, 1, v))}
        />
      </div>

      <p className="text-[11px] leading-4 text-[var(--studio-text-muted)]">
        {s.composerHudPetStagesDesc}
      </p>
    </div>
  );
}

interface HostPetTuningDialogProps {
  config: ComposerHUDConfig;
  activePet: HostComposerPetPreview;
  isSavingConfig: boolean;
  onSaveConfigPatch: (patch: Partial<ComposerHUDConfig>) => void | Promise<boolean | void>;
  onDismiss: () => void;
}

function usePetTuningDrafts(
  config: ComposerHUDConfig,
  onSaveConfigPatch: (patch: Partial<ComposerHUDConfig>) => void | Promise<boolean | void>,
) {
  const savedSize = normalizePetSizeScale(config.pet_size_scale) ?? 100;
  const savedSpeed = normalizePetSpeedScale(config.pet_speed_scale) ?? 100;
  const savedPair = resolveStagePair(config.pet_stage_thresholds);
  const savedPairKey = savedPair ? `${savedPair[0]},${savedPair[1]}` : '';

  const [sizeDraft, setSizeDraft] = useState(savedSize);
  const [speedDraft, setSpeedDraft] = useState(savedSpeed);
  const [stagePairDraft, setStagePairDraft] = useState<[number, number] | null>(savedPair);

  useEffect(() => { setSizeDraft(savedSize); }, [savedSize]);
  useEffect(() => { setSpeedDraft(savedSpeed); }, [savedSpeed]);
  useEffect(() => { setStagePairDraft(savedPair); }, [savedPairKey]);

  const hasAnyCustom = savedSize !== 100 || savedSpeed !== 100 || savedPair !== null;
  const commitSize = (next: number) => {
    setSizeDraft(next);
    if (next !== savedSize) void onSaveConfigPatch({ pet_size_scale: next === 100 ? 0 : next });
  };
  const commitSpeed = (next: number) => {
    setSpeedDraft(next);
    if (next !== savedSpeed) void onSaveConfigPatch({ pet_speed_scale: next === 100 ? 0 : next });
  };
  const commitStages = (next: [number, number] | null) => {
    setStagePairDraft(next);
    const nextKey = next ? `${next[0]},${next[1]}` : '';
    if (nextKey !== savedPairKey) void onSaveConfigPatch({ pet_stage_thresholds: next ? [next[0], next[1]] : [] });
  };
  const resetAll = () => {
    setSizeDraft(100);
    setSpeedDraft(100);
    setStagePairDraft(null);
    if (hasAnyCustom) void onSaveConfigPatch({ pet_size_scale: 0, pet_speed_scale: 0, pet_stage_thresholds: [] });
  };

  return {
    sizeDraft, speedDraft, stagePairDraft, hasAnyCustom,
    setSizeDraft, setSpeedDraft, setStagePairDraft,
    commitSize, commitSpeed, commitStages, resetAll,
  };
}

/** 专属宠物调校弹窗正文：抽离以便在 Portal 弹窗与静态渲染验证中复用。 */
export const HostPetTuningDialogBody: React.FC<HostPetTuningDialogProps> = ({
  config,
  activePet,
  isSavingConfig,
  onSaveConfigPatch,
  onDismiss,
}) => {
  const { s, t } = useTranslation();
  const studioDark = useIsDarkTheme();
  const previewModel = resolveActivePetPreviewModel(activePet, studioDark);
  const [previewStageIdx, setPreviewStageIdx] = useState(0);
  const drafts = usePetTuningDrafts(config, onSaveConfigPatch);

  if (!previewModel) return null;

  const heroSubtitle = activePet.theme_name
    ? t('composerHudPetDialogThemeBadge', { name: activePet.theme_name })
    : s.composerHudPetTuneTitle;

  return (
    <>
      <DialogHeroBanner
        heroSubtitle={heroSubtitle}
        hasAnyCustom={drafts.hasAnyCustom}
        isSavingConfig={isSavingConfig}
        previewModel={previewModel}
        previewStageIdx={previewStageIdx}
        sizeDraft={drafts.sizeDraft}
        speedDraft={drafts.speedDraft}
        stageLabels={[s.composerHudPetStage1Label, s.composerHudPetStage2Label, s.composerHudPetStage3Label]}
        onSelectStage={setPreviewStageIdx}
        onResetAll={drafts.resetAll}
        onDismiss={onDismiss}
      />

      <div className="flex flex-col gap-4 overflow-y-auto px-5 py-4">
        <PopoverMetricControl
          label={s.composerHudPetScaleLabel}
          min={75} max={150} step={5}
          value={drafts.sizeDraft}
          formatValue={(v) => `${v}%`}
          presets={[
            { label: s.composerHudPetScalePresetSmall, value: 80 },
            { label: s.composerHudPetScaleDefault, value: 100 },
            { label: s.composerHudPetScalePresetMedium, value: 125 },
            { label: s.composerHudPetScalePresetLarge, value: 150 },
          ]}
          disabled={isSavingConfig}
          onChange={drafts.setSizeDraft}
          onCommit={drafts.commitSize}
        />

        <PopoverMetricControl
          label={s.composerHudPetSpeedLabel}
          min={50} max={200} step={10}
          value={drafts.speedDraft}
          formatValue={formatSpeedMultiplier}
          presets={[
            { label: s.composerHudPetSpeedPresetSlow, value: 70 },
            { label: s.composerHudPetScaleDefault, value: 100 },
            { label: s.composerHudPetSpeedPresetFast, value: 140 },
            { label: s.composerHudPetSpeedPresetSprint, value: 180 },
          ]}
          disabled={isSavingConfig}
          onChange={drafts.setSpeedDraft}
          onCommit={drafts.commitSpeed}
        />

        {previewModel.hasStages && (
          <DialogStageSection
            effectivePair={drafts.stagePairDraft ?? previewModel.defaultThresholdPair}
            defaultPair={previewModel.defaultThresholdPair}
            isCustomStages={drafts.stagePairDraft !== null}
            isSavingConfig={isSavingConfig}
            onChangePair={drafts.setStagePairDraft}
            onCommitPair={drafts.commitStages}
          />
        )}
      </div>
    </>
  );
};

/** 专属宠物调校弹窗（方案 03）：顶部深海实时巡游舞台 + 四档预设与滑块 + 三形态进度条与数字输入。 */
export const HostPetTuningDialog: React.FC<HostPetTuningDialogProps> = (props) => {
  const studioDark = useIsDarkTheme();
  if (!resolveActivePetPreviewModel(props.activePet, studioDark)) return null;
  return (
    <StudioDialogScaffold
      bare
      maxWidth={436}
      maxHeight="90vh"
      zIndex={9995}
      onDismiss={props.onDismiss}
      cardClassName="!bg-[var(--md-sys-color-surface)] dark:!bg-[var(--md-sys-color-surface-container)]"
    >
      <HostPetTuningDialogBody {...props} />
    </StudioDialogScaffold>
  );
};
