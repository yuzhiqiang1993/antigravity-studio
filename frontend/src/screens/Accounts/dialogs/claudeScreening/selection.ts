import type { AccountInfo } from '../../../../types';
import type { ClaudeScreeningProgress } from '../../../../types/ipc';

export function toggleScreeningModel(previous: Set<string>, id: string) {
  if (previous.size === 1 && previous.has(id)) return previous;
  const next = new Set(previous);
  if (next.has(id)) next.delete(id);
  else next.add(id);
  return next;
}

export function setScreeningAccountSelected(
  progress: ClaudeScreeningProgress, account: AccountInfo, rounds: number, selected: boolean,
): ClaudeScreeningProgress {
  const state = progress.states[account.id] ?? {
    account_id: account.id,
    email: account.profile?.email || '',
    status: 'PENDING',
    current_attempt: 0,
    total_attempts: rounds,
    message: '',
    assigned_status: 'UNTESTED',
  };
  return { ...progress, states: { ...progress.states, [account.id]: { ...state, is_selected: selected } } };
}

export function isUntested(account: AccountInfo) {
  return !account.claude_status || account.claude_status === 'UNTESTED';
}

export function filterScreeningAccounts(accounts: AccountInfo[], query: string) {
  const q = query.trim().toLowerCase();
  return accounts.filter((account) => !q || account.profile?.email?.toLowerCase().includes(q) ||
    account.custom_note?.toLowerCase().includes(q));
}
