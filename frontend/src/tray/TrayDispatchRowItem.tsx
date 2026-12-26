import React from 'react';
import { isChineseLanguage, LANGUAGE_OPTIONS } from '../i18n/language.ts';
import { dictionaryFor } from '../i18n/lookup.ts';
import type { TickerAttribution } from '../domain/topology/tickerAttribution';
import type { AccountInfo, AccountQuotaSnapshot } from '../types';
import { formatDuration, formatTokens } from '../utils/format';
import { modelRouteDetails } from '../domain/model/modelRouteDetails';
import { ResolvedAccountTierBadge } from '../components/shared/ResolvedAccountTierBadge';
import { TrayExpandDetail } from './TrayExpandDetail';
import type { TrayCopy } from './trayTokens';

// 历史记录可能带有切换语言前的占位文案。
const UNRECORDED_STRATEGIES = new Set(
  LANGUAGE_OPTIONS.map(({ value }) => dictionaryFor(value).trayDispatchStrategyUnrecorded),
);

function compactSourceLabel(source: string, s: TrayCopy['s']): string {
  const name = source.trim();
  if (/antigravity for vs code/i.test(name)) return s.modelsOfficialHostExtensionShort;
  if (/antigravity ide/i.test(name)) return s.modelsOfficialHostIdeShort;
  if (/antigravity cli/i.test(name)) return s.modelsOfficialHostCliShort;
  if (/antigravity app/i.test(name)) return s.modelsOfficialHostAppShort;
  return name;
}

/**
 * 将 HH:mm:ss 紧凑为 HH:mm 用于账本第 4 列对齐，完整秒级时间在悬停与展开态展示。
 */
function compactMinuteTime(timeStr: string): string {
  if (!timeStr) return '--:--';
  const trimmed = timeStr.trim();
  const match = trimmed.match(/^(\d{1,2}:\d{2})(?::\d{2})?$/);
  if (match) {
    return match[1].padStart(5, '0');
  }
  return trimmed.slice(0, 5);
}

/**
 * 压缩单行调度说明：去掉已展示的账号后缀与翻译腔冗余词。
 */
function compactDispatchReason(reason: string, accountDisplay: string, s: TrayCopy['s']): string {
  if (!reason) return '';
  let text = reason.trim();
  if (accountDisplay && accountDisplay !== '--') {
    const escaped = accountDisplay.replace(/[.*+?^${}()|[\]\\]/g, '\\$&');
    text = text
      .replace(new RegExp(`[，,·]?\\s*由账号\\s*${escaped}(?:\\s*(?:响应|处理))?$`, 'i'), '')
      .replace(new RegExp(`^由账号\\s*${escaped}(?:\\s*(?:响应|处理))?$`, 'i'), '')
      .replace(new RegExp(`[，,]?\\s*分配给\\s*${escaped}$`, 'i'), '')
      .replace(new RegExp(`\\s*·\\s*账号\\s*${escaped}$`, 'i'), '')
      .replace(new RegExp(`\\s*·\\s*Account\\s*${escaped}$`, 'i'), '')
      .replace(new RegExp(`[：:]\\s*${escaped}$`, 'i'), '')
      .replace(new RegExp(`\\s+to\\s+${escaped}$`, 'i'), '');
  }
  return text
    .replace(/^按周额度刷新时间$/, s.trayDispatchReasonWeeklyReset)
    .replace(/^优先使用客户端登录账号$/, s.trayDispatchReasonHost)
    .replace(/^沿用当前绑定的账号$/, s.trayDispatchReasonSticky)
    .replace(/^已为当前会话绑定账号$/, s.trayDispatchReasonBound)
    .replace(/^主账号暂不可用，切至备用账号$/, s.trayDispatchReasonFailover)
    .replace(/^遇到错误自动重试，改用备用账号$/, s.trayDispatchReasonRetry)
    .replace(/^按负载均衡$/, s.trayDispatchReasonRoundRobin);
}

interface TrayDispatchRowItemProps {
  dispatch: TickerAttribution;
  isExpanded: boolean;
  isDark: boolean;
  copy: TrayCopy;
  account?: AccountInfo;
  quotaSnapshot?: AccountQuotaSnapshot | null;
  onToggle: (id: string) => void;
}

function dispatchRowValues({ dispatch, copy, isDark, isExpanded }: TrayDispatchRowItemProps) {
  const { language, s, t } = copy;
  const accountDisplay = dispatch.official
    ? dispatch.account
    : dispatch.provider || '--';

  const hasDifferentHost = Boolean(
    dispatch.hostAccount && dispatch.account && dispatch.hostAccount !== dispatch.account,
  );

  const rawStrategyText = dispatch.official ? dispatch.strategyLabel : s.trayDispatchThirdPartyService;
  const showStrategyText = Boolean(rawStrategyText && !UNRECORDED_STRATEGIES.has(rawStrategyText));

  const dotColor = dispatch.isPending
    ? 'var(--studio-badge-active-dot)'
    : dispatch.statusTone === 'error'
      ? 'var(--studio-badge-error-dot)'
      : dispatch.statusTone === 'success'
        ? 'var(--studio-badge-success-dot)'
        : 'var(--studio-text-muted)';

  const baseReason = compactDispatchReason(dispatch.reason, accountDisplay, s);

  const raw = (dispatch.statusText || '').trim();
  const pendingShortText = (() => {
    if (!raw) return s.trayDispatchInFlightStatus;
    if (dispatch.actionKind === 'background_task') {
      const count = Math.floor(dispatch.backgroundTaskCount ?? 0) || Number.parseInt(raw, 10);
      return count > 1 ? t('trayDispatchBackgroundTasksShort', { count }) : s.trayDispatchBackgroundTaskShort;
    }
    if (dispatch.actionKind === 'thinking' || (!dispatch.actionKind && dispatch.phase === 'THINKING')) {
      return s.trayDispatchThinkingShort;
    }
    if (dispatch.actionKind === 'responding' || (!dispatch.actionKind && dispatch.phase === 'STREAMING_BACK')) {
      return s.trayDispatchStreamingShort;
    }
    if (!dispatch.actionKind && !dispatch.phase) {
      if (/思考|think/i.test(raw)) return s.trayDispatchThinkingShort;
      if (/生成|输出|stream/i.test(raw)) return s.trayDispatchStreamingShort;
    }
    return raw.length > 4 && isChineseLanguage(language) ? raw.slice(0, 4) : raw;
  })();

  const pendingTitle = dispatch.actionTarget
    ? `${dispatch.statusText || pendingShortText} · ${dispatch.actionTarget}`
    : dispatch.statusText || pendingShortText;

  const code = raw.match(/\((\d{3})\)/)?.[1];
  const errorShortText = code ? t('trayDispatchFailedCode', { code }) : raw || s.activityFilterFailedStatus;

  const rowBg = isExpanded
    ? isDark
      ? 'color-mix(in srgb, var(--md-sys-color-primary) 12%, transparent)'
      : 'color-mix(in srgb, var(--md-sys-color-primary) 7%, transparent)'
    : dispatch.isPending
      ? 'color-mix(in srgb, var(--md-sys-color-primary) 8%, transparent)'
      : 'transparent';
  const routeDetails = modelRouteDetails({
    requested: dispatch.requestedModelLabel,
    upstream: dispatch.upstreamModel,
    response: dispatch.responseModel,
  }, language);
  return {
    routeDetails,
    accountDisplay,
    hasDifferentHost,
    rawStrategyText,
    showStrategyText,
    dotColor,
    baseReason,
    pendingShortText,
    pendingTitle,
    errorShortText,
    rowBg,
  };
}

type DispatchRowView = TrayDispatchRowItemProps & ReturnType<typeof dispatchRowValues>;

function DispatchRowSummary({
  dispatch,
  copy,
  isExpanded,
  dotColor,
  routeDetails,
  pendingShortText,
  pendingTitle,
  errorShortText,
}: DispatchRowView) {
  return (
    <div className="px-3 min-h-[37px] py-1.5 flex items-center justify-between gap-2.5 min-w-0">
      {/* 第 1 列：状态点 + 请求模型 (+ 子代理简标) */}
      <div className="flex-1 min-w-0 flex items-center gap-2 overflow-hidden">
        <span
          className={`w-1.5 h-1.5 rounded-full shrink-0 ${
            dispatch.isPending ? 'studio-dot-gentle' : ''
          }`}
          style={{ backgroundColor: dotColor }}
        />
        <span
          title={routeDetails}
          className={`font-mono text-[12px] font-semibold truncate ${
            isExpanded || dispatch.isPending
              ? 'text-[var(--studio-text-accent)]'
              : 'text-[var(--studio-text-primary)]'
          }`}
        >
          {dispatch.displayModel}
        </span>
        {dispatch.isSubagent && (
          <span
            className="px-1.5 py-[0.5px] rounded text-[11px] font-semibold shrink-0 whitespace-nowrap"
            style={{
              background:
                'color-mix(in srgb, var(--md-sys-color-secondary) 14%, transparent)',
              color: 'var(--md-sys-color-secondary)',
            }}
          >
            {copy.s.trayDispatchSubagentBadge}
          </span>
        )}
      </div>

      {/* 右侧：状态/耗时 + 紧凑时间（自适应宽度，绝不发生文字重叠） */}
      <div className="flex items-center gap-2 shrink-0 font-mono text-[11.5px] tabular-nums whitespace-nowrap">
        {dispatch.isPending ? (
          <span
            className="max-w-[112px] truncate font-semibold"
            style={{ color: 'var(--studio-text-accent)' }}
            title={pendingTitle}
          >
            {pendingShortText}
          </span>
        ) : dispatch.statusTone === 'error' ? (
          <span
            className="max-w-[112px] truncate font-semibold"
            style={{ color: 'var(--md-sys-color-error)' }}
            title={`${dispatch.statusText} · ${formatDuration(dispatch.durationMs)}`}
          >
            {errorShortText}
          </span>
        ) : (
          <span className="font-semibold text-[var(--studio-text-primary)]">
            {formatDuration(dispatch.durationMs)}
          </span>
        )}

        <span
          title={dispatch.timeStr}
          className="w-[36px] text-right text-[11px] text-[var(--studio-text-secondary)]"
        >
          {compactMinuteTime(dispatch.timeStr)}
        </span>
      </div>
    </div>
  );
}

function DispatchMetrics({
  dispatch,
  copy,
}: Pick<TrayDispatchRowItemProps, 'dispatch' | 'copy'>) {
  return (
    <>
      {((dispatch.contextTokens != null && dispatch.contextTokens > 0) ||
        (dispatch.outputTokens != null && dispatch.outputTokens > 0) ||
        (dispatch.totalTokens != null && dispatch.totalTokens > 0) ||
        (dispatch.firstTokenMs != null && dispatch.firstTokenMs > 0) ||
        (dispatch.tokensPerSecond != null && dispatch.tokensPerSecond > 0) ||
        (dispatch.cacheHitPercent != null && dispatch.cacheHitPercent > 0)) && (
        <div className="flex flex-wrap items-center gap-x-3 gap-y-0.5 font-mono text-[11px] tabular-nums">
          {dispatch.contextTokens != null && dispatch.contextTokens > 0 ? (
            <span className="inline-flex items-baseline gap-1">
              <span className="text-[var(--studio-text-secondary)]">{copy.s.trayDispatchContextShort}</span>
              <span className="font-semibold text-[var(--studio-text-primary)]">
                {formatTokens(dispatch.contextTokens)}
              </span>
            </span>
          ) : dispatch.totalTokens != null && dispatch.totalTokens > 0 ? (
            <span className="inline-flex items-baseline gap-1">
              <span className="text-[var(--studio-text-secondary)]">{copy.s.trayDispatchTotalShort}</span>
              <span className="font-semibold text-[var(--studio-text-primary)]">
                {formatTokens(dispatch.totalTokens)}
              </span>
            </span>
          ) : null}
          {dispatch.outputTokens != null && dispatch.outputTokens > 0 && (
            <span className="inline-flex items-baseline gap-1">
              <span className="text-[var(--studio-text-secondary)]">{copy.s.trayDispatchOutputShort}</span>
              <span className="font-semibold text-[var(--studio-text-primary)]">
                {formatTokens(dispatch.outputTokens)}
              </span>
            </span>
          )}
          {dispatch.tokensPerSecond != null && dispatch.tokensPerSecond > 0 ? (
            <span className="inline-flex items-baseline gap-1">
              <span className="font-semibold text-[var(--studio-text-primary)]">
                {Math.round(dispatch.tokensPerSecond)}
              </span>
              <span className="text-[var(--studio-text-secondary)]">{copy.s.trayTokensPerSecondUnit}</span>
            </span>
          ) : dispatch.firstTokenMs != null && dispatch.firstTokenMs > 0 ? (
            <span className="inline-flex items-baseline gap-1">
              <span className="text-[var(--studio-text-secondary)]">{copy.s.trayDispatchTtftShort}</span>
              <span className="font-semibold text-[var(--studio-text-primary)]">
                {formatDuration(dispatch.firstTokenMs)}
              </span>
            </span>
          ) : null}
          {dispatch.cacheHitPercent != null && dispatch.cacheHitPercent > 0 && (
            <span
              className="font-sans font-semibold"
              style={{ color: 'var(--studio-text-success)' }}
            >
              {copy.t('trayDispatchCacheBadge', { pct: Math.round(dispatch.cacheHitPercent) })}
            </span>
          )}
        </div>
      )}
    </>
  );
}

function DispatchReceipt({
  dispatch,
  copy,
  isExpanded,
  showStrategyText,
  rawStrategyText,
  baseReason,
  hasDifferentHost,
  accountDisplay,
  routeDetails,
  account,
  quotaSnapshot,
  isDark,
}: DispatchRowView) {
  return (
    <TrayExpandDetail isExpanded={isExpanded} spacingClassName="space-y-1">
      {/* 1. 客户端来源 · 策略与选号原因 | 完整秒级时间戳 */}
      <div className="flex items-center justify-between gap-2 min-w-0">
        <div className="flex items-center gap-1.5 min-w-0 truncate">
          <span className="font-semibold text-[var(--studio-text-primary)] shrink-0">
            {compactSourceLabel(dispatch.source, copy.s)}
          </span>
          {showStrategyText && (
            <>
              <span className="text-[var(--studio-text-muted)] shrink-0">·</span>
              <span className="font-semibold text-[var(--studio-text-accent)] shrink-0">
                {rawStrategyText}
              </span>
            </>
          )}
          {baseReason && (
            <>
              <span className="text-[var(--studio-text-muted)] shrink-0">·</span>
              <span className="text-[var(--studio-text-secondary)] truncate">
                {baseReason}
              </span>
            </>
          )}
        </div>
        <span className="font-mono text-[11px] tabular-nums text-[var(--studio-text-secondary)] shrink-0">
          {dispatch.timeStr}
        </span>
      </div>

      {/* 2. 实际调度账号完整邮箱（不并排宿主邮箱，保证长邮箱一字不落完整呈现） */}
      <div
        className="flex items-center gap-1.5 min-w-0 truncate"
        title={
          hasDifferentHost
            ? copy.t('trayDispatchDetailHost', { host: dispatch.hostAccount, serving: accountDisplay })
            : accountDisplay
        }
      >
        <span className="text-[var(--studio-text-secondary)] shrink-0">
          {copy.s.trayDispatchDetailServing}
        </span>
        <span className="font-mono font-semibold text-[var(--studio-text-primary)] truncate">
          {accountDisplay}
        </span>
        {account && (
          <ResolvedAccountTierBadge
            account={account}
            snapshot={quotaSnapshot ?? null}
            isDark={isDark}
            size="xs"
          />
        )}
      </div>

      <div className="whitespace-pre-line [overflow-wrap:anywhere] text-[var(--studio-text-secondary)]">
        {routeDetails}
      </div>

      {/* 3. 活跃动作目标摘要（如后台任务 toolSummary） */}
      {dispatch.isPending && dispatch.actionTarget && (
        <div
          className="flex items-center gap-1.5 min-w-0 truncate"
          title={`${dispatch.statusText} · ${dispatch.actionTarget}`}
        >
          <span className="text-[var(--studio-text-accent)] font-semibold shrink-0">
            {dispatch.statusText}:
          </span>
          <span className="font-mono text-[var(--studio-text-primary)] truncate">
            {dispatch.actionTarget}
          </span>
        </div>
      )}

      {/* 4. 上下文、输出、速率与缓存命中率账本（标签与数值分色，提升扫读对比度） */}
      <DispatchMetrics dispatch={dispatch} copy={copy} />
    </TrayExpandDetail>
  );
}

/**
 * 账本式单条调度记录行：
 * - 折叠态固定为 37px 单行三列对齐（状态点+完整模型名 | 自适应状态/耗时 | 38px 时间），主行不展示账号；
 * - 点击原地滑出带左侧 2px 主题色导轨的内嵌归因票据，完整呈现实际调度账号、来源、策略、模型路由及 Token/速率指标。
 */
const TrayDispatchRowItemComponent: React.FC<TrayDispatchRowItemProps> = (props) => {
  const row = { ...props, ...dispatchRowValues(props) };
  return (
    <div
      onClick={() => row.onToggle(row.dispatch.id)}
      className="transition-colors cursor-pointer group hover:bg-[color-mix(in_srgb,var(--md-sys-color-primary)_6%,transparent)]"
      style={{ background: row.rowBg }}
    >
      <DispatchRowSummary {...row} />
      <DispatchReceipt {...row} />
    </div>
  );
};

export const TrayDispatchRowItem = React.memo(TrayDispatchRowItemComponent);
