import type React from 'react';
import { Pencil } from 'lucide-react';
import { fillTemplate } from '../../../i18n/interpolate.ts';
import type { I18nDictionary } from '../../../i18n';
import { StudioTooltip } from '../../../components/ui/StudioTooltip';
import type { UniversalModelCardUiState } from '../../../domain/model/types';

/** 计算可用上下文占模型物理总窗的刻度百分比（返回 null 表示不显示比例条填充）。 */
function computeAllocationRatio(state: UniversalModelCardUiState): number | null {
  const total = state.contextTokens;
  const effective = state.effectiveContextTokens;
  if (!total || total <= 0 || !effective || effective <= 0) return null;
  const pct = Math.round((effective / total) * 100);
  return Math.max(6, Math.min(100, pct));
}

/** 生成自适应主题的双色渐变进度条样式（停用模型退让为中性灰）。 */
function getAllocationBarStyle(ratio: number, isCustom: boolean, isEnabled: boolean): React.CSSProperties {
  if (!isEnabled) {
    return {
      width: `${ratio}%`,
      backgroundColor: 'color-mix(in srgb, var(--md-sys-color-outline) 52%, transparent)',
    };
  }
  return {
    width: `${ratio}%`,
    background: isCustom
      ? 'linear-gradient(90deg, var(--md-sys-color-primary) 0%, color-mix(in srgb, var(--md-sys-color-primary) 46%, var(--md-sys-color-tertiary)) 100%)'
      : 'linear-gradient(90deg, color-mix(in srgb, var(--md-sys-color-primary) 56%, var(--md-sys-color-secondary)) 0%, color-mix(in srgb, var(--md-sys-color-tertiary) 44%, var(--md-sys-color-primary)) 100%)',
  };
}

export function ModelContextMeter({ state, s }: { state: UniversalModelCardUiState; s: I18nDictionary }) {
  const ratio = computeAllocationRatio(state);
  const trackBg =
    'color-mix(in srgb, var(--md-sys-color-primary) 9%, color-mix(in srgb, var(--md-sys-color-on-surface) 9%, transparent))';

  return (
    <StudioTooltip text={s.modelsCompressionPolicyLabel} position="above">
      <button
        type="button"
        onClick={state.onEditCompressionPolicy}
        aria-label={fillTemplate(s.modelsLabelValue, { label: s.modelsCompressionPolicyLabel, value: state.compressionLabel })}
        className="group/ctx flex w-full cursor-pointer flex-col gap-1.5 rounded-[10px] border border-transparent px-2.5 py-2 text-left transition-colors duration-150 hover:border-[var(--studio-badge-active-border)] active:scale-[0.99]"
        style={{
          backgroundColor: 'color-mix(in srgb, var(--md-sys-color-surface-variant) 44%, transparent)',
        }}
      >
        <div className="flex w-full items-center justify-between gap-2">
          <span className="flex min-w-0 items-center gap-1.5">
            <span className="shrink-0 text-[11.5px] font-medium" style={{ color: 'var(--studio-text-muted)' }}>
              {s.modelsContextLimitLabel}
            </span>
            <span
              className={`truncate text-[12.5px] font-bold ${
                /\d/.test(state.compressionLabel) ? 'font-mono tabular-nums' : ''
              }`}
              style={{ color: state.isEnabled ? 'var(--studio-text-primary)' : 'var(--studio-text-muted)' }}
            >
              {state.compressionLabel}
            </span>
            {state.isCompressionCustom && (
              <span
                className={`inline-flex h-[18px] shrink-0 items-center rounded border px-1.5 text-[11px] font-semibold leading-none ${
                  state.isEnabled ? 'studio-badge-active' : 'studio-badge-neutral'
                }`}
              >
                {s.modelsContextCustomBadge}
              </span>
            )}
          </span>
          <Pencil
            size={11}
            className="shrink-0 transition-colors group-hover/ctx:text-[var(--studio-text-accent)]"
            style={{ color: 'var(--studio-text-muted)' }}
          />
        </div>
        <div className="h-1 w-full overflow-hidden rounded-full" style={{ backgroundColor: trackBg }}>
          {ratio !== null && (
            <div
              className="h-full rounded-full transition-all duration-300 ease-out"
              style={getAllocationBarStyle(ratio, state.isCompressionCustom, state.isEnabled)}
            />
          )}
        </div>
      </button>
    </StudioTooltip>
  );
}
