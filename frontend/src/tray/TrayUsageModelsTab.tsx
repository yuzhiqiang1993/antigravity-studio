import { readableModelName } from '../domain/model/modelDisplayName';
import React, { useMemo } from 'react';
import type { UsageModelBucket } from '../types/ipc';
import {
  compactTokens,
  formatCnyAmount,
  formatCount,
  formatUsdAmount,
  modelCostCoverage,
} from '../domain/usage/usageNumberFormatter';
import type { usageTokenColors } from '../domain/usage/usageTokens';
import { TrayExpandDetail } from './TrayExpandDetail';
import {
  getTrayLedgerContainerStyle,
  type TrayCopy,
} from './trayTokens';

interface TrayUsageModelsTabProps {
  copy: TrayCopy;
  isDark: boolean;
  isEn: boolean;
  cnyRate: number;
  modelBuckets: UsageModelBucket[];
  expandedModelId: string | null;
  onToggleExpandModel: (cardKey: string | null) => void;
  tokenColors: ReturnType<typeof usageTokenColors>;
}

type ModelRowProps = Pick<TrayUsageModelsTabProps,
  'isDark' | 'isEn' | 'cnyRate' | 'copy' | 'onToggleExpandModel' | 'tokenColors'
> & { cardKey: string; isExpanded: boolean; b: UsageModelBucket; idx: number; maxModelTokens: number };

function modelRowValues({ b, isExpanded, cnyRate, maxModelTokens, isDark }: ModelRowProps) {
  const inputTokens = (b.input ?? 0) + (b.cache_write ?? 0);
  const cacheReadTokens = b.cache_read ?? 0;
  const outputTokens = b.output ?? 0;
  const reasoningTokens = b.reasoning ?? 0;
  const unattributedTokens = b.unattributed ?? 0;
  const modelTokens = b.total_tokens ?? 0;
  const promptTotal = inputTokens + cacheReadTokens;
  const cachePct =
    promptTotal > 0 && cacheReadTokens > 0
      ? Math.round((cacheReadTokens / promptTotal) * 100)
      : null;

  const { pricingMatched, incomplete } = modelCostCoverage(b);
  const isUnpriced = !pricingMatched;
  const usdVal = b.cost_usd ?? 0;
  const cnyVal = usdVal * cnyRate;
  const costPrefix = incomplete ? '≥' : '';

  const sharePct =
    maxModelTokens > 0 && modelTokens > 0
      ? Math.min(100, Math.max(5, Math.round((modelTokens / maxModelTokens) * 100)))
      : 0;

  const modelName = readableModelName(b.id, b.display_name, null) || '—';

  const rowBg = isExpanded
    ? isDark
      ? 'color-mix(in srgb, var(--md-sys-color-primary) 12%, transparent)'
      : 'color-mix(in srgb, var(--md-sys-color-primary) 7%, transparent)'
    : 'transparent';
  return {
    inputTokens, cacheReadTokens, outputTokens, reasoningTokens, unattributedTokens,
    modelTokens, cachePct, isUnpriced, usdVal, cnyVal, costPrefix, sharePct, modelName, rowBg,
  };
}

type ModelRowView = ModelRowProps & ReturnType<typeof modelRowValues>;

function ModelRowSummary({ idx, b, modelName, modelTokens, isEn, copy, isUnpriced, costPrefix, cnyVal, sharePct }: ModelRowView) {
  return (
    <div className="px-3 pt-1.5 pb-1.5 flex flex-col gap-1">
      <div className="flex items-center gap-2 min-w-0">
        <span
          className="w-5 shrink-0 font-mono text-[11px] font-bold tabular-nums"
          style={{
            color:
              idx === 0
                ? 'var(--studio-text-accent)'
                : 'var(--studio-text-secondary)',
          }}
        >
          #{idx + 1}
        </span>

        <span
          className="flex-1 min-w-0 font-mono text-[11.5px] font-semibold text-[var(--studio-text-primary)] truncate"
          title={modelName}
        >
          {modelName}
        </span>

        <span
          title={
            isEn
              ? `${formatCount(b.calls ?? 0)} requests`
              : `${formatCount(b.calls ?? 0)} 次调用`
          }
          className="shrink-0 font-mono text-[11px] text-[var(--studio-text-secondary)] tabular-nums whitespace-nowrap"
        >
          {compactTokens(modelTokens)}
        </span>

        <div className="w-[62px] shrink-0 font-mono text-[11.5px] tabular-nums text-right whitespace-nowrap">
          {isUnpriced ? (
            <span className="text-[11px] font-sans text-[var(--studio-text-secondary)]">
              {copy.usage.unpriced}
            </span>
          ) : (
            <span className="font-semibold text-[var(--studio-text-primary)]">
              {costPrefix}¥{formatCnyAmount(cnyVal)}
            </span>
          )}
        </div>
      </div>

      {/* 相对消耗占比微条（2.5px） */}
      {sharePct > 0 && (
        <div
          className="ml-7 h-[2.5px] rounded-full overflow-hidden"
          style={{
            background: 'color-mix(in srgb, var(--md-sys-color-on-surface) 7%, transparent)',
          }}
        >
          <div
            className="h-full rounded-full transition-all"
            style={{
              width: `${sharePct}%`,
              backgroundColor:
                idx === 0
                  ? 'var(--md-sys-color-primary)'
                  : 'color-mix(in srgb, var(--md-sys-color-primary) 58%, transparent)',
            }}
          />
        </div>
      )}
    </div>
  );
}

function TokenBreakdown({ inputTokens, cacheReadTokens, outputTokens, reasoningTokens, unattributedTokens,
  modelTokens, isEn, tokenColors }: ModelRowView) {
  const tokens = [
    { key: 'input', amount: inputTokens, color: tokenColors.input, label: isEn ? 'In' : '输入' },
    { key: 'cacheRead', amount: cacheReadTokens, color: tokenColors.cacheRead, label: isEn ? 'Hit' : '缓存' },
    { key: 'output', amount: outputTokens, color: tokenColors.output, label: isEn ? 'Out' : '输出' },
    { key: 'reasoning', amount: reasoningTokens, color: tokenColors.reasoning, label: isEn ? 'Think' : '思考' },
    { key: 'unattributed', amount: unattributedTokens, color: tokenColors.unattributed, label: null },
  ];
  return (
    <>
      {modelTokens > 0 && (
        <div className="flex w-full overflow-hidden rounded-full h-1.5"
          style={{ background: 'color-mix(in srgb, var(--md-sys-color-on-surface) 7%, transparent)' }}>
          {tokens.map(({ key, amount, color, label }) => amount > 0 && (
            <div key={key} style={{ width: `${(amount / modelTokens) * 100}%`, backgroundColor: color }}
              className={label ? 'h-full min-w-[4px] border-r border-[var(--md-sys-color-surface)] last:border-r-0' : 'h-full min-w-[4px] last:border-r-0'} />
          ))}
        </div>
      )}
      <div className="flex items-center justify-between gap-1 text-[11px] tabular-nums">
        {tokens.map(({ key, amount, color, label }) => label && (
          <span key={key} className="inline-flex items-center gap-1 whitespace-nowrap">
            <span className="w-1.5 h-1.5 rounded-full shrink-0" style={{ backgroundColor: color }} />
            <span className="text-[var(--studio-text-secondary)]">{label}</span>
            <span className="font-mono font-semibold text-[var(--studio-text-primary)]">{compactTokens(amount)}</span>
          </span>
        ))}
      </div>
    </>
  );
}

const ModelRow = React.memo(function ModelRow(props: ModelRowProps) {
  const row = { ...props, ...modelRowValues(props) };
  const { cardKey, isExpanded, onToggleExpandModel, rowBg, b, isEn, isUnpriced, usdVal, costPrefix, cachePct, copy } = row;
  return (
    <div
      onClick={() => onToggleExpandModel(isExpanded ? null : cardKey)}
      className="transition-colors cursor-pointer group hover:bg-[color-mix(in_srgb,var(--md-sys-color-primary)_6%,transparent)]"
      style={{ background: rowBg }}
    >
      {/* 主行：#排名 + 完整模型名 | 总 Tokens (K/M/B) | 折算成本（调用次数下沉至点击展开详情，最大化模型名显示空间） */}
      <ModelRowSummary {...row} />

      {/* 点击原地平滑展开：Grid 高度展开 + 左侧 2px 主题色导轨自上而下延伸 */}
      <TrayExpandDetail isExpanded={isExpanded} spacingClassName="space-y-1.5">
        <div className="flex items-center justify-between gap-2 text-[var(--studio-text-secondary)]">
          <span className="truncate font-medium">
            {isEn
              ? `${formatCount(b.calls ?? 0)} reqs`
              : `${formatCount(b.calls ?? 0)} 次调用`}
          </span>
          <div className="flex items-center gap-2 shrink-0 font-mono tabular-nums">
            {!isUnpriced && (
              <span>{costPrefix}${formatUsdAmount(usdVal)}</span>
            )}
            {cachePct !== null && cachePct > 0 && (
              <span
                className="font-sans font-semibold"
                style={{ color: 'var(--studio-text-success)' }}
              >
                {copy.dispatch.cacheBadge(cachePct)}
              </span>
            )}
          </div>
        </div>

        <TokenBreakdown {...row} />
      </TrayExpandDetail>
    </div>
  );
});

/**
 * 热门模型消耗账本列表（单一圆角容器 + divide-y 分割行 + 底部相对消耗占比微条）：
 * - 折叠态固定展示「#排名 · 模型名称 | 调用次数 · 总 Tokens | 折算成本」四列对齐与相对占比条；
 * - 点击任一行原地滑出带左侧 2px 主题色导轨的四维 Token 构成（输入/缓存/输出/思考）与美元成本票据。
 */
export const TrayUsageModelsTab: React.FC<TrayUsageModelsTabProps> = ({
  copy,
  isDark,
  isEn,
  cnyRate,
  modelBuckets,
  expandedModelId,
  onToggleExpandModel,
  tokenColors,
}) => {
  const ledgerStyle = useMemo(() => getTrayLedgerContainerStyle(isDark), [isDark]);

  const maxModelTokens = useMemo(() => {
    return modelBuckets.reduce((largest, b) => Math.max(largest, b.total_tokens ?? 0), 0);
  }, [modelBuckets]);

  if (modelBuckets.length === 0) {
    return (
      <div
        className="flex-1 min-h-0 flex items-center justify-center text-center px-4 rounded-[12px]"
        style={ledgerStyle}
      >
        <span className="text-[11.5px] text-[var(--studio-text-secondary)] leading-relaxed">
          {isEn ? 'No model usage in this period' : '当前时间段暂无模型使用记录'}
        </span>
      </div>
    );
  }

  return (
    <div
      className="min-h-0 max-h-full rounded-[12px] overflow-hidden flex flex-col"
      style={ledgerStyle}
    >
      <div className="min-h-0 overflow-y-auto divide-y divide-[color-mix(in_srgb,var(--md-sys-color-outline-variant)_42%,transparent)] select-text">
        {modelBuckets.map((b, idx) => {
          const cardKey = b.id || String(idx);
          return (
            <ModelRow
              key={cardKey}
              isExpanded={expandedModelId === cardKey}
              {...{ cardKey, b, idx, maxModelTokens, onToggleExpandModel, copy, tokenColors, isDark, isEn, cnyRate }}
            />
          );
        })}
      </div>
    </div>
  );
};
