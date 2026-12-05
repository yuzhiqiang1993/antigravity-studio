import React, { useMemo } from 'react';
import { StudioTooltip } from '../../../components/ui/StudioTooltip';
import type { SessionSummary } from '../../../domain/session/types';
import {
  formatCompactTokens,
  resolveModelContextProfile,
} from '../../../domain/model/contextWindow';
import { useConfigStore } from '../../../stores/useConfigStore';
import { useModelStore } from '../../../stores/useModelStore';
import { ContextUsageIndicator } from '../../../components/shared/ContextUsageIndicator';
import { formatBytes } from '../../../utils/format';

interface SessionCallsProps {
  session: SessionSummary;
  isZh: boolean;
}

function SessionCalls({ session, isZh }: SessionCallsProps) {
  const { callsDisplay, callsTooltip } = useMemo(() => {
    const calls = session.modelCallCount || 0;
    const steps = session.stepCount || 0;
    let tooltip: string;
    if (steps > 0 && calls > 0 && calls !== steps) {
      tooltip = isZh
        ? `对话 ${steps} 轮 · 模型调用 ${calls} 次`
        : `${steps} user turns · ${calls} model calls`;
    } else if (steps > 0) {
      tooltip = isZh ? `对话 ${steps} 轮` : `${steps} user turns`;
    } else if (calls > 0) {
      tooltip = isZh ? `模型调用 ${calls} 次` : `${calls} model calls`;
    } else {
      tooltip = isZh ? '暂无对话轮次记录' : 'No recorded turns';
    }

    let node: React.ReactNode;
    if (steps > 0 && calls > 0 && calls !== steps) {
      node = (
        <span className="text-[var(--studio-text-muted)]">
          <strong className="font-semibold text-[var(--studio-text-secondary)]">{steps}</strong>
          <span className="font-sans mx-0.5">{isZh ? '轮' : 't'}</span>
          <span className="mx-1 opacity-60">·</span>
          <strong className="font-semibold text-[var(--studio-text-secondary)]">{calls}</strong>
          <span className="font-sans ml-0.5">{isZh ? '次' : 'c'}</span>
        </span>
      );
    } else if (calls > 0 && steps === 0) {
      node = (
        <span className="text-[var(--studio-text-muted)]">
          <strong className="font-semibold text-[var(--studio-text-secondary)]">{calls}</strong>
          <span className="font-sans ml-0.5">{isZh ? '次调用' : ' calls'}</span>
        </span>
      );
    } else if (steps > 0) {
      node = (
        <span className="text-[var(--studio-text-muted)]">
          <strong className="font-semibold text-[var(--studio-text-secondary)]">{steps}</strong>
          <span className="font-sans ml-0.5">{isZh ? '轮对话' : ' turns'}</span>
        </span>
      );
    } else {
      node = <span className="text-[var(--studio-text-muted)] opacity-60">—</span>;
    }
    return { callsDisplay: node, callsTooltip: tooltip };
  }, [session.stepCount, session.modelCallCount, isZh]);

  return (
    <StudioTooltip text={callsTooltip} delay={380} className="inline-flex shrink-0">
      <div className="w-auto @[720px]:w-[108px] @[720px]:text-right pr-2.5 border-r border-[color-mix(in_srgb,var(--md-sys-color-outline-variant)_50%,transparent)] truncate cursor-default">
        {callsDisplay}
      </div>
    </StudioTooltip>
  );
}

interface SessionContextUsageProps {
  session: SessionSummary;
  isZh: boolean;
}

function SessionContextUsage({ session, isZh }: SessionContextUsageProps) {
  const config = useConfigStore((state) => state.config);
  const officialCatalog = useModelStore((state) => state.officialCatalog);

  const contextProfile = useMemo(
    () => resolveModelContextProfile(session.lastModelId, config, officialCatalog),
    [session.lastModelId, config, officialCatalog]
  );

  const { tokenText, tokenTooltip, isHighContext, isCriticalContext } = useMemo(() => {
    const ctxTokens = session.contextTokens || 0;
    const totalTokens = session.totalTokens || 0;
    const ctxWindow =
      contextProfile.workingLimit ??
      (session.contextBreakdown?.context_limit && session.contextBreakdown.context_limit > 0
        ? session.contextBreakdown.context_limit
        : null);
    const ctxPhysical =
      contextProfile.physicalLimit ??
      (session.contextBreakdown?.physical_context_limit &&
      session.contextBreakdown.physical_context_limit > 0
        ? session.contextBreakdown.physical_context_limit
        : null);
    const ctxRatio = ctxTokens > 0 && ctxWindow ? (ctxTokens / ctxWindow) * 100 : null;
    if (ctxTokens > 0) {
      const ratioPart =
        ctxRatio != null && ctxWindow
          ? ` (${ctxRatio.toFixed(1)}% / ${formatCompactTokens(ctxWindow)})`
          : '';
      const tipLines = [
        `${isZh ? '当前上下文 (Ctx)' : 'Context (Ctx)'}: ${ctxTokens.toLocaleString()} Tokens${ratioPart}`,
      ];
      if (ctxWindow) {
        const remaining = ctxWindow - ctxTokens;
        tipLines.push(
          remaining >= 0
            ? `${isZh ? '剩余可用' : 'Remaining'}: ${formatCompactTokens(remaining)}`
            : `${isZh ? '超出上限' : 'Over limit'}: ${formatCompactTokens(-remaining)}`
        );
      }
      if (ctxPhysical && ctxWindow && ctxPhysical !== ctxWindow) {
        tipLines.push(
          `${isZh ? '物理窗口' : 'Physical Window'}: ${formatCompactTokens(ctxPhysical)}`
        );
      }
      if (totalTokens > 0) {
        tipLines.push(
          `${isZh ? '累计消耗' : 'Cumulative'}: ${totalTokens.toLocaleString()} Tokens`
        );
      }
      return {
        tokenText: `Ctx ${formatCompactTokens(ctxTokens)}`,
        tokenTooltip: tipLines.join(' · '),
        isHighContext: ctxRatio != null && ctxRatio >= 75 && ctxRatio < 90,
        isCriticalContext: ctxRatio != null && ctxRatio >= 90,
      };
    }
    if (totalTokens <= 0) {
      return { tokenText: '', tokenTooltip: '', isHighContext: false, isCriticalContext: false };
    }
    return {
      tokenText: `${formatCompactTokens(totalTokens)} tok`,
      tokenTooltip: `${isZh ? '累计消耗' : 'Cumulative'}: ${totalTokens.toLocaleString()} Tokens`,
      isHighContext: false,
      isCriticalContext: false,
    };
  }, [session.contextTokens, session.totalTokens, session.contextBreakdown, contextProfile, isZh]);

  const contextToneClass = isCriticalContext
    ? 'font-semibold text-[var(--studio-text-error)]'
    : isHighContext
      ? 'font-semibold text-[var(--studio-text-warning)]'
      : 'font-medium text-[var(--studio-text-secondary)]';

  return (
    <div
      className="w-auto @[720px]:w-[116px] px-2.5 border-r border-[color-mix(in_srgb,var(--md-sys-color-outline-variant)_50%,transparent)] flex items-center justify-end shrink-0"
      onClick={(e) => e.stopPropagation()}
    >
      {tokenText ? (
        (session.contextTokens || 0) > 0 ? (
          <ContextUsageIndicator
            contextTokens={session.contextTokens}
            contextLimit={contextProfile}
            breakdown={session.contextBreakdown}
            size="xs"
            tooltipDelay={380}
            className="flex-row-reverse !px-0.5 !py-0.5 rounded-md hover:bg-[var(--md-sys-color-surface-variant)]/80"
          >
            <span className={`text-[11.5px] font-mono tabular-nums leading-none ${contextToneClass}`}>
              {tokenText}
            </span>
          </ContextUsageIndicator>
        ) : (
          <span className={`text-[11.5px] font-mono tabular-nums ${contextToneClass}`} title={tokenTooltip}>
            {tokenText}
          </span>
        )
      ) : (
        <span className="text-[var(--studio-text-muted)] opacity-60">—</span>
      )}
    </div>
  );
}

interface SessionCardTelemetryProps {
  session: SessionSummary;
  isZh: boolean;
}

export function SessionCardTelemetry({ session, isZh }: SessionCardTelemetryProps) {
  const sizeText = useMemo(() => formatBytes(session.sizeBytes), [session.sizeBytes]);
  const hasSize = (session.sizeBytes || 0) > 0;
  const isLargeFile = (session.sizeBytes || 0) >= 50 * 1024 * 1024;
  const sizeTooltip = hasSize
    ? isLargeFile
      ? isZh
        ? `本地存储：${sizeText}（超过 50 MB，可按需清理）`
        : `Local storage: ${sizeText} (over 50 MB)`
      : isZh
        ? `本地存储：${sizeText}`
        : `Local storage: ${sizeText}`
    : '';

  return (
    <div className="flex items-center shrink-0 font-mono text-[11.5px] tabular-nums whitespace-nowrap">
      {/* 1. 对话轮次 · 模型调用 */}
      <SessionCalls session={session} isZh={isZh} />

      {/* 2. 上下文水位（圆环右置与日志页同源，对称间距避免贴线） */}
      <SessionContextUsage session={session} isZh={isZh} />

      {/* 3. 文件体积 */}
      <StudioTooltip text={sizeTooltip} enabled={hasSize} delay={380} className="inline-flex shrink-0">
        <div className="w-auto @[720px]:w-[78px] pl-2.5 text-right shrink-0 cursor-default">
          {hasSize ? (
            <span
              className={
                isLargeFile
                  ? 'font-semibold text-[var(--studio-text-warning)]'
                  : 'text-[var(--studio-text-muted)]'
              }
            >
              {sizeText}
            </span>
          ) : (
            <span className="text-[var(--studio-text-muted)] opacity-60">—</span>
          )}
        </div>
      </StudioTooltip>
    </div>
  );
}
