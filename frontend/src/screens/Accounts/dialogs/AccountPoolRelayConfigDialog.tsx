import React, { useMemo, useState } from 'react';
import { Route, Check, Search, TriangleAlert } from 'lucide-react';
import { StudioDialogScaffold } from '../../../components/StudioDialogScaffold';
import { StudioButton } from '../../../components/StudioButton';
import { StudioSwitch } from '../../../components/StudioSwitch';
import { useTranslation } from '../../../i18n';
import type { AccountInfo, AccountQuotaSnapshot } from '../../../types';
import {
  ALL_RELAY_STRATEGIES,
  DEFAULT_CANDIDATE_MIN_PERCENT,
  PRESET_CANDIDATE_MIN_PERCENTS,
  maskEmail,
} from '../types';
import {
  DEFAULT_ACCOUNT_POOL_STRATEGY,
  accountPoolStrategyLabel,
} from '../../../utils/accountPoolStrategy';
import {
  isRelayTokenInvalid,
  relayAccountMinPercent,
  relayAccountPercent,
  relayCandidateIDsInPriority,
  relayCandidateRank,
  relayCandidateSearchText,
  splitRelayCandidates,
  type RelayCandidateContext,
} from './accountPoolRelayLogic';
import type { AccountPoolRelayConfig, AccountPoolRelayStrategy } from '../types';

function normalizeExcludedIDs(ids: string[] | undefined, accounts: AccountInfo[]): Set<string> {
  const byEmail = new Map(
    accounts.map((account) => [
      String(account.profile?.email || '').toLowerCase(),
      account.id,
    ])
  );
  return new Set(
    (ids || []).map((id) => byEmail.get(String(id).toLowerCase()) || id)
  );
}

export interface AccountPoolRelayConfigDialogProps {
  open: boolean;
  onClose: () => void;
  config: AccountPoolRelayConfig;
  accounts: AccountInfo[];
  quotas: Record<string, AccountQuotaSnapshot>;
  topRelayAccounts: AccountInfo[];
  ideActiveEmail?: string;
  appCliActiveEmail?: string;
  isPrivacyMode: boolean;
  onSave: (config: AccountPoolRelayConfig) => Promise<void>;
  isDark: boolean;
}

const STRATEGY_DETAILS = {
  FAILOVER_RELAY: { descKey: 'relayDialogStrategyFailoverDesc', badge: '默认 · 推荐' },
  RESET_FIRST: { descKey: 'relayDialogStrategyResetFirstDesc', badge: '防浪费' },
  STICKY_SESSION: { descKey: 'relayDialogStrategyStickyDesc', badge: '长任务' },
  ROUND_ROBIN: { descKey: 'relayDialogStrategyRoundRobinDesc', badge: '平摊' },
} as const;

const COOLDOWNS = [15, 30, 60, 120, 300];
const DEFAULT_RATE_LIMIT_COOLDOWN_SECONDS = 60;

export const AccountPoolRelayConfigDialog: React.FC<AccountPoolRelayConfigDialogProps> = ({
  open,
  onClose,
  config: initialConfig,
  accounts,
  quotas,
  topRelayAccounts,
  ideActiveEmail,
  appCliActiveEmail,
  isPrivacyMode,
  onSave,
  isDark,
}) => {
  const { t } = useTranslation();
  const [enabled, setEnabled] = useState(initialConfig.enabled ?? true);
  const [strategy, setStrategy] = useState<AccountPoolRelayStrategy>(
    initialConfig.strategy ?? DEFAULT_ACCOUNT_POOL_STRATEGY
  );
  const [candidateMinPercent, setCandidateMinPercent] = useState(
    initialConfig.candidate_min_percent ?? DEFAULT_CANDIDATE_MIN_PERCENT
  );
  const [cooldownSeconds, setCooldownSeconds] = useState(
    initialConfig.rate_limit_cooldown_seconds || DEFAULT_RATE_LIMIT_COOLDOWN_SECONDS
  );
  const [excludedIDs, setExcludedIDs] = useState<Set<string>>(() =>
    normalizeExcludedIDs(initialConfig.excluded_account_ids, accounts)
  );
  const [searchQuery, setSearchQuery] = useState('');
  const [selectedTag, setSelectedTag] = useState<string | null>(null);
  const [onlyClaudeAvailable, setOnlyClaudeAvailable] = useState(false);
  const [saving, setSaving] = useState(false);

  React.useEffect(() => {
    setEnabled(initialConfig.enabled ?? true);
    setStrategy(initialConfig.strategy ?? DEFAULT_ACCOUNT_POOL_STRATEGY);
    setCandidateMinPercent(
      initialConfig.candidate_min_percent ?? DEFAULT_CANDIDATE_MIN_PERCENT
    );
    setCooldownSeconds(
      initialConfig.rate_limit_cooldown_seconds || DEFAULT_RATE_LIMIT_COOLDOWN_SECONDS
    );
    setExcludedIDs(normalizeExcludedIDs(initialConfig.excluded_account_ids, accounts));
    setSearchQuery('');
    setSelectedTag(null);
    setOnlyClaudeAvailable(false);
    // 每次重新打开时从权威配置重建草稿；账号列表刷新不应覆盖未保存编辑。
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [open]);

  if (!open) return null;

  const hostAccountIDs = useMemo(() => {
    const emails = new Set(
      [ideActiveEmail, appCliActiveEmail]
        .map((email) => String(email || '').trim().toLowerCase())
        .filter(Boolean)
    );
    const ids = new Set(
      accounts
        .filter((account) => emails.has(String(account.profile?.email || '').toLowerCase()))
        .map((account) => account.id)
    );
    if (ids.size === 0) {
      const active = accounts.find((account) => account.is_active);
      if (active) ids.add(active.id);
    }
    return ids;
  }, [accounts, ideActiveEmail, appCliActiveEmail]);

  const candidates = useMemo(
    () => splitRelayCandidates(accounts, hostAccountIDs),
    [accounts, hostAccountIDs]
  );
  const candidateTags = useMemo(
    () => Array.from(new Set(candidates.flatMap((account) => account.tags || []))).sort(),
    [candidates]
  );
  const hasScreenedClaude = candidates.some(
    (account) => String(account.claude_status || 'UNTESTED').toUpperCase() !== 'UNTESTED'
  );
  const availableClaudeCount = candidates.filter(
    (account) => String(account.claude_status || '').toUpperCase() === 'AVAILABLE'
  ).length;
  const filteredCandidates = useMemo(() => {
    const query = searchQuery.trim().toLowerCase();
    return candidates.filter((account) => {
      if (
        onlyClaudeAvailable &&
        String(account.claude_status || '').toUpperCase() !== 'AVAILABLE'
      ) {
        return false;
      }
      if (selectedTag && !(account.tags || []).includes(selectedTag)) return false;
      return query === '' || relayCandidateSearchText(account).includes(query);
    });
  }, [candidates, onlyClaudeAvailable, searchQuery, selectedTag]);

  const relayContext: RelayCandidateContext = {
    quotas,
    excludedIDs,
    servingIDs: hostAccountIDs,
    topRelayAccountIDs: topRelayAccounts.map((account) => account.id),
    candidateMinPercent,
  };
  const orderedCandidateIDs = relayCandidateIDsInPriority(candidates, relayContext);
  const primaryStandbyID = orderedCandidateIDs[0] || null;
  const hasSufficientCandidate = candidates.some((account) => {
    const percent = relayAccountMinPercent(account, quotas[account.id]);
    return percent == null || percent > candidateMinPercent;
  });
  const selectedCandidateCount = candidates.filter(
    (account) => !excludedIDs.has(account.id)
  ).length;

  const setCandidateSelected = (accountID: string, selected: boolean) => {
    setExcludedIDs((previous) => {
      const next = new Set(previous);
      if (selected) next.delete(accountID);
      else next.add(accountID);
      return next;
    });
  };

  const setVisibleCandidatesSelected = (selected: boolean) => {
    setExcludedIDs((previous) => {
      const next = new Set(previous);
      filteredCandidates.forEach((account) => {
        if (isRelayTokenInvalid(account, quotas[account.id])) return;
        if (selected) next.delete(account.id);
        else next.add(account.id);
      });
      return next;
    });
  };

  const handleSave = async () => {
    setSaving(true);
    try {
      await onSave({
        enabled,
        strategy,
        candidate_min_percent: candidateMinPercent,
        rate_limit_cooldown_seconds: cooldownSeconds,
        excluded_account_ids: Array.from(excludedIDs),
      });
      onClose();
    } finally {
      setSaving(false);
    }
  };

  return (
    <StudioDialogScaffold
      title={t('accountsRelayConfigTitle' as never) || '智能切号与自动接力调度配置'}
      subtitle={
        t('accountsRelayConfigDesc' as never) ||
        '多账号协同工作模式：定义遭遇限流或额度耗尽时的自动接力与调度规则'
      }
      icon={<Route size={18} style={{ color: 'var(--md-sys-color-primary, #0284C7)' }} />}
      maxWidth={880}
      onDismiss={onClose}
      actions={
        <div className="flex items-center justify-end gap-2.5">
          <StudioButton
            type="button"
            variant="outlined"
            size="sm"
            onClick={onClose}
          >
            {t('commonCancel' as never) || '取消'}
          </StudioButton>
          <StudioButton
            type="button"
            size="sm"
            loading={saving}
            onClick={handleSave}
          >
            {t('commonSave' as never) || '保存策略'}
          </StudioButton>
        </div>
      }
    >
      <div className="space-y-5 py-1">
        {/* 调度总开关 */}
        <div
          className="flex items-center justify-between p-3.5 rounded-xl border transition-colors"
          style={{
            backgroundColor: isDark
              ? 'color-mix(in srgb, var(--md-sys-color-surface-container, #111827) 70%, transparent)'
              : 'color-mix(in srgb, var(--md-sys-color-surface-container-low, #F8FAFC) 80%, transparent)',
            borderColor: 'var(--md-sys-color-outline-variant, #CBD5E1)',
          }}
        >
          <div>
            <div className="text-xs font-semibold text-[var(--studio-text-primary,#0F172A)] dark:text-[var(--studio-text-primary,#F8FAFC)]">
              {t('accountsRelayEnableSwitch' as never) || '启用自动切号接力代理'}
            </div>
            <div className="text-[11px] text-[var(--studio-text-secondary,#334155)] dark:text-[var(--studio-text-secondary,#CBD5E1)] mt-0.5">
              {t('accountsRelayEnableHint' as never) || '关闭后将仅使用当前指定的主账号，不再进行自动候补接力'}
            </div>
          </div>
          <StudioSwitch
            checked={enabled}
            onChange={setEnabled}
          />
        </div>

        {/* 策略选择卡片网格 */}
        <div className="space-y-2">
          <label className="text-xs font-semibold text-[var(--studio-text-primary,#0F172A)] dark:text-[var(--studio-text-primary,#F8FAFC)]">
            {t('accountsRelayStrategySelect' as never) || '选择核心调度算法'}
          </label>
          <div className="grid grid-cols-1 gap-2">
            {ALL_RELAY_STRATEGIES.map((key) => {
              const s = STRATEGY_DETAILS[key];
              const isSel = key === strategy;
              return (
                <div
                  key={key}
                  onClick={() => setStrategy(key)}
                  className={`p-3 rounded-xl border transition-all cursor-pointer flex items-start gap-3 ${
                    isSel
                      ? 'bg-[color-mix(in_srgb,var(--md-sys-color-primary)_8%,transparent)] border-[var(--md-sys-color-primary)] ring-1 ring-[var(--md-sys-color-primary)]/30'
                      : 'border-[var(--md-sys-color-outline-variant,rgba(148,163,184,0.3))] hover:bg-[var(--md-sys-color-surface-container)]'
                  }`}
                >
                  <div
                    className={`w-4 h-4 rounded-full border mt-0.5 flex items-center justify-center shrink-0 transition-colors ${
                      isSel ? 'border-[var(--md-sys-color-primary)] bg-[var(--md-sys-color-primary)] text-[var(--md-sys-color-on-primary)]' : 'border-[var(--md-sys-color-outline-variant)]'
                    }`}
                  >
                    {isSel && <Check size={10} strokeWidth={3} />}
                  </div>
                  <div className="flex-1 min-w-0">
                    <div className="flex items-center gap-2">
                      <span className="text-xs font-semibold text-[var(--studio-text-primary,#0F172A)] dark:text-[var(--studio-text-primary,#F8FAFC)]">{accountPoolStrategyLabel(key, t)}</span>
                      <span className="px-1.5 py-0.2 text-[10px] font-bold rounded bg-[var(--md-sys-color-primary-container)] text-[var(--md-sys-color-primary)]">
                        {s.badge}
                      </span>
                    </div>
                    <p className="text-[11px] text-[var(--studio-text-secondary,#334155)] dark:text-[var(--studio-text-secondary,#CBD5E1)] mt-1 leading-relaxed">
                      {t(s.descKey)}
                    </p>
                  </div>
                </div>
              );
            })}
          </div>
        </div>

        {/* 换号阈值与退避时间 */}
        <div className="grid grid-cols-2 gap-4 pt-1">
          <div className="space-y-1.5">
            <label className="text-xs font-semibold text-[var(--studio-text-primary,#0F172A)] dark:text-[var(--studio-text-primary,#F8FAFC)]">
              {t('accountsRelayThresholdLabel' as never) || '5小时额度换号阈值'}
            </label>
            <p className="text-[10px] text-[var(--studio-text-muted,#64748B)]">{t('accountsRelayThresholdHint')}</p>
            <div className="flex items-center gap-1.5 pt-1">
              {PRESET_CANDIDATE_MIN_PERCENTS.map((val) => (
                <button
                  key={val}
                  type="button"
                  onClick={() => setCandidateMinPercent(val)}
                  className={`flex-1 py-1 rounded-lg border text-xs font-semibold transition-all cursor-pointer ${
                    candidateMinPercent === val
                      ? 'bg-[var(--md-sys-color-primary)] border-[var(--md-sys-color-primary)] text-[var(--md-sys-color-on-primary)] shadow-xs'
                      : 'border-[var(--md-sys-color-outline-variant,rgba(148,163,184,0.3))] hover:bg-[var(--md-sys-color-surface-container)] text-[var(--studio-text-secondary,#334155)] dark:text-[var(--studio-text-secondary,#CBD5E1)]'
                  }`}
                >
                  {val}%
                </button>
              ))}
            </div>
          </div>

          <div className="space-y-1.5">
            <label className="text-xs font-semibold text-[var(--studio-text-primary,#0F172A)] dark:text-[var(--studio-text-primary,#F8FAFC)]">
              {t('accountsRelayCooldownLabel' as never) || '429 限流冷却时间'}
            </label>
            <p className="text-[10px] text-[var(--studio-text-muted,#64748B)]">遭遇上游 429 时休眠退避秒数</p>
            <div className="flex items-center gap-1.5 pt-1">
              {COOLDOWNS.map((sec) => (
                <button
                  key={sec}
                  type="button"
                  onClick={() => setCooldownSeconds(sec)}
                  className={`flex-1 py-1 rounded-lg border text-xs font-semibold transition-all cursor-pointer ${
                    cooldownSeconds === sec
                      ? 'bg-[var(--md-sys-color-primary)] border-[var(--md-sys-color-primary)] text-[var(--md-sys-color-on-primary)] shadow-xs'
                      : 'border-[var(--md-sys-color-outline-variant,rgba(148,163,184,0.3))] hover:bg-[var(--md-sys-color-surface-container)] text-[var(--studio-text-secondary,#334155)] dark:text-[var(--studio-text-secondary,#CBD5E1)]'
                  }`}
                >
                  {sec}s
                </button>
              ))}
            </div>
          </div>
        </div>

        {/* 候补账号池：宿主账号隔离，排除名单持久化到 config.v2.json */}
        <div className="space-y-2 border-t pt-4" style={{ borderColor: 'var(--md-sys-color-outline-variant, #CBD5E1)' }}>
          <div className="flex items-center justify-between gap-3">
            <div className="flex items-center gap-2">
              <span className="text-xs font-semibold text-[var(--studio-text-primary,#0F172A)] dark:text-[var(--studio-text-primary,#F8FAFC)]">
                {t('relayDialogCandidateSectionTitle')}
              </span>
              <span className="rounded bg-[var(--md-sys-color-surface-variant)] px-1.5 py-0.5 text-[10px] text-[var(--md-sys-color-on-surface-variant)]">
                {t('relayDialogCandidateCount', {
                  selected: selectedCandidateCount,
                  total: candidates.length,
                })}
              </span>
            </div>
            <div className="flex items-center gap-1.5">
              {hasScreenedClaude && (
                <FilterChip
                  label={`${t('relayDialogFilterClaudeAvailable')}${
                    availableClaudeCount > 0 ? ` (${availableClaudeCount})` : ''
                  }`}
                  selected={onlyClaudeAvailable}
                  onClick={() => setOnlyClaudeAvailable((value) => !value)}
                />
              )}
              <SmallButton label={t('relayDialogSelectAll')} onClick={() => setVisibleCandidatesSelected(true)} />
              <SmallButton label={t('relayDialogDeselectAll')} onClick={() => setVisibleCandidatesSelected(false)} />
              <label
                className="flex h-7 w-[190px] items-center gap-1.5 rounded-md border px-2"
                style={{
                  borderColor: 'var(--md-sys-color-outline-variant, #CBD5E1)',
                  backgroundColor:
                    'color-mix(in srgb, var(--md-sys-color-surface-variant, #F1F5F9) 45%, transparent)',
                }}
              >
                <Search size={13} style={{ color: 'var(--studio-text-muted, #64748B)' }} />
                <input
                  value={searchQuery}
                  onChange={(event) => setSearchQuery(event.target.value)}
                  placeholder={t('relayDialogSearchPlaceholder')}
                  className="min-w-0 flex-1 bg-transparent text-[11px] outline-none placeholder:text-[var(--studio-text-muted,#64748B)]"
                  style={{ color: 'var(--studio-text-primary, #0F172A)' }}
                />
              </label>
            </div>
          </div>

          {candidateTags.length > 0 && (
            <div className="flex items-center gap-1.5 overflow-x-auto pb-0.5">
              <span className="shrink-0 text-[11px] text-[var(--studio-text-muted,#64748B)]">
                {t('accountsTagSection')}:
              </span>
              <FilterChip
                label={`${t('accountsTagAll')} (${candidates.length})`}
                selected={selectedTag == null}
                onClick={() => setSelectedTag(null)}
              />
              {candidateTags.map((tag) => (
                <FilterChip
                  key={tag}
                  label={`${tag} (${candidates.filter((account) => (account.tags || []).includes(tag)).length})`}
                  selected={selectedTag === tag}
                  onClick={() => setSelectedTag((current) => (current === tag ? null : tag))}
                />
              ))}
            </div>
          )}

          {enabled && selectedCandidateCount === 0 && (
            <div
              className="flex items-center gap-2 rounded-lg border px-3 py-2 text-[11px]"
              style={{
                backgroundColor:
                  'color-mix(in srgb, var(--studio-status-warning-container, #FEF3C7) 55%, transparent)',
                borderColor:
                  'color-mix(in srgb, var(--studio-status-warning, #92400E) 40%, transparent)',
                color: 'var(--studio-status-on-warning-container, #78350F)',
              }}
            >
              <TriangleAlert size={14} />
              {t('relayDialogEmptyCandidateWarning')}
            </div>
          )}

          <div
            className="max-h-[240px] overflow-y-auto rounded-lg border p-1.5"
            style={{
              borderColor:
                'color-mix(in srgb, var(--md-sys-color-outline-variant, #CBD5E1) 35%, transparent)',
              backgroundColor:
                'color-mix(in srgb, var(--md-sys-color-surface-variant, #F1F5F9) 22%, transparent)',
            }}
          >
            {candidates.length === 0 ? (
              <EmptyCandidate text={t('relayDialogCandidateEmptyList')} />
            ) : filteredCandidates.length === 0 ? (
              <EmptyCandidate
                text={
                  onlyClaudeAvailable && searchQuery.trim() === '' && selectedTag == null
                    ? t('relayDialogEmptyClaudeAvailable')
                    : selectedTag && searchQuery.trim() === ''
                      ? t('relayDialogEmptyTagCandidate')
                      : t('relayDialogCandidateEmptySearch')
                }
              />
            ) : (
              filteredCandidates.map((account) => {
                const snapshot = quotas[account.id];
                const invalidToken = isRelayTokenInvalid(account, snapshot);
                const included = !invalidToken && !excludedIDs.has(account.id);
                const rank = relayCandidateRank(
                  account,
                  relayContext,
                  primaryStandbyID,
                  hasSufficientCandidate
                );
                const geminiPercent = relayAccountPercent(account, snapshot, 'gemini');
                const claudePercent = relayAccountPercent(account, snapshot, 'claude');
                return (
                  <div
                    key={account.id}
                    className="flex items-center gap-2 rounded-md px-2 py-1.5 transition-colors hover:bg-[color-mix(in_srgb,var(--md-sys-color-primary)_5%,transparent)]"
                  >
                    <input
                      type="checkbox"
                      checked={included}
                      disabled={invalidToken}
                      onChange={(event) => setCandidateSelected(account.id, event.target.checked)}
                      className="h-3.5 w-3.5 accent-[var(--md-sys-color-primary)] disabled:cursor-not-allowed"
                    />
                    <div className="min-w-0 flex-1">
                      <div className="flex items-center gap-1.5">
                        <span className="truncate font-mono text-[12px] text-[var(--studio-text-primary,#0F172A)]">
                          {isPrivacyMode
                            ? maskEmail(account.profile?.email || '')
                            : account.profile?.email || account.id}
                        </span>
                        {(account.tags || []).slice(0, 2).map((tag) => (
                          <button
                            key={tag}
                            type="button"
                            onClick={() => setSelectedTag(tag)}
                            className="rounded bg-[var(--md-sys-color-primary-container)] px-1 py-px text-[10px] text-[var(--md-sys-color-on-primary-container)]"
                          >
                            {tag}
                          </button>
                        ))}
                      </div>
                      {account.custom_note && (
                        <div className="truncate text-[10px] text-[var(--studio-text-muted,#64748B)]">
                          {account.custom_note}
                        </div>
                      )}
                    </div>
                    <QuotaPill label="Gemini" percent={geminiPercent} />
                    <QuotaPill label="Claude" percent={claudePercent} />
                    <RankBadge rank={rank} />
                  </div>
                );
              })
            )}
          </div>
        </div>
      </div>
    </StudioDialogScaffold>
  );
};

const SmallButton: React.FC<{ label: string; onClick: () => void }> = ({ label, onClick }) => (
  <button
    type="button"
    onClick={onClick}
    className="h-7 rounded-md border px-2 text-[11px] font-medium transition-colors hover:bg-[var(--md-sys-color-surface-container)]"
    style={{
      borderColor: 'var(--md-sys-color-outline-variant, #CBD5E1)',
      color: 'var(--studio-text-secondary, #334155)',
    }}
  >
    {label}
  </button>
);

const FilterChip: React.FC<{ label: string; selected: boolean; onClick: () => void }> = ({
  label,
  selected,
  onClick,
}) => (
  <button
    type="button"
    onClick={onClick}
    className="h-7 shrink-0 rounded-md border px-2 text-[11px] font-medium transition-colors"
    style={{
      backgroundColor: selected
        ? 'color-mix(in srgb, var(--md-sys-color-primary) 12%, transparent)'
        : 'color-mix(in srgb, var(--md-sys-color-surface-variant, #F1F5F9) 45%, transparent)',
      borderColor: selected
        ? 'var(--md-sys-color-primary, #0284C7)'
        : 'var(--md-sys-color-outline-variant, #CBD5E1)',
      color: selected
        ? 'var(--md-sys-color-primary, #0284C7)'
        : 'var(--studio-text-secondary, #334155)',
    }}
  >
    {label}
  </button>
);

const EmptyCandidate: React.FC<{ text: string }> = ({ text }) => (
  <div className="flex min-h-[72px] items-center justify-center px-4 text-center text-[11px] text-[var(--studio-text-muted,#64748B)]">
    {text}
  </div>
);

const QuotaPill: React.FC<{ label: string; percent: number | null }> = ({ label, percent }) => {
  const color =
    percent == null
      ? 'var(--studio-text-muted, #64748B)'
      : percent > 20
        ? 'var(--studio-status-success, #047857)'
        : percent > 0
          ? 'var(--studio-status-warning, #92400E)'
          : 'var(--md-sys-color-error, #B91C1C)';
  return (
    <span
      className="shrink-0 rounded border px-1.5 py-px font-mono text-[10px]"
      style={{
        color,
        borderColor: 'color-mix(in srgb, currentColor 30%, transparent)',
        backgroundColor: 'color-mix(in srgb, currentColor 8%, transparent)',
      }}
    >
      {label}: {percent == null ? '--' : `${percent}%`}
    </span>
  );
};

const RankBadge: React.FC<{ rank: ReturnType<typeof relayCandidateRank> }> = ({ rank }) => {
  const { t } = useTranslation();
  const labels: Record<string, string> = {
    PRIMARY: t('relayDialogStandbyPrimary'),
    SECONDARY: t('relayDialogStandbySecondary'),
    STANDBY: t('relayDialogStandbyNormal'),
    LOW_QUOTA: t('relayDialogStandbyLowQuota'),
    INVALID_TOKEN: t('relayDialogStandbyInvalidToken'),
    EXCLUDED: t('relayDialogStandbyExcluded'),
    SERVING: t('relayDialogStatusRelaying'),
  };
  const color =
    rank === 'PRIMARY'
      ? 'var(--studio-status-success, #047857)'
      : rank === 'LOW_QUOTA'
        ? 'var(--studio-status-warning, #92400E)'
        : rank === 'INVALID_TOKEN'
          ? 'var(--md-sys-color-error, #B91C1C)'
          : 'var(--studio-text-muted, #64748B)';
  return (
    <span
      className="shrink-0 rounded px-1.5 py-px text-[10px] font-semibold"
      style={{
        color,
        backgroundColor: 'color-mix(in srgb, currentColor 10%, transparent)',
      }}
    >
      {labels[rank] || labels.STANDBY}
    </span>
  );
};
