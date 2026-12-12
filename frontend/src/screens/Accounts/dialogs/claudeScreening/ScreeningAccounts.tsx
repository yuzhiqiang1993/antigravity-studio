import { useMemo, useState } from 'react';
import { Ban, Check, CheckCircle2, Clock, HelpCircle, Loader2, Search } from 'lucide-react';
import { StatusBadge } from '../../../../components/ui/StatusBadge';
import { ResolvedAccountTierBadge } from '../../../../components/shared/ResolvedAccountTierBadge';
import { useTranslation } from '../../../../i18n';
import { maskEmail } from '../../../../domain/quota/types';
import type { AccountInfo } from '../../../../types';
import type { ClaudeScreeningProgress } from '../../../../types/ipc';
import { filterScreeningAccounts } from './selection';
import type { useScreeningSelection } from './useScreeningActions';

type AccountState = ClaudeScreeningProgress['states'][string];
type Selection = ReturnType<typeof useScreeningSelection>;
const statusDetails = {
  AVAILABLE: [CheckCircle2, 'success', 'claudeScreeningStatusAvailable'],
  RATE_LIMITED: [Clock, 'warning', 'claudeScreeningStatusRateLimited'],
  RESTRICTED: [Ban, 'error', 'claudeScreeningStatusRestricted'],
  UNTESTED: [HelpCircle, 'neutral', 'claudeScreeningStatusUntested'],
} as const;

function ScreeningStatus({ state, account }: { state?: AccountState; account: AccountInfo }) {
  const { t } = useTranslation();
  const assigned = state?.assigned_status || account.claude_status;
  const [Icon, variant, key] = statusDetails[assigned as keyof typeof statusDetails] ?? statusDetails.UNTESTED;
  const testing = state?.status === 'TESTING';
  const label = testing ? <><Loader2 className="h-3 w-3 animate-spin" />{t('claudeScreeningCurrentRound')} {state.current_attempt}/{state.total_attempts}</>
    : <><Icon className="h-3 w-3" />{t(key)}</>;
  return <StatusBadge variant={testing ? 'warning' : variant} size="sm" showDot={false}
    className={testing ? 'px-2.5 shadow-none' : 'shadow-none'}
    label={<span className={`inline-flex items-center align-middle ${testing ? 'gap-1.5' : 'gap-1'}`}>{label}</span>} />;
}

interface RowProps {
  acc: AccountInfo;
  st?: AccountState;
  running: boolean;
  isPrivacyMode: boolean;
  toggleAccount: Selection['toggleAccount'];
}

function ScreeningAccountRow({ acc, st, running, isPrivacyMode, toggleAccount }: RowProps) {
  const isChecked = st ? st.is_selected : true;
  const email = acc.profile?.email || acc.id;
  const displayEmail = isPrivacyMode ? maskEmail(email) : email;
  return (
    <div
      onClick={() => {
        if (!running) {
          toggleAccount(acc, !isChecked);
        }
      }}
      className={`flex items-center justify-between px-3.5 py-2.5 transition-colors ${
        running
          ? 'cursor-default'
          : 'cursor-pointer hover:bg-[color-mix(in_srgb,var(--md-sys-color-surface-variant)_50%,transparent)]'
      }`}
    >
      <div className="flex min-w-0 flex-1 items-center gap-3">
        <span
          className={`flex h-4 w-4 shrink-0 items-center justify-center rounded border transition-colors ${
            isChecked
              ? 'border-[var(--md-sys-color-primary)] bg-[var(--md-sys-color-primary)] text-[var(--md-sys-color-on-primary)]'
              : 'border-[var(--md-sys-color-outline)]'
          }`}
        >
          {isChecked && <Check className="h-3 w-3 stroke-[3]" />}
        </span>
        <div className="flex min-w-0 flex-1 flex-col">
          <div className="flex items-center gap-2">
            <span className="truncate text-[13px] font-medium text-[var(--studio-text-primary)]">
              {displayEmail}
            </span>
            {acc.custom_note && (
              <span className="truncate text-[11px] text-[var(--studio-text-secondary)]">
                ({acc.custom_note})
              </span>
            )}
          </div>
          {st?.message && (
            <span className="truncate font-mono text-[10px] text-[var(--studio-text-muted)]">
              {st.message}
            </span>
          )}
        </div>
      </div>

      <div className="flex shrink-0 items-center gap-2 pl-3">
        <ResolvedAccountTierBadge account={acc} size="sm" />
        <ScreeningStatus state={st} account={acc} />
      </div>
    </div>
  );
}

interface ScreeningAccountsProps {
  accounts: AccountInfo[];
  isPrivacyMode: boolean;
  progress: ClaudeScreeningProgress;
  selection: Selection;
}

export function ScreeningAccounts({ accounts, isPrivacyMode, progress, selection }: ScreeningAccountsProps) {
  const { t } = useTranslation();
  const [searchQuery, setSearchQuery] = useState('');
  const filteredAccounts = useMemo(() => filterScreeningAccounts(accounts, searchQuery), [accounts, searchQuery]);
  return (
    <div
      className="flex min-h-0 flex-1 flex-col rounded-xl border"
      style={{
        borderColor: 'var(--md-sys-color-outline-variant)',
        backgroundColor: 'var(--md-sys-color-surface)',
      }}
    >
      {/* 列表头部检索与快捷操作 */}
      <div
        className="flex flex-wrap items-center justify-between gap-2 border-b px-3.5 py-2.5"
        style={{ borderColor: 'color-mix(in srgb, var(--md-sys-color-outline-variant) 70%, transparent)' }}
      >
        <div className="flex items-center gap-1.5">
          <button
            type="button"
            disabled={progress.is_running}
            onClick={() => selection.selectAll(true)}
            className="rounded px-2 py-1 text-[11px] font-medium text-[var(--studio-text-secondary)] transition-colors hover:bg-[var(--md-sys-color-surface-variant)] hover:text-[var(--studio-text-primary)] cursor-pointer"
          >
            {t('claudeScreeningSelectAll')}
          </button>
          <span className="text-[var(--md-sys-color-outline-variant)]">|</span>
          <button
            type="button"
            disabled={progress.is_running}
            onClick={selection.selectUntestedOnly}
            className="rounded px-2 py-1 text-[11px] font-medium text-[var(--studio-text-secondary)] transition-colors hover:bg-[var(--md-sys-color-surface-variant)] hover:text-[var(--studio-text-primary)] cursor-pointer"
          >
            {t('claudeScreeningSelectUntested')}
          </button>
          <span className="text-[var(--md-sys-color-outline-variant)]">|</span>
          <button
            type="button"
            disabled={progress.is_running}
            onClick={() => selection.selectAll(false)}
            className="rounded px-2 py-1 text-[11px] font-medium text-[var(--studio-text-secondary)] transition-colors hover:bg-[var(--md-sys-color-surface-variant)] hover:text-[var(--studio-text-primary)] cursor-pointer"
          >
            {t('claudeScreeningDeselectAll')}
          </button>
        </div>

        {/* 搜索过滤框 */}
        <div
          className="flex items-center gap-1.5 rounded-lg border px-2 py-1"
          style={{
            borderColor: 'var(--md-sys-color-outline-variant)',
            backgroundColor: 'var(--md-sys-color-surface-container-low)',
          }}
        >
          <Search className="h-3.5 w-3.5 text-[var(--studio-icon-muted)]" />
          <input
            type="text"
            value={searchQuery}
            onChange={(e) => setSearchQuery(e.target.value)}
            placeholder={t('claudeScreeningSearch')}
            className="w-36 bg-transparent text-[11px] text-[var(--studio-text-primary)] outline-none placeholder:text-[var(--studio-text-muted)]"
          />
        </div>
      </div>

      {/* 账号项目列表 */}
      <div className="min-h-0 flex-1 divide-y divide-[color-mix(in_srgb,var(--md-sys-color-outline-variant)_45%,transparent)] overflow-y-auto">
        {filteredAccounts.map((acc) => (
          <ScreeningAccountRow key={acc.id} acc={acc} st={progress.states[acc.id]} running={progress.is_running}
            isPrivacyMode={isPrivacyMode} toggleAccount={selection.toggleAccount} />
        ))}
        {filteredAccounts.length === 0 && (
          <div className="flex h-32 items-center justify-center text-[12px] text-[var(--studio-text-muted)]">
            {t('accountsNoMatchingAccounts')}
          </div>
        )}
      </div>
    </div>
  );
}
