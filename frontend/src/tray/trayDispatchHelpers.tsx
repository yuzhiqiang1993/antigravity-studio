import React from 'react';
import { familyQuotaBuckets, lowestQuota } from '../screens/Accounts/quotaBuckets';
import type { ResolvedTier } from '../screens/Accounts/tierResolver';
import { quotaColorVar, type PoolWindowQuota } from '../screens/Accounts/types';
import type { TickerAttribution } from '../screens/Overview/tickerAttribution';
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

export function renderTierBadge(tier: ResolvedTier | null) {
  if (!tier) return null;
  if (tier === 'ULTRA') {
    return (
      <span className="px-1.5 py-[1px] rounded-full border text-[10px] font-semibold leading-tight shrink-0 whitespace-nowrap studio-badge-warning">
        Ultra
      </span>
    );
  }
  if (tier === 'PRO' || tier === 'ENTERPRISE') {
    return (
      <span className="px-1.5 py-[1px] rounded-full border text-[10px] font-semibold leading-tight shrink-0 whitespace-nowrap studio-badge-active">
        Pro
      </span>
    );
  }
  return (
    <span className="px-1.5 py-[1px] rounded-full border text-[10px] font-medium leading-tight shrink-0 whitespace-nowrap studio-badge-neutral">
      Free
    </span>
  );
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
 * 压缩单行调度说明：去掉第 2 行已展示的账号后缀与翻译腔冗余词，让小卡片一行看全。
 */
export function compactDispatchReason(reason: string, accountDisplay: string): string {
  if (!reason) return '';
  let text = reason.trim();
  if (accountDisplay && accountDisplay !== '--') {
    const escaped = accountDisplay.replace(/[.*+?^${}()|[\]\\]/g, '\\$&');
    text = text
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
    <span className="inline-flex items-center gap-1 whitespace-nowrap">
      <span className="text-[10.5px] font-medium text-[var(--studio-text-muted)]">
        {label}
      </span>
      <span
        className="font-mono text-[11px] font-semibold tabular-nums"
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
  onToggle: () => void;
}

/** 单条调度记录行（支持点击原地展开决策与耗时明细） */
export const TrayDispatchRowItem: React.FC<TrayDispatchRowItemProps> = ({
  dispatch,
  isExpanded,
  isDark,
  copy,
  appConfig,
  onToggle,
}) => {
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
  const hasDifferentHost = Boolean(
    dispatch.hostAccount &&
      dispatch.account &&
      dispatch.hostAccount !== dispatch.account
  );

  const rawStrategyText = dispatch.official
    ? dispatch.strategyLabel
    : copy.dispatch.thirdPartyService;
  const showStrategyBadge = Boolean(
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
  const reqPrefix = copy.isEn ? `Req ${modelDisplay}` : `请求 ${modelDisplay}`;
  const conciseReason = isUpstreamDifferent
    ? `${reqPrefix}${baseReason ? ` · ${baseReason}` : ''}`
    : baseReason;

  // 当存在模型别名改写、跨账号切换、报错或非平凡故障重试时，默认展示第 3 行提示
  const hasSpecialEvent = Boolean(
    isUpstreamDifferent ||
      hasDifferentHost ||
      dispatch.statusTone === 'error' ||
      /切至备用|重试|保底|冷却|恢复/i.test(dispatch.reason)
  );

  return (
    <div
      onClick={onToggle}
      className="rounded-[10px] px-2.5 py-1.5 transition-all cursor-pointer group"
      style={{
        background: dispatch.isPending
          ? 'color-mix(in srgb, var(--md-sys-color-primary) 9%, var(--md-sys-color-surface))'
          : isDark
            ? 'color-mix(in srgb, var(--md-sys-color-surface-container-highest) 55%, transparent)'
            : 'color-mix(in srgb, var(--md-sys-color-surface) 84%, transparent)',
        border: isExpanded
          ? '1px solid color-mix(in srgb, var(--md-sys-color-primary) 55%, transparent)'
          : dispatch.isPending
            ? '1px solid color-mix(in srgb, var(--md-sys-color-primary) 32%, transparent)'
            : dispatch.statusTone === 'error'
              ? '1px solid color-mix(in srgb, var(--md-sys-color-error) 28%, transparent)'
              : '1px solid color-mix(in srgb, var(--md-sys-color-outline-variant) 38%, transparent)',
      }}
    >
      {/* 第 1 行：状态点 + 模型名 (+ 子代理) | 耗时/状态 + 时间 */}
      <div className="flex items-center justify-between gap-2 min-w-0">
        <div className="flex items-center gap-1.5 min-w-0">
          <span
            className={`w-1.5 h-1.5 rounded-full shrink-0 ${
              dispatch.isPending ? 'studio-dot-gentle' : ''
            }`}
            style={{ backgroundColor: dotColor }}
          />
          <span
            className={`font-mono text-[12px] font-semibold truncate ${
              isUpstreamDifferent
                ? 'text-[var(--studio-text-accent)]'
                : 'text-[var(--studio-text-primary)]'
            }`}
          >
            {isUpstreamDifferent ? rowUpstreamModel : modelDisplay}
          </span>
          {dispatch.isSubagent && (
            <span
              className="px-1.5 py-[0.5px] rounded text-[9.5px] font-semibold shrink-0 whitespace-nowrap"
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

        <div className="flex items-center gap-1.5 shrink-0 font-mono text-[11px] tabular-nums">
          {dispatch.isPending ? (
            <span
              className="font-semibold"
              style={{ color: 'var(--studio-text-accent)' }}
            >
              {dispatch.statusText || copy.dispatch.inFlightStatus}
            </span>
          ) : dispatch.statusTone === 'error' ? (
            <span
              className="font-semibold"
              style={{ color: 'var(--md-sys-color-error)' }}
            >
              {dispatch.statusText} · {formatDuration(dispatch.durationMs)}
            </span>
          ) : (
            <span className="font-semibold text-[var(--studio-text-primary)]">
              {formatDuration(dispatch.durationMs)}
            </span>
          )}
          <span className="text-[10.5px] text-[var(--studio-text-muted)]">
            {dispatch.timeStr}
          </span>
        </div>
      </div>

      {/* 第 2 行：来源工具 + 策略胶囊 + 调度账号 | Token 与缓存命中 */}
      <div className="flex items-center justify-between gap-2 text-[11px] min-w-0 mt-0.5">
        <div className="flex items-center gap-1.5 min-w-0">
          <span
            className="px-1.5 py-[0.5px] rounded text-[10px] font-medium shrink-0 whitespace-nowrap"
            style={{
              background:
                'color-mix(in srgb, var(--md-sys-color-surface-variant) 70%, transparent)',
              color: 'var(--studio-text-secondary)',
            }}
          >
            {compactSourceLabel(dispatch.source)}
          </span>

          {showStrategyBadge && (
            <span
              className="px-1.5 py-[0.5px] rounded text-[9.5px] font-semibold shrink-0 whitespace-nowrap"
              style={{
                background:
                  'color-mix(in srgb, var(--md-sys-color-primary) 13%, transparent)',
                color: 'var(--studio-text-accent)',
              }}
            >
              {rawStrategyText}
            </span>
          )}

          <span className="text-[11px] font-medium text-[var(--studio-text-secondary)] truncate">
            {accountDisplay}
          </span>
        </div>

        {((dispatch.contextTokens != null && dispatch.contextTokens > 0) ||
          (dispatch.totalTokens != null && dispatch.totalTokens > 0)) && (
          <div className="flex items-center gap-1 shrink-0 font-mono text-[10.5px] tabular-nums whitespace-nowrap">
            <span className="text-[var(--studio-text-secondary)] font-medium">
              {dispatch.contextTokens != null && dispatch.contextTokens > 0
                ? `Ctx ${formatTokens(dispatch.contextTokens)}`
                : formatTokens(dispatch.totalTokens!)}
            </span>
            {dispatch.tokensPerSecond != null && dispatch.tokensPerSecond > 0 && (
              <span className="text-[var(--studio-text-secondary)]">
                · {Math.round(dispatch.tokensPerSecond)} tok/s
              </span>
            )}
            {dispatch.cacheHitPercent != null && dispatch.cacheHitPercent > 0 && (
              <span
                className="font-semibold"
                style={{ color: 'var(--studio-text-success, #064E3B)' }}
              >
                · {copy.dispatch.cacheBadge(Math.round(dispatch.cacheHitPercent))}
              </span>
            )}
          </div>
        )}
      </div>

      {/* 第 3 行：非平凡事件/改写/切号/异常时在折叠态简要提示 */}
      {!isExpanded && hasSpecialEvent && conciseReason && (
        <div className="text-[10.5px] leading-tight text-[var(--studio-text-muted)] truncate mt-1">
          {conciseReason}
        </div>
      )}

      {/* 展开详情抽屉（点击原地展开全量决策信息） */}
      {isExpanded && (
        <div
          className="mt-1.5 pt-1.5 border-t space-y-1 text-[10.5px] leading-tight select-text"
          style={{
            borderColor:
              'color-mix(in srgb, var(--md-sys-color-outline-variant) 35%, transparent)',
          }}
        >
          {/* 宿主与调度全路径 */}
          {dispatch.hostAccount && (
            <div className="flex items-center gap-1.5 truncate">
              <span className="text-[var(--studio-text-muted)] shrink-0">
                {copy.dispatch.detailHost}:
              </span>
              <span className="text-[var(--studio-text-secondary)] font-mono truncate">
                {dispatch.hostAccount}
              </span>
              {hasDifferentHost && (
                <>
                  <span className="text-[var(--studio-text-muted)] shrink-0">➔</span>
                  <span className="text-[var(--studio-text-accent)] font-mono font-medium truncate">
                    {dispatch.account}
                  </span>
                </>
              )}
            </div>
          )}

          {/* 模型映射全路径 */}
          {isUpstreamDifferent && (
            <div className="flex items-center gap-1.5 truncate">
              <span className="text-[var(--studio-text-muted)] shrink-0">
                {copy.dispatch.detailRequested}:
              </span>
              <span className="text-[var(--studio-text-secondary)] font-mono truncate">
                {dispatch.requestedModel || modelDisplay}
              </span>
              <span className="text-[var(--studio-text-muted)] shrink-0">➔</span>
              <span className="text-[var(--studio-text-accent)] font-mono font-medium truncate">
                {rowUpstreamModel}
              </span>
            </div>
          )}

          {/* 决策全量说明 */}
          {dispatch.reason && (
            <div className="text-[var(--studio-text-primary)]">
              {dispatch.reason}
              {dispatch.reasonDetail && (
                <span className="text-[var(--studio-text-muted)] ml-1">
                  ({dispatch.reasonDetail})
                </span>
              )}
            </div>
          )}

          {/* 上下文与生成速率指标明细 */}
          {((dispatch.contextTokens != null && dispatch.contextTokens > 0) ||
            (dispatch.outputTokens != null && dispatch.outputTokens > 0) ||
            (dispatch.firstTokenMs != null && dispatch.firstTokenMs > 0) ||
            (dispatch.tokensPerSecond != null && dispatch.tokensPerSecond > 0)) && (
            <div className="flex flex-wrap items-center gap-x-2 gap-y-0.5 font-mono text-[10px] tabular-nums text-[var(--studio-text-secondary)]">
              {dispatch.contextTokens != null && dispatch.contextTokens > 0 && (
                <span>Ctx {formatTokens(dispatch.contextTokens)}</span>
              )}
              {dispatch.outputTokens != null && dispatch.outputTokens > 0 && (
                <span>Out {formatTokens(dispatch.outputTokens)}</span>
              )}
              {dispatch.totalTokens != null && dispatch.totalTokens > 0 && (
                <span>Total {formatTokens(dispatch.totalTokens)}</span>
              )}
              {dispatch.firstTokenMs != null && dispatch.firstTokenMs > 0 && (
                <span>TTFT {formatDuration(dispatch.firstTokenMs)}</span>
              )}
              {dispatch.tokensPerSecond != null && dispatch.tokensPerSecond > 0 && (
                <span>{Math.round(dispatch.tokensPerSecond)} tok/s</span>
              )}
            </div>
          )}
        </div>
      )}
    </div>
  );
};
