import React, { useMemo } from 'react';
import { StudioTooltip } from '../../../components/ui/StudioTooltip';
import type { TranslationContext } from '../../../i18n';
import type { SessionSummary } from '../../../domain/session/types';
import { formatCompactTokens, type ModelContextProfile } from '../../../domain/model/contextWindow';
import { contextUsageLevel } from '../../../domain/model/contextBreakdown';
import { ContextUsageIndicator } from '../../../components/shared/ContextUsageIndicator';
import { BYTES_PER_MIB, formatBytes } from '../../../utils/format';

const LARGE_SESSION_MB = 50;

interface SessionCallsProps {
  session: SessionSummary;
  t: TranslationContext['t'];
}

function SessionCalls({ session, t }: SessionCallsProps) {
  const { callsDisplay, callsTooltip } = useMemo(() => {
    const calls = session.modelCallCount || 0;
    const steps = session.stepCount || 0;
    const showBoth = steps > 0 && calls > 0 && calls !== steps;
    let tooltip: string;
    if (showBoth) tooltip = t('sessionsTurnsAndCalls', { steps, calls });
    else if (steps > 0) tooltip = t('sessionsTurnsOnly', { steps });
    else if (calls > 0) tooltip = t('sessionsCallsOnly', { calls });
    else tooltip = t('sessionsNoTurns');

    let node: React.ReactNode;
    if (showBoth) {
      node = (
        <span className="text-[var(--studio-text-muted)]">
          <strong className="font-semibold text-[var(--studio-text-secondary)]">{steps}</strong>
          <span className="font-sans mx-0.5">{t('sessionsTurnAbbr')}</span>
          <span className="mx-1 opacity-60">·</span>
          <strong className="font-semibold text-[var(--studio-text-secondary)]">{calls}</strong>
          <span className="font-sans ml-0.5">{t('sessionsCallAbbr')}</span>
        </span>
      );
    } else if (steps > 0 || (calls > 0 && steps === 0)) {
      node = (
        <span className="text-[var(--studio-text-muted)]">
          <strong className="font-semibold text-[var(--studio-text-secondary)]">{steps || calls}</strong>
          <span className="font-sans ml-0.5">{t(steps ? 'sessionsTurnsUnit' : 'sessionsCallsUnit', { count: steps || calls })}</span>
        </span>
      );
    } else {
      node = <span className="text-[var(--studio-text-muted)] opacity-60">—</span>;
    }
    return { callsDisplay: node, callsTooltip: tooltip };
  }, [session.stepCount, session.modelCallCount, t]);

  return (
    <StudioTooltip text={callsTooltip} delay={380} className="inline-flex shrink-0">
      <div className="w-auto @[720px]:w-[108px] @[720px]:text-right pr-2.5 border-r border-[color-mix(in_srgb,var(--md-sys-color-outline-variant)_50%,transparent)] truncate cursor-default">
        {callsDisplay}
      </div>
    </StudioTooltip>
  );
}

interface SessionCardTelemetryProps extends SessionCallsProps {
  language: TranslationContext['language'];
  contextProfile?: ModelContextProfile;
}

function SessionContextUsage({ session, contextProfile, t, language }: SessionCardTelemetryProps) {
  const ctxTokens = session.contextTokens || 0;
  const totalTokens = session.totalTokens || 0;
  const limit = contextProfile?.workingLimit ?? session.contextBreakdown?.context_limit;
  const percent = limit && limit > 0 ? (ctxTokens / limit) * 100 : 0;
  const level = contextUsageLevel(percent);
  const contextToneClass = level === 'critical'
    ? 'font-semibold text-[var(--studio-text-error)]'
    : level === 'warning'
      ? 'font-semibold text-[var(--studio-text-warning)]'
      : 'font-medium text-[var(--studio-text-secondary)]';

  return (
    <div
      className="w-auto @[720px]:w-[116px] px-2.5 border-r border-[color-mix(in_srgb,var(--md-sys-color-outline-variant)_50%,transparent)] flex items-center justify-end shrink-0"
      onClick={(e) => e.stopPropagation()}
    >
      {ctxTokens > 0 ? (
        <ContextUsageIndicator
          contextTokens={ctxTokens}
          contextLimit={contextProfile}
          breakdown={session.contextBreakdown}
          size="xs"
          tooltipDelay={380}
          className="flex-row-reverse !px-0.5 !py-0.5 rounded-md hover:bg-[var(--md-sys-color-surface-variant)]/80"
        >
          <span className={`text-[11.5px] font-mono tabular-nums leading-none ${contextToneClass}`}>
            {t('trayDispatchContextShort')} {formatCompactTokens(ctxTokens)}
          </span>
        </ContextUsageIndicator>
      ) : totalTokens > 0 ? (
        <span
          className={`text-[11.5px] font-mono tabular-nums ${contextToneClass}`}
          title={t('sessionsCumulativeTokens', { tokens: totalTokens.toLocaleString(language) })}
        >
          {formatCompactTokens(totalTokens)} {t('quotaValueTokenUnit')}
        </span>
      ) : (
        <span className="text-[var(--studio-text-muted)] opacity-60">—</span>
      )}
    </div>
  );
}

export function SessionCardTelemetry({ session, contextProfile, t, language }: SessionCardTelemetryProps) {
  const sizeText = useMemo(() => formatBytes(session.sizeBytes), [session.sizeBytes]);
  const hasSize = (session.sizeBytes || 0) > 0;
  const isLargeFile = (session.sizeBytes || 0) >= LARGE_SESSION_MB * BYTES_PER_MIB;
  const sizeTooltip = hasSize
    ? t(isLargeFile ? 'sessionsStorageLarge' : 'sessionsStorage', { size: sizeText, limit: LARGE_SESSION_MB })
    : '';

  return (
    <div className="flex items-center shrink-0 font-mono text-[11.5px] tabular-nums whitespace-nowrap">
      {/* 1. 对话轮次 · 模型调用 */}
      <SessionCalls session={session} t={t} />

      {/* 2. 上下文水位（圆环右置与日志页同源，对称间距避免贴线） */}
      <SessionContextUsage session={session} contextProfile={contextProfile} t={t} language={language} />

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
