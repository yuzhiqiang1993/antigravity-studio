import type { AccountInfo } from '../../types';
import { runtimeSchedulingGroup } from './modelCapabilities.ts';

export type AccountRuntimeSession = Record<string, unknown>;
export interface AccountModelActivity {
  gemini: boolean;
  argon: boolean;
  claude: boolean;
  sessions: AccountRuntimeSession[];
}

function isOfficial(session: AccountRuntimeSession): boolean {
  return session.is_official !== undefined
    ? session.is_official === true
    : String(session.quota_badge_text || session.quotaBadgeText || '').toUpperCase() !== 'BYOK';
}

export function isWorkingAccountSession(session: AccountRuntimeSession): boolean {
  const phase = String(session.flow_phase || session.phase || '').toUpperCase();
  const alpha = Number(session.exit_alpha ?? session.exitAlpha ?? 1);
  return isOfficial(session) && ['DISPATCHING', 'THINKING', 'STREAMING_BACK'].includes(phase) &&
    !Boolean(session.is_retiring ?? session.isRetiring) && Number.isFinite(alpha) && alpha >= 0.8;
}

function accountEmail(session: AccountRuntimeSession): string {
  return String(session.account_email || session.host_detail || session.email || '').trim().toLowerCase();
}

/** Ignore token/elapsed updates, but never suppress attribution or active-state changes. */
export function accountSessionSignature(session: AccountRuntimeSession): string {
  return JSON.stringify([
    session.session_id || session.id || session.request_id,
    session.flow_phase || session.phase,
    session.account_id || session.accountId,
    accountEmail(session),
    String(session.host_account_email || '').trim().toLowerCase(),
    runtimeSchedulingGroup(session),
    isOfficial(session),
    isWorkingAccountSession(session),
    Boolean(session.is_retiring ?? session.isRetiring),
    session.title,
  ]);
}

/** One authoritative map for active sorting, card beams and per-model status dots. */
export function collectAccountModelActivity(
  accounts: AccountInfo[],
  sessions: AccountRuntimeSession[],
): Map<string, AccountModelActivity> {
  const byId = new Map(accounts.map((account) => [account.id, account]));
  const byEmail = new Map(accounts.map((account) => [String(account.profile?.email || '').trim().toLowerCase(), account]));
  const result = new Map<string, AccountModelActivity>();
  for (const session of sessions) {
    if (!isWorkingAccountSession(session)) continue;
    const group = runtimeSchedulingGroup(session);
    if (!group) continue;
    const id = String(session.account_id || session.accountId || '').trim();
    // An explicit unknown ID must not be reassigned using a conflicting host email.
    const email = accountEmail(session);
    const account = id ? byId.get(id) : email ? byEmail.get(email) : undefined;
    if (!account) continue;
    const activity = result.get(account.id) ?? { gemini: false, argon: false, claude: false, sessions: [] };
    if (group === 'gemini-argon') activity.argon = true;
    else if (group === 'gemini') activity.gemini = true;
    else activity.claude = true;
    activity.sessions.push(session);
    result.set(account.id, activity);
  }
  return result;
}

/** A retained binding is active only for its own host, serving account and scheduling group. */
export function collectActiveAccountRelays(
  accounts: AccountInfo[],
  assignments: AccountRuntimeSession[],
  activity: Map<string, AccountModelActivity>,
): AccountRuntimeSession[] {
  const byId = new Map(accounts.map((account) => [account.id, account]));
  return assignments.filter((assignment) => {
    const hostId = String(assignment.host_account_id || assignment.hostAccountId || '');
    const servingId = String(assignment.serving_account_id || assignment.servingAccountId || '');
    const hostEmail = String(byId.get(hostId)?.profile?.email || '').trim().toLowerCase();
    const group = runtimeSchedulingGroup(assignment);
    if (!hostEmail || !servingId || hostId === servingId || !group) return false;
    return activity.get(servingId)?.sessions.some((session) =>
      runtimeSchedulingGroup(session) === group &&
      String(session.host_account_email || '').trim().toLowerCase() === hostEmail
    ) ?? false;
  });
}
