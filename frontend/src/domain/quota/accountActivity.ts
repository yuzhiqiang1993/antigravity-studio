import type { AccountInfo, HostDetailedStatus } from '../../types';
import { runtimeSchedulingGroup } from './modelCapabilities.ts';
import type { AccountPoolRelayStrategy } from '../../utils/accountPoolStrategy.ts';

/** Present keys, including empty values, are authoritative; never assign a legacy merged identity to one host. */
export function resolveAccountHostEmails(emails: Record<string, string>, hosts: HostDetailedStatus[]) {
  const has = (key: string) => Object.prototype.hasOwnProperty.call(emails, key);
  const normalize = (email: string | undefined) => String(email || '').trim().toLowerCase();
  const forHost = (type: 'ide' | 'app' | 'cli' | 'vscode') => {
    if (has(type)) return normalize(emails[type]);
    const host = hosts.find((entry) => entry.is_running &&
      (entry.type === type || (type === 'vscode' && entry.type === 'extension')));
    return normalize(host?.active_email);
  };
  return {
    ide: forHost('ide'),
    app: forHost('app'),
    cli: forHost('cli'),
    vscode: forHost('vscode'),
    app_cli: ['app', 'cli', 'vscode'].some(has) ? '' : normalize(emails.app_cli),
  };
}

/** 返回指定账号当前正在登录的宿主名称列表（与卡片「当前登录」标记共用同一份 resolvedHostEmails 口径）。 */
export function resolveActiveHostNamesForAccount(
  account: Pick<AccountInfo, 'profile'>,
  resolvedHostEmails: Record<string, string> | undefined,
): string[] {
  if (!resolvedHostEmails) return [];
  const email = (account.profile?.email || '').trim().toLowerCase();
  if (!email) return [];
  const hosts: string[] = [];
  if (resolvedHostEmails.ide === email) hosts.push('Antigravity IDE');
  if (resolvedHostEmails.app === email) hosts.push('Antigravity App');
  if (resolvedHostEmails.cli === email) hosts.push('Antigravity CLI');
  if (resolvedHostEmails.vscode === email) hosts.push('VS Code');
  if (hosts.length === 0 && resolvedHostEmails.app_cli === email) {
    hosts.push('Antigravity App / CLI');
  }
  return hosts;
}

/** 返回需要展示「正在同步至 Studio」提示的宿主登录邮箱；已被用户手动删除并抑制自动同步的邮箱不提示。 */
export function resolveUnimportedHostEmail(
  resolvedHostEmails: Record<string, string>,
  accounts: Pick<AccountInfo, 'profile'>[],
  suppressedHostSyncEmails: readonly string[] = [],
): string | null {
  const activeEmails = Object.values(resolvedHostEmails)
    .map((email) => String(email || '').trim().toLowerCase())
    .filter(Boolean);
  if (activeEmails.length === 0) return null;

  const accountEmails = new Set(
    accounts.map((a) => (a.profile?.email || '').trim().toLowerCase()).filter(Boolean)
  );
  const suppressedEmails = new Set(
    suppressedHostSyncEmails.map((email) => String(email || '').trim().toLowerCase()).filter(Boolean)
  );

  for (const email of activeEmails) {
    if (!accountEmails.has(email) && !suppressedEmails.has(email)) {
      return email;
    }
  }
  return null;
}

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

export function accountSessionStrategy(
  session: AccountRuntimeSession,
): AccountPoolRelayStrategy | 'MODEL_DISPATCH' | null {
  const strategy = String(session.routing_strategy || '').trim().toUpperCase();
  if (strategy === 'SWRR') return 'ROUND_ROBIN';
  return strategy === 'FAILOVER_RELAY' || strategy === 'RESET_FIRST' ||
    strategy === 'STICKY_SESSION' || strategy === 'ROUND_ROBIN' || strategy === 'MODEL_DISPATCH'
    ? strategy
    : null;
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
    accountSessionStrategy(session),
    isOfficial(session),
    isWorkingAccountSession(session),
    Boolean(session.is_retiring ?? session.isRetiring),
    session.title,
  ]);
}

/** One authoritative map for card beams, per-model status dots, active relay badges and sticky active promotion. */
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
  return assignments.flatMap((assignment) => {
    const hostId = String(assignment.host_account_id || assignment.hostAccountId || '');
    const servingId = String(assignment.serving_account_id || assignment.servingAccountId || '');
    const hostEmail = String(byId.get(hostId)?.profile?.email || '').trim().toLowerCase();
    const group = runtimeSchedulingGroup(assignment);
    if (!hostEmail || !servingId || hostId === servingId || !group) return [];
    const strategies = new Set((activity.get(servingId)?.sessions ?? [])
      .filter((session) => runtimeSchedulingGroup(session) === group &&
        String(session.host_account_email || '').trim().toLowerCase() === hostEmail)
      .map(accountSessionStrategy)
      .filter((strategy) => strategy === 'FAILOVER_RELAY' || strategy === 'RESET_FIRST' || strategy === 'MODEL_DISPATCH'));
    return [...strategies].map((routing_strategy) => ({ ...assignment, routing_strategy }));
  });
}
