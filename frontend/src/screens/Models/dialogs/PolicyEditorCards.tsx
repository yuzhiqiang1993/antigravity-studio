import React, { useState } from 'react';
import { Circle, RotateCcw } from 'lucide-react';
import { useTranslation, type I18nDictionary } from '../../../i18n';
import { fillTemplate } from '../../../i18n/interpolate';
import { formatCommaNumber, formatTokenDisplay } from '../../../domain/model/providerUtils';
import type { ThresholdSliderBounds } from '../../../domain/model/policyUtils';
import type { PolicyInputMode } from '../../../domain/model/types';
import { StudioSlider } from '../../../components/ui/StudioSlider';

/** 预设模式只读容量卡片。 */
export const MetricCard: React.FC<{
  title: string;
  value: number;
  badgeText: string;
  description?: string;
  helperText?: string;
}> = ({ title, value, badgeText, description, helperText }) => (
  <div
    className="flex flex-1 flex-col justify-between gap-2.5 rounded-[10px] border px-3.5 py-3"
    style={{
      backgroundColor: 'color-mix(in srgb, var(--md-sys-color-surface-variant, #E2E8F0) 45%, transparent)',
      borderColor: 'color-mix(in srgb, var(--md-sys-color-outline-variant, #CBD5E1) 60%, transparent)',
    }}
  >
    <div className="flex flex-col gap-1.5">
      <div className="flex h-5 items-center justify-between gap-2">
        <span className="text-[11px] font-medium" style={{ color: 'var(--md-sys-color-on-surface-variant, #475569)' }}>
          {title}
        </span>
        <span
          className="rounded-md px-1.5 py-0.5 text-[10px] font-bold tabular-nums"
          style={{
            backgroundColor: 'var(--md-sys-color-primary-container, #E0F2FE)',
            color: 'var(--md-sys-color-on-primary-container, #075985)',
          }}
        >
          {badgeText}
        </span>
      </div>
      <span className="text-[17px] font-bold tabular-nums" style={{ color: 'var(--md-sys-color-on-surface, #0F172A)' }}>
        {formatCommaNumber(value)}
      </span>
      {description && (
        <p className="text-[11.5px] leading-relaxed" style={{ color: 'var(--md-sys-color-on-surface-variant, #475569)' }}>
          {description}
        </p>
      )}
    </div>
    {helperText && (
      <span className="flex h-6 items-center text-[11.5px] tabular-nums" style={{ color: 'var(--studio-text-tertiary, #475569)' }}>
        {helperText}
      </span>
    )}
  </div>
);

/** 预设模式可调压缩预备线卡片：在 50K 到保留 128K 缓冲上限之间拖动或一键定位。 */
export const ThresholdSliderCard: React.FC<{
  title: string;
  value: number;
  percent: number;
  bounds: ThresholdSliderBounds;
  defaultThreshold: number;
  description?: string;
  onChange: (nextValue: number) => void;
  s: I18nDictionary;
}> = ({ title, value, percent, bounds, defaultThreshold, description, onChange, s }) => {
  const sliderValue = Math.min(Math.max(value, bounds.min), bounds.snappedMax);
  const canReset = value !== defaultThreshold && defaultThreshold >= bounds.min && defaultThreshold <= bounds.max;
  const isAtMin = value === bounds.min;
  const isAtMax = value === bounds.snappedMax;

  return (
    <div
      className="flex flex-1 flex-col justify-between gap-2.5 rounded-[10px] border px-3.5 py-3"
      style={{
        backgroundColor: 'color-mix(in srgb, var(--md-sys-color-surface-variant, #E2E8F0) 45%, transparent)',
        borderColor: 'color-mix(in srgb, var(--md-sys-color-outline-variant, #CBD5E1) 60%, transparent)',
      }}
    >
      <div className="flex flex-col gap-1.5">
        <div className="flex h-5 items-center justify-between gap-2">
          <div className="flex items-center gap-1.5 min-w-0">
            <span className="truncate text-[11px] font-medium" style={{ color: 'var(--md-sys-color-on-surface-variant, #475569)' }}>
              {title}
            </span>
            {canReset && (
              <button
                type="button"
                onClick={() => onChange(defaultThreshold)}
                className="inline-flex cursor-pointer items-center gap-0.5 rounded px-1 py-0.5 text-[10px] font-medium transition-colors hover:bg-[color-mix(in_srgb,var(--md-sys-color-primary)_12%,transparent)]"
                style={{ color: 'var(--studio-text-accent, #075985)' }}
              >
                <RotateCcw size={10} />
                <span>{s.policyResetThreshold}</span>
              </button>
            )}
          </div>
          <span
            className="shrink-0 rounded-md px-1.5 py-0.5 text-[10px] font-bold tabular-nums"
            style={{
              backgroundColor: 'var(--md-sys-color-primary-container, #E0F2FE)',
              color: 'var(--md-sys-color-on-primary-container, #075985)',
            }}
          >
            {`${formatTokenDisplay(value, s.commonNotSet)} · ${percent}%`}
          </span>
        </div>

        <div className="flex items-baseline justify-between gap-2">
          <span className="text-[17px] font-bold tabular-nums" style={{ color: 'var(--md-sys-color-on-surface, #0F172A)' }}>
            {formatCommaNumber(value)}
          </span>
          <div className="flex shrink-0 items-center gap-1 text-[10.5px] tabular-nums">
            <button
              type="button"
              onClick={() => onChange(bounds.min)}
              className={`cursor-pointer rounded px-1.5 py-0.5 font-medium transition-colors ${
                isAtMin ? 'font-semibold' : 'hover:bg-[color-mix(in_srgb,var(--md-sys-color-on-surface)_8%,transparent)]'
              }`}
              style={{
                backgroundColor: isAtMin
                  ? 'color-mix(in srgb, var(--md-sys-color-primary, #0284C7) 14%, transparent)'
                  : 'transparent',
                color: isAtMin ? 'var(--studio-text-accent, #075985)' : 'var(--studio-text-tertiary, #475569)',
              }}
            >
              {formatTokenDisplay(bounds.min, s.commonNotSet)}
            </button>
            <span style={{ color: 'var(--studio-text-muted, #64748B)' }}>~</span>
            <button
              type="button"
              onClick={() => onChange(bounds.snappedMax)}
              className={`cursor-pointer rounded px-1.5 py-0.5 font-medium transition-colors ${
                isAtMax ? 'font-semibold' : 'hover:bg-[color-mix(in_srgb,var(--md-sys-color-on-surface)_8%,transparent)]'
              }`}
              style={{
                backgroundColor: isAtMax
                  ? 'color-mix(in srgb, var(--md-sys-color-primary, #0284C7) 14%, transparent)'
                  : 'transparent',
                color: isAtMax ? 'var(--studio-text-accent, #075985)' : 'var(--studio-text-tertiary, #475569)',
              }}
            >
              {fillTemplate(s.policyMaxShort, { value: formatTokenDisplay(bounds.snappedMax, s.commonNotSet) })}
            </button>
          </div>
        </div>

        {description && (
          <p className="text-[11.5px] leading-relaxed" style={{ color: 'var(--md-sys-color-on-surface-variant, #475569)' }}>
            {description}
          </p>
        )}
      </div>

      <StudioSlider
        min={bounds.min}
        max={bounds.snappedMax}
        step={bounds.step}
        value={sliderValue}
        disabled={bounds.snappedMax <= bounds.min}
        onChange={onChange}
        ariaLabel={title}
        formatValue={(next) => formatTokenDisplay(next, s.commonNotSet)}
      />
    </div>
  );
};

/** 自定义模式智能输入卡片。 */
export const CustomFieldCard: React.FC<{
  title: string;
  badgeText: string;
  description?: string;
  unit: PolicyInputMode;
  onUnitChange: (mode: PolicyInputMode) => void;
  inputValue: string;
  onValueChange: (value: string) => void;
  helperText: string;
}> = ({ title, badgeText, description, unit, onUnitChange, inputValue, onValueChange, helperText }) => {
  const [focused, setFocused] = useState(false);

  return (
    <div
      className="flex flex-1 flex-col justify-between gap-2.5 rounded-xl border px-3.5 py-3.5"
      style={{
        backgroundColor: 'color-mix(in srgb, var(--md-sys-color-surface-variant, #E2E8F0) 45%, transparent)',
        borderColor: 'color-mix(in srgb, var(--md-sys-color-outline-variant, #CBD5E1) 60%, transparent)',
      }}
    >
      <div className="flex flex-col gap-1.5">
        <div className="flex w-full items-center justify-between gap-2">
          <span className="text-[12px] font-bold" style={{ color: 'var(--md-sys-color-on-surface, #0F172A)' }}>
            {title}
          </span>
          <span
            className="rounded-md px-1.5 py-0.5 text-[10px] font-bold"
            style={{
              backgroundColor: 'var(--md-sys-color-primary-container, #E0F2FE)',
              color: 'var(--md-sys-color-on-primary-container, #075985)',
            }}
          >
            {badgeText}
          </span>
        </div>

        {description && (
          <p className="text-[11.5px] leading-relaxed" style={{ color: 'var(--md-sys-color-on-surface-variant, #475569)' }}>
            {description}
          </p>
        )}
      </div>

      <div
        className="flex h-[38px] w-full items-center justify-between gap-2 rounded-lg border px-2 py-1"
        style={{
          backgroundColor: 'var(--md-sys-color-surface, #FFFFFF)',
          borderColor: focused
            ? 'var(--md-sys-color-primary, #0284C7)'
            : 'color-mix(in srgb, var(--md-sys-color-outline-variant, #CBD5E1) 50%, transparent)',
        }}
      >
        <input
          value={inputValue}
          onChange={(event) => onValueChange(event.target.value)}
          onFocus={() => setFocused(true)}
          onBlur={() => setFocused(false)}
          placeholder={unit === 'PERCENT' ? '54' : '500000'}
          className="min-w-0 flex-1 bg-transparent px-1 text-[14px] font-semibold outline-none"
          style={{ color: 'var(--md-sys-color-on-surface, #0F172A)' }}
        />

        <div
          className="flex shrink-0 items-center gap-0.5 rounded-md p-0.5"
          style={{
            backgroundColor: 'color-mix(in srgb, var(--md-sys-color-surface-variant, #E2E8F0) 70%, transparent)',
          }}
        >
          {(['TOKENS', 'PERCENT'] as PolicyInputMode[]).map((mode) => {
            const isSelected = unit === mode;
            return (
              <button
                key={mode}
                type="button"
                onClick={() => onUnitChange(mode)}
                className={`cursor-pointer rounded px-2 py-1 text-[10px] transition-colors ${
                  isSelected ? 'font-bold' : 'font-medium'
                }`}
                style={{
                  backgroundColor: isSelected ? 'var(--md-sys-color-primary, #0284C7)' : 'transparent',
                  color: isSelected
                    ? 'var(--md-sys-color-on-primary, #FFFFFF)'
                    : 'var(--md-sys-color-on-surface-variant, #475569)',
                }}
              >
                {mode === 'TOKENS' ? 'Tokens' : '%'}
              </button>
            );
          })}
        </div>
      </div>

      <span
        className="truncate text-[12px]"
        style={{ color: 'var(--md-sys-color-on-surface-variant, #475569)' }}
        title={helperText}
      >
        {helperText}
      </span>
    </div>
  );
};

/** 上下文容量分布卡片。 */
export const CapacityBarCard: React.FC<{ threshold: number; limit: number; capacity: number }> = ({
  threshold,
  limit,
  capacity,
}) => {
  const { s } = useTranslation();
  if (limit <= 0 || threshold <= 0 || capacity <= 0) return null;

  const totalScale = capacity > limit ? capacity : limit;
  const thresholdPct = Math.min(Math.max(threshold / totalScale, 0), 1);
  const limitPct = Math.min(Math.max(limit / totalScale, 0), 1);
  const compressPct = Math.max(limitPct - thresholdPct, 0);
  const reservePct = Math.max(1 - limitPct, 0);

  return (
    <div
      className="flex w-full flex-col gap-2.5 rounded-lg border px-3.5 py-3.5"
      style={{
        backgroundColor: 'var(--md-sys-color-surface-container-lowest, #F8FAFC)',
        borderColor: 'var(--md-sys-color-outline-variant, #CBD5E1)',
      }}
    >
      <div className="flex w-full flex-wrap items-center justify-between gap-2">
        <span className="text-[12px] font-bold" style={{ color: 'var(--md-sys-color-on-surface, #0F172A)' }}>
          {s.policyDistribution}
        </span>

        <div className="flex flex-wrap items-center gap-2.5">
          <LegendDot color="var(--studio-badge-success-dot, #065F46)" label={s.policyLegendNormal} />
          <LegendDot color="var(--studio-badge-warning-dot, #92400E)" label={s.policyLegendArchive} />
          <LegendDot
            color="var(--studio-text-muted, #4B5B70)"
            label={s.policyLegendUnused}
          />
        </div>
      </div>

      <div
        className="flex h-2.5 w-full overflow-hidden rounded-full"
        style={{ backgroundColor: 'var(--md-sys-color-surface-container-high, #E2E8F0)' }}
      >
        <div style={{ width: `${thresholdPct * 100}%`, backgroundColor: 'var(--studio-badge-success-dot, #065F46)' }} />
        {compressPct > 0.001 && (
          <div style={{ width: `${compressPct * 100}%`, backgroundColor: 'var(--studio-badge-warning-dot, #92400E)' }} />
        )}
        {reservePct > 0.001 && (
          <div
            style={{
              width: `${reservePct * 100}%`,
              backgroundColor: 'var(--md-sys-color-outline-variant, #CBD5E1)',
            }}
          />
        )}
      </div>

      <div className="flex w-full items-center justify-between">
        <span className="text-[10px]" style={{ color: 'var(--studio-text-tertiary, #475569)' }}>
          0
        </span>
        <span className="text-[10px] font-bold" style={{ color: 'var(--studio-text-warning, #78350F)' }}>
          {formatTokenDisplay(threshold, s.commonNotSet)}
        </span>
        <span className="text-[10px] font-bold" style={{ color: 'var(--studio-text-info, #075985)' }}>
          {formatTokenDisplay(limit, s.commonNotSet)}
        </span>
        <span className="text-[10px]" style={{ color: 'var(--studio-text-tertiary, #475569)' }}>
          {formatTokenDisplay(capacity, s.commonNotSet)}
        </span>
      </div>
    </div>
  );
};

const LegendDot: React.FC<{ color: string; label: string }> = ({ color, label }) => (
  <span className="inline-flex items-center gap-1">
    <Circle size={6} style={{ color, fill: color }} />
    <span className="text-[10px] font-medium" style={{ color: 'var(--md-sys-color-on-surface-variant, #475569)' }}>
      {label}
    </span>
  </span>
);
