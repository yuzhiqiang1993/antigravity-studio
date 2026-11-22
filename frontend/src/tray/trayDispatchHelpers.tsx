import React from 'react';
import { StudioTierBadge } from '../components/StudioTierBadge';
import { familyQuotaBuckets, lowestQuota } from '../domain/quota/quotaBuckets';
import { resolveAccountTierBadge, tierBadgeStyle } from '../domain/quota/tierBadgeStyle';
import type { ResolvedTier } from '../domain/quota/tierResolver';
import { quotaColorVar, type PoolWindowQuota } from '../domain/quota/types';
import type { TickerAttribution } from '../domain/topology/tickerAttribution';
import type {
  AccountInfo,
  AccountQuotaSnapshot,
  AppConfig,
  ModelQuotaInfo,
} from '../types';
import { formatDuration, formatTokens } from '../utils/format';
import { readableModelName } from '../utils/modelDisplayName';
import type { TrayCopy } from './trayTokens';

export function normalizeExcludedSet(
  excludedIds: string[] | undefined,
  accounts: AccountInfo[]
): Set<string> {
  const byEmail = new Map(
    accounts.map((account) => [
      String(account.profile?.email || '').trim().toLowerCase(),
      account.id,
    ])
  );
  return new Set(
    (excludedIds || [])
      .map((raw) => String(raw || '').trim())
      .filter(Boolean)
      .map((id) => byEmail.get(id.toLowerCase()) || id)
  );
}

export function formatSlotPercent(slot: ModelQuotaInfo): number {
  if (slot.isExhausted) return 0;
  if (typeof slot.remainingFraction === 'number' && Number.isFinite(slot.remainingFraction)) {
    const clamped = Math.max(0, Math.min(1, slot.remainingFraction));
    const pct = Math.round(clamped * 100);
    return pct === 0 && clamped > 0 ? 1 : pct;
  }
  if (typeof slot.percentage === 'number' && Number.isFinite(slot.percentage)) {
    return Math.round(Math.max(0, Math.min(100, slot.percentage)));
  }
  return 0;
}

export function renderTierBadge(
  tier: ResolvedTier | null,
  options?: {
    snapshot?: AccountQuotaSnapshot;
    fallbackTier?: string | null;
    isDark?: boolean;
    size?: 'xs' | 'sm' | 'md';
  },
) {
  if (!tier && !options?.snapshot && !options?.fallbackTier) return null;
  const isDark = options?.isDark === true;
  const badge = options?.snapshot
    ? resolveAccountTierBadge(options.snapshot, options.fallbackTier ?? tier, isDark)
    : null;
  const finalTier = badge?.tier ?? tier;
  if (!finalTier) return null;
  const label =
    finalTier === 'ULTRA'
      ? 'Ultra'
      : finalTier === 'ENTERPRISE'
        ? 'Enterprise'
        : finalTier === 'PRO'
          ? 'Pro'
          : 'Free';
  const style = badge?.style ?? tierBadgeStyle(finalTier, isDark);
  return <StudioTierBadge tier={finalTier} label={label} style={style} size={options?.size ?? 'xs'} />;
}

export interface QuotaSummaryDisplay {
  text: string;
  tone: 'error' | 'warn' | 'muted' | 'normal';
}

export function buildAccountQuotaDisplay(
  acc: AccountInfo,
  quotaSnap: AccountQuotaSnapshot | undefined,
  copy: TrayCopy
): QuotaSummaryDisplay {
  const isClaudeRep =
    acc.gemini_status === 'RESTRICTED' && acc.claude_status !== 'RESTRICTED';
  const repFamily = isClaudeRep ? 'claude' : 'gemini';

  if (
    acc.has_usable_credential === false ||
    String(acc.status || '').trim().toUpperCase() === 'EXPIRED'
  ) {
    return { text: copy.dispatch.credentialExpired, tone: 'error' };
  }

  const isForbidden = Boolean(
    quotaSnap?.isForbidden ||
      (quotaSnap as { is_forbidden?: boolean } | undefined)?.is_forbidden
  );
  if (isForbidden) {
    return { text: copy.dispatch.forbidden403, tone: 'error' };
  }

  if (!quotaSnap) {
    return { text: copy.dispatch.pendingFetch, tone: 'muted' };
  }

  const groups = quotaSnap.groups ?? [];
  const fiveHour = lowestQuota(familyQuotaBuckets(groups, repFamily, '5h'));
  const weekly = lowestQuota(familyQuotaBuckets(groups, repFamily, 'weekly'));

  const parts: string[] = [];
  let minPct = 100;
  if (fiveHour) {
    const pct = formatSlotPercent(fiveHour);
    minPct = Math.min(minPct, pct);
    parts.push(`${copy.dispatch.fiveHourPrefix} ${pct}%`);
  }
  if (weekly) {
    const pct = formatSlotPercent(weekly);
    minPct = Math.min(minPct, pct);
    parts.push(`${copy.dispatch.weeklyPrefix} ${pct}%`);
  }

  if (parts.length === 0) {
    return {
      text: quotaSnap.isError ? copy.dispatch.fetchError : '—',
      tone: quotaSnap.isError ? 'warn' : 'muted',
    };
  }

  return {
    text: parts.join(' · '),
    tone: minPct <= 5 ? 'error' : minPct <= 15 ? 'warn' : 'normal',
  };
}

export function compactSourceLabel(source: string): string {
  const s = source.trim();
  if (/antigravity for vs code/i.test(s)) return 'VS Code';
  if (/antigravity ide/i.test(s)) return 'IDE';
  if (/antigravity cli/i.test(s)) return 'CLI';
  if (/antigravity app/i.test(s)) return 'App';
  return s;
}

/**
 * 将 HH:mm:ss 紧凑为 HH:mm 用于账本第 4 列对齐，完整秒级时间在悬停与展开态展示。
 */
export function compactMinuteTime(timeStr: string): string {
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
export function compactDispatchReason(reason: string, accountDisplay: string): string {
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
    .replace(/^按周额度刷新时间$/, '按周重置时间选号')
    .replace(/^优先使用客户端登录账号$/, '使用当前登录账号')
    .replace(/^沿用当前绑定的账号$/, '沿用会话绑定账号')
    .replace(/^已为当前会话绑定账号$/, '新绑定会话账号')
    .replace(/^主账号暂不可用，切至备用账号$/, '主号不可用，已切备用号')
    .replace(/^遇到错误自动重试，改用备用账号$/, '重试并改用备用号')
    .replace(/^按负载均衡$/, '按权重轮流分配');
}

export function formatCompactPoolPercent(rawPercent: number): string {
  if (!Number.isFinite(rawPercent) || rawPercent <= 0) return '0%';
  const clamped = Math.min(100, rawPercent);
  const rounded = Math.round(clamped);
  return `${rounded === 0 ? 1 : rounded}%`;
}

export const PoolWindowValue: React.FC<{
  label: string;
  quota: PoolWindowQuota | null;
}> = ({ label, quota }) => {
  const pct = quota?.overallPercentage ?? 0;
  return (
    <span className="inline-flex items-baseline gap-1 whitespace-nowrap">
      <span className="text-[11px] font-medium text-[var(--studio-text-secondary)]">
        {label}
      </span>
      <span
        className="font-mono text-[11.5px] font-bold tabular-nums"
        style={{
          color:
            quota != null
              ? quotaColorVar(pct)
              : 'var(--studio-text-muted)',
        }}
      >
        {quota != null ? formatCompactPoolPercent(pct) : '--'}
      </span>
    </span>
  );
};

export interface TrayDispatchRowItemProps {
  dispatch: TickerAttribution;
  isExpanded: boolean;
  isDark: boolean;
  copy: TrayCopy;
  appConfig: AppConfig | null;
  accountTierBadge?: React.ReactNode;
  onToggle: () => void;
}

function dispatchRowValues({ dispatch, copy, appConfig, isDark, isExpanded }: TrayDispatchRowItemProps) {
  const accountDisplay = dispatch.official
    ? dispatch.account
    : dispatch.provider || '--';

  const modelDisplay = readableModelName(
    dispatch.requestedModel || dispatch.runtimeModel,
    dispatch.official && dispatch.requestedModel
      ? dispatch.requestedModel
      : dispatch.displayModel,
    appConfig
  );
  const rowUpstreamModel = (
    dispatch.responseModel ||
    dispatch.upstreamModel ||
    ''
  )
    .replace(/^models\//i, '')
    .trim();
  const isUpstreamDifferent = Boolean(
    rowUpstreamModel &&
      rowUpstreamModel.toLowerCase() !==
        modelDisplay.replace(/^models\//i, '').toLowerCase()
  );
  const activeModelText = (isUpstreamDifferent ? rowUpstreamModel : modelDisplay).replace(
    /^models\//i,
    ''
  );

  const hasDifferentHost = Boolean(
    dispatch.hostAccount &&
      dispatch.account &&
      dispatch.hostAccount !== dispatch.account
  );

  const rawStrategyText = dispatch.official
    ? dispatch.strategyLabel
    : copy.dispatch.thirdPartyService;
  const showStrategyText = Boolean(
    rawStrategyText &&
      rawStrategyText !== copy.dispatch.strategyUnrecorded &&
      rawStrategyText !== '策略未记录' &&
      rawStrategyText !== 'Strategy not recorded'
  );

  const dotColor = dispatch.isPending
    ? 'var(--studio-badge-active-dot, #075985)'
    : dispatch.statusTone === 'error'
      ? 'var(--studio-badge-error-dot, #B91C1C)'
      : dispatch.statusTone === 'success'
        ? 'var(--studio-badge-success-dot, #065F46)'
        : 'var(--studio-text-muted)';

  const baseReason = compactDispatchReason(dispatch.reason, accountDisplay);

  const pendingShortText = (() => {
    const raw = (dispatch.statusText || '').trim();
    if (!raw) return copy.dispatch.inFlightStatus;
    if (/思考|think/i.test(raw)) return copy.isEn ? 'Think' : '思考中';
    if (/生成|输出|stream/i.test(raw)) return copy.isEn ? 'Stream' : '生成中';
    return raw.length > 4 && !copy.isEn ? raw.slice(0, 4) : raw;
  })();

  const errorShortText = (() => {
    const raw = (dispatch.statusText || '').trim();
    if (!raw) return copy.isEn ? 'Failed' : '失败';
    const codeMatch = raw.match(/\((\d{3})\)/);
    if (codeMatch) {
      return copy.isEn ? `Err ${codeMatch[1]}` : `失败 (${codeMatch[1]})`;
    }
    return raw;
  })();

  const rowBg = isExpanded
    ? isDark
      ? 'color-mix(in srgb, var(--md-sys-color-primary) 12%, transparent)'
      : 'color-mix(in srgb, var(--md-sys-color-primary) 7%, transparent)'
    : dispatch.isPending
      ? 'color-mix(in srgb, var(--md-sys-color-primary) 8%, transparent)'
      : 'transparent';
  return { accountDisplay, modelDisplay, rowUpstreamModel, isUpstreamDifferent, activeModelText,
    hasDifferentHost, rawStrategyText, showStrategyText, dotColor, baseReason, pendingShortText, errorShortText, rowBg };
}

type DispatchRowView = TrayDispatchRowItemProps & ReturnType<typeof dispatchRowValues>;

function DispatchRowSummary({ dispatch, copy, isExpanded, dotColor, isUpstreamDifferent, modelDisplay,
  rowUpstreamModel, activeModelText, pendingShortText, errorShortText }: DispatchRowView) {
  return (
    <div className="px-3 min-h-[37px] py-1.5 flex items-center justify-between gap-2.5 min-w-0">
      {/* 第 1 列：状态点 + 实际生效模型 (+ 子代理简标) */}
      <div className="flex-1 min-w-0 flex items-center gap-2 overflow-hidden">
        <span
          className={`w-1.5 h-1.5 rounded-full shrink-0 ${
            dispatch.isPending ? 'studio-dot-gentle' : ''
          }`}
          style={{ backgroundColor: dotColor }}
        />
        <span
          title={
            isUpstreamDifferent
              ? `${modelDisplay} ➔ ${rowUpstreamModel}`
              : activeModelText
          }
          className={`font-mono text-[12px] font-semibold truncate ${
            isExpanded || dispatch.isPending
              ? 'text-[var(--studio-text-accent)]'
              : 'text-[var(--studio-text-primary)]'
          }`}
        >
          {activeModelText}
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
            {copy.dispatch.subagentBadge}
          </span>
        )}
      </div>

      {/* 右侧：状态/耗时 + 紧凑时间（自适应宽度，绝不发生文字重叠） */}
      <div className="flex items-center gap-2 shrink-0 font-mono text-[11.5px] tabular-nums whitespace-nowrap">
        {dispatch.isPending ? (
          <span
            className="font-semibold"
            style={{ color: 'var(--studio-text-accent)' }}
          >
            {pendingShortText}
          </span>
        ) : dispatch.statusTone === 'error' ? (
          <span
            className="font-semibold"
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

function DispatchMetrics({ dispatch, copy }: Pick<TrayDispatchRowItemProps, 'dispatch' | 'copy'>) {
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
              <span className="text-[var(--studio-text-secondary)]">Ctx</span>
              <span className="font-semibold text-[var(--studio-text-primary)]">
                {formatTokens(dispatch.contextTokens)}
              </span>
            </span>
          ) : dispatch.totalTokens != null && dispatch.totalTokens > 0 ? (
            <span className="inline-flex items-baseline gap-1">
              <span className="text-[var(--studio-text-secondary)]">Total</span>
              <span className="font-semibold text-[var(--studio-text-primary)]">
                {formatTokens(dispatch.totalTokens)}
              </span>
            </span>
          ) : null}
          {dispatch.outputTokens != null && dispatch.outputTokens > 0 && (
            <span className="inline-flex items-baseline gap-1">
              <span className="text-[var(--studio-text-secondary)]">Out</span>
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
              <span className="text-[var(--studio-text-secondary)]">t/s</span>
            </span>
          ) : dispatch.firstTokenMs != null && dispatch.firstTokenMs > 0 ? (
            <span className="inline-flex items-baseline gap-1">
              <span className="text-[var(--studio-text-secondary)]">TTFT</span>
              <span className="font-semibold text-[var(--studio-text-primary)]">
                {formatDuration(dispatch.firstTokenMs)}
              </span>
            </span>
          ) : null}
          {dispatch.cacheHitPercent != null && dispatch.cacheHitPercent > 0 && (
            <span
              className="font-sans font-semibold"
              style={{ color: 'var(--studio-text-success, #064E3B)' }}
            >
              {copy.dispatch.cacheBadge(Math.round(dispatch.cacheHitPercent))}
            </span>
          )}
        </div>
      )}
    </>
  );
}

function DispatchReceipt({ dispatch, copy, isExpanded, showStrategyText, rawStrategyText, baseReason,
  hasDifferentHost, accountDisplay, isUpstreamDifferent, modelDisplay, rowUpstreamModel, accountTierBadge }: DispatchRowView) {
  return (
    <div
      aria-hidden={!isExpanded}
      className={`grid transition-[grid-template-rows,opacity] duration-200 ease-out motion-reduce:transition-none ${
        isExpanded ? 'grid-rows-[1fr] opacity-100' : 'grid-rows-[0fr] opacity-0 pointer-events-none'
      }`}
    >
      <div className={`overflow-hidden ${isExpanded ? 'visible' : 'invisible'}`}>
        <div className="px-3 pb-2.5 pt-0.5 select-text">
          <div className="relative pl-2.5 py-1 space-y-1 text-[11px] leading-snug">
            <span
              aria-hidden="true"
              className={`pointer-events-none absolute left-0 top-0.5 bottom-0.5 w-[2px] rounded-full origin-top transition-transform duration-200 ease-out motion-reduce:transition-none ${
                isExpanded ? 'scale-y-100' : 'scale-y-0'
              }`}
              style={{ backgroundColor: 'var(--md-sys-color-primary)' }}
            />

            {/* 1. 客户端来源 · 策略与选号原因 | 完整秒级时间戳 */}
            <div className="flex items-center justify-between gap-2 min-w-0">
              <div className="flex items-center gap-1.5 min-w-0 truncate">
                <span className="font-semibold text-[var(--studio-text-primary)] shrink-0">
                  {compactSourceLabel(dispatch.source)}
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
                  ? `${copy.dispatch.detailHost}: ${dispatch.hostAccount} ➔ ${accountDisplay}`
                  : accountDisplay
              }
            >
              <span className="text-[var(--studio-text-secondary)] shrink-0">
                {copy.dispatch.detailServing}:
              </span>
              <span className="font-mono font-semibold text-[var(--studio-text-primary)] truncate">
                {accountDisplay}
              </span>
              {accountTierBadge}
            </div>

            {/* 3. 原始请求模型（仅当发生别名映射时呈现，主行已展示实际响应模型，故此处单列展示确保不截断） */}
            {isUpstreamDifferent && (
              <div
                className="flex items-center gap-1.5 min-w-0 truncate"
                title={`${dispatch.requestedModel || modelDisplay} ➔ ${rowUpstreamModel}`}
              >
                <span className="text-[var(--studio-text-secondary)] shrink-0">
                  {copy.dispatch.detailRequested}:
                </span>
                <span className="font-mono font-medium text-[var(--studio-text-primary)] truncate">
                  {dispatch.requestedModel || modelDisplay}
                </span>
              </div>
            )}

            {/* 4. 上下文、输出、速率与缓存命中率账本（标签与数值分色，提升扫读对比度） */}
            <DispatchMetrics dispatch={dispatch} copy={copy} />
          </div>
        </div>
      </div>
    </div>
  );
}

/**
 * 账本式单条调度记录行：
 * - 折叠态固定为 37px 单行三列对齐（状态点+完整模型名 | 自适应状态/耗时 | 38px 时间），主行不展示账号，将最大横向空间留给模型名并彻底杜绝长错误文案与时间叠字；
 * - 点击原地滑出带左侧 2px 主题色导轨的内嵌归因票据，完整呈现实际调度账号、来源、策略、请求➔实际模型及 Token/速率指标。
 */
export const TrayDispatchRowItem: React.FC<TrayDispatchRowItemProps> = (props) => {
  const row = { ...props, ...dispatchRowValues(props) };
  return (
    <div
      onClick={row.onToggle}
      className="transition-colors cursor-pointer group hover:bg-[color-mix(in_srgb,var(--md-sys-color-primary)_6%,transparent)]"
      style={{ background: row.rowBg }}
    >
      {/* 主行：三列清爽对齐 [状态点+完整模型名 flex-1] [状态/耗时 shrink-0] [时间 38px] */}
      <DispatchRowSummary {...row} />

      {/* 点击原地平滑展开：Grid 高度展开 + 左侧 2px 主题色导轨自上而下延伸 */}
      <DispatchReceipt {...row} />
    </div>
  );
};
