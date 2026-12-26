import React, { useState } from 'react';
import { ChevronDown, Dices, Fingerprint, RotateCcw } from 'lucide-react';
import { useTranslation } from '../../i18n';
import {
  getPlatformGPUPresets,
  type FingerprintPreview,
} from '../../domain/browser/targetDisplay';
import { StudioDropdownMenu, StudioDropdownMenuItem } from '../ui/StudioMenu';
import { StudioSwitch } from '../ui/StudioSwitch';
import { StudioTextField } from '../ui/StudioTextField';
import { StudioTooltip } from '../ui/StudioTooltip';
import {
  emptyFingerprintOverrideDraft,
  type FingerprintOverrideDraft,
} from './profileFormDraft';

const CORE_OPTIONS = [0, 8, 10, 12, 14, 16] as const;
const MEMORY_OPTIONS = [0, 8, 16, 32] as const;

function CompactSelectDropdown({
  label,
  minWidth = 140,
  children,
}: {
  label: string;
  minWidth?: number;
  children: (close: () => void) => React.ReactNode;
}) {
  const [open, setOpen] = useState(false);
  return (
    <div className="relative">
      <button
        type="button"
        onClick={() => setOpen((v) => !v)}
        className="flex h-8 w-full cursor-pointer items-center justify-between gap-1.5 rounded-lg border px-2.5 text-[11.5px] font-medium transition-colors hover:border-[var(--md-sys-color-outline)]"
        style={{
          backgroundColor: 'var(--md-sys-color-surface)',
          borderColor: 'color-mix(in srgb, var(--md-sys-color-outline-variant) 68%, transparent)',
          color: 'var(--studio-text-primary)',
        }}
      >
        <span className="truncate font-mono">{label}</span>
        <ChevronDown size={12} className="shrink-0 text-[var(--studio-text-muted)]" />
      </button>
      <StudioDropdownMenu open={open} onClose={() => setOpen(false)} minWidth={minWidth} maxHeight={260}>
        {children(() => setOpen(false))}
      </StudioDropdownMenu>
    </div>
  );
}

function HardwareSpecRow({
  override,
  preview,
  onChangeOverride,
}: {
  override: FingerprintOverrideDraft;
  preview: FingerprintPreview | null;
  onChangeOverride: (next: FingerprintOverrideDraft) => void;
}) {
  const { s } = useTranslation();
  const presets = getPlatformGPUPresets();
  const activePreset = presets.find((p) => p.renderer === override.webglRenderer);
  const gpuLabel = activePreset
    ? activePreset.shortName
    : override.webglRenderer
      ? override.webglRenderer
      : `${s.browserFormFingerprintAuto} (${preview?.gpuShortName || '-'})`;
  const coreLabel = override.cores
    ? `${override.cores}C`
    : `${s.browserFormFingerprintAuto} (${preview?.cores ?? '-'}C)`;
  const memLabel = override.memory
    ? `${override.memory}G`
    : `${s.browserFormFingerprintAuto} (${preview?.memory ?? '-'}G)`;

  return (
    <div className="grid grid-cols-1 gap-2 sm:grid-cols-[1fr_104px_104px]">
      <div className="flex flex-col gap-1">
        <label className="text-[10.5px] font-medium text-[var(--studio-text-muted)]">
          {s.browserFormFingerprintGPU}
        </label>
        <CompactSelectDropdown label={gpuLabel} minWidth={250}>
          {(close) => (
            <>
              <StudioDropdownMenuItem
                text={`${s.browserFormFingerprintAuto} (${preview?.gpuShortName || '-'})`}
                isSelected={!override.webglRenderer}
                showCheckSlot
                onClick={() => { onChangeOverride({ ...override, webglVendor: '', webglRenderer: '' }); close(); }}
              />
              {presets.map((p) => (
                <StudioDropdownMenuItem
                  key={p.renderer}
                  text={p.shortName}
                  trailingText={p.vendor.replace(/^Google Inc\.\s*/, '')}
                  isSelected={override.webglRenderer === p.renderer}
                  showCheckSlot
                  onClick={() => { onChangeOverride({ ...override, webglVendor: p.vendor, webglRenderer: p.renderer }); close(); }}
                />
              ))}
            </>
          )}
        </CompactSelectDropdown>
      </div>

      <div className="flex flex-col gap-1">
        <label className="text-[10.5px] font-medium text-[var(--studio-text-muted)]">
          {s.browserFormFingerprintCores}
        </label>
        <CompactSelectDropdown label={coreLabel} minWidth={128}>
          {(close) => (
            <>
              {CORE_OPTIONS.map((n) => (
                <StudioDropdownMenuItem
                  key={n}
                  text={n === 0 ? `${s.browserFormFingerprintAuto} (${preview?.cores ?? '-'}C)` : `${n}C`}
                  isSelected={override.cores === n}
                  showCheckSlot
                  onClick={() => { onChangeOverride({ ...override, cores: n }); close(); }}
                />
              ))}
            </>
          )}
        </CompactSelectDropdown>
      </div>

      <div className="flex flex-col gap-1">
        <label className="text-[10.5px] font-medium text-[var(--studio-text-muted)]">
          {s.browserFormFingerprintMemory}
        </label>
        <CompactSelectDropdown label={memLabel} minWidth={128}>
          {(close) => (
            <>
              {MEMORY_OPTIONS.map((n) => (
                <StudioDropdownMenuItem
                  key={n}
                  text={n === 0 ? `${s.browserFormFingerprintAuto} (${preview?.memory ?? '-'}G)` : `${n} GB`}
                  isSelected={override.memory === n}
                  showCheckSlot
                  onClick={() => { onChangeOverride({ ...override, memory: n }); close(); }}
                />
              ))}
            </>
          )}
        </CompactSelectDropdown>
      </div>
    </div>
  );
}

function ViewportSeedRow({
  seed,
  override,
  preview,
  onChangeSeed,
  onChangeOverride,
}: {
  seed: string;
  override: FingerprintOverrideDraft;
  preview: FingerprintPreview | null;
  onChangeSeed: (seed: string) => void;
  onChangeOverride: (next: FingerprintOverrideDraft) => void;
}) {
  const { s } = useTranslation();
  return (
    <div className="grid grid-cols-1 gap-2 sm:grid-cols-2">
      <div className="flex flex-col gap-1">
        <label className="text-[10.5px] font-medium text-[var(--studio-text-muted)]">
          {s.browserFormFingerprintViewport}
        </label>
        <div className="flex items-center gap-1.5">
          <StudioTextField
            value={override.windowWidth}
            onValueChange={(v) => onChangeOverride({ ...override, windowWidth: v.replace(/[^0-9]/g, '') })}
            placeholder={preview ? String(preview.windowWidth) : '1280'}
            height={32}
            fontSize={11.5}
            className="flex-1"
          />
          <span className="text-[11px] text-[var(--studio-text-muted)]">×</span>
          <StudioTextField
            value={override.windowHeight}
            onValueChange={(v) => onChangeOverride({ ...override, windowHeight: v.replace(/[^0-9]/g, '') })}
            placeholder={preview ? String(preview.windowHeight) : '800'}
            height={32}
            fontSize={11.5}
            className="flex-1"
          />
        </div>
      </div>
      <div className="flex flex-col gap-1">
        <label className="text-[10.5px] font-medium text-[var(--studio-text-muted)]">
          {s.browserFormFingerprintSeed}
        </label>
        <StudioTextField
          value={seed}
          onValueChange={onChangeSeed}
          placeholder={s.browserFormFingerprintSeedPlaceholder}
          clearable
          onClear={() => onChangeSeed('')}
          height={32}
          fontSize={11.5}
        />
      </div>
    </div>
  );
}

function FingerprintSectionHeader({
  enabled,
  subtitle,
  onToggle,
  onRandomize,
  onReset,
}: {
  enabled: boolean;
  subtitle: string;
  onToggle: (enabled: boolean) => void;
  onRandomize: () => void;
  onReset: () => void;
}) {
  const { s } = useTranslation();
  return (
    <div className="flex items-center justify-between gap-2.5">
      <div className="flex min-w-0 flex-1 items-center gap-2.5">
        <span
          className="flex h-7 w-7 shrink-0 items-center justify-center rounded-lg"
          style={{
            backgroundColor: enabled
              ? 'color-mix(in srgb, var(--studio-status-success) 13%, transparent)'
              : 'color-mix(in srgb, var(--md-sys-color-on-surface) 6%, transparent)',
            color: enabled ? 'var(--studio-status-success)' : 'var(--studio-text-muted)',
          }}
        >
          <Fingerprint size={14} />
        </span>
        <div className="min-w-0 flex-1">
          <div className="text-[12px] font-semibold text-[var(--studio-text-primary)]">
            {s.browserFormFingerprintTitle}
          </div>
          <div className="truncate font-mono text-[10.5px] text-[var(--studio-text-secondary)]">
            {subtitle}
          </div>
        </div>
      </div>
      <div className="flex shrink-0 items-center gap-1">
        {enabled && (
          <>
            <StudioTooltip text={s.browserFormFingerprintRandomize}>
              <button
                type="button"
                onClick={onRandomize}
                aria-label={s.browserFormFingerprintRandomize}
                className="flex h-7 w-7 cursor-pointer items-center justify-center rounded-lg text-[var(--studio-text-secondary)] transition-colors hover:bg-black/5 hover:text-[var(--studio-text-primary)] dark:hover:bg-white/10"
              >
                <Dices size={13.5} />
              </button>
            </StudioTooltip>
            <StudioTooltip text={s.browserFormFingerprintResetAuto}>
              <button
                type="button"
                onClick={onReset}
                aria-label={s.browserFormFingerprintResetAuto}
                className="flex h-7 w-7 cursor-pointer items-center justify-center rounded-lg text-[var(--studio-text-secondary)] transition-colors hover:bg-black/5 hover:text-[var(--studio-text-primary)] dark:hover:bg-white/10"
              >
                <RotateCcw size={13} />
              </button>
            </StudioTooltip>
          </>
        )}
        <StudioSwitch
          size="sm"
          checked={enabled}
          ariaLabel={s.browserFieldFingerprintMode}
          onCheckedChange={onToggle}
          className="ml-1"
        />
      </div>
    </div>
  );
}

/** 模拟硬件指纹配置分组卡：开启时直接展示 2 行舒展硬件参数（GPU / CPU / 内存 / 窗口尺寸 / 噪点种子），一键随机或恢复自动。 */
export const BrowserFingerprintSection: React.FC<{
  enabled: boolean;
  seed: string;
  override: FingerprintOverrideDraft;
  preview: FingerprintPreview | null;
  tzLabel: string;
  langLabel: string;
  onToggle: (enabled: boolean) => void;
  onChangeSeed: (seed: string) => void;
  onChangeOverride: (next: FingerprintOverrideDraft) => void;
}> = ({
  enabled,
  seed,
  override,
  preview,
  tzLabel,
  langLabel,
  onToggle,
  onChangeSeed,
  onChangeOverride,
}) => {
  const { s } = useTranslation();
  const summaryParts = [
    preview?.summary || s.browserFingerprintModeIsolated,
    preview ? `${preview.windowWidth}×${preview.windowHeight}` : '',
    tzLabel,
    langLabel,
  ].filter(Boolean);

  return (
    <div
      className="flex flex-col gap-3 rounded-2xl border p-3.5"
      style={{
        backgroundColor: 'color-mix(in srgb, var(--md-sys-color-surface-variant) 32%, transparent)',
        borderColor: 'color-mix(in srgb, var(--md-sys-color-outline-variant) 48%, transparent)',
      }}
    >
      <FingerprintSectionHeader
        enabled={enabled}
        subtitle={enabled ? summaryParts.join(' · ') : s.browserFormFingerprintOffHint}
        onToggle={onToggle}
        onRandomize={() => {
          onChangeSeed(`fp-${Math.random().toString(36).slice(2, 10)}`);
          onChangeOverride(emptyFingerprintOverrideDraft());
        }}
        onReset={() => {
          onChangeSeed('');
          onChangeOverride(emptyFingerprintOverrideDraft());
        }}
      />
      {enabled && (
        <div
          className="flex flex-col gap-2.5 border-t pt-2.5"
          style={{ borderColor: 'color-mix(in srgb, var(--md-sys-color-outline-variant) 38%, transparent)' }}
        >
          <HardwareSpecRow override={override} preview={preview} onChangeOverride={onChangeOverride} />
          <ViewportSeedRow seed={seed} override={override} preview={preview} onChangeSeed={onChangeSeed} onChangeOverride={onChangeOverride} />
        </div>
      )}
    </div>
  );
};
