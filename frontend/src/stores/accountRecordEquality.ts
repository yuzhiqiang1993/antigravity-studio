import type { AccountInfo } from '../types';
import { sameStringList } from '../utils/sameStringList';

const isSameProfile = (a?: AccountInfo['profile'], b?: AccountInfo['profile']): boolean => {
  if (a === b) return true;
  if (!a || !b) return false;
  return (
    a.email === b.email &&
    a.name === b.name &&
    a.avatarUrl === b.avatarUrl &&
    a.tier === b.tier &&
    a.planName === b.planName
  );
};

const isSameTokens = (a?: AccountInfo['tokens'], b?: AccountInfo['tokens']): boolean => {
  if (a === b) return true;
  if (!a || !b) return false;
  return (
    a.access_token === b.access_token &&
    a.refresh_token === b.refresh_token &&
    a.expiry_timestamp === b.expiry_timestamp &&
    a.token_type === b.token_type &&
    a.id_token === b.id_token
  );
};

export const isSameProxyConfig = (
  a?: AccountInfo['proxy_config'] | null,
  b?: AccountInfo['proxy_config'] | null,
): boolean => {
  if (a === b) return true;
  if (!a || !b) return false;
  return (
    a.enabled === b.enabled &&
    a.protocol === b.protocol &&
    a.host === b.host &&
    a.port === b.port &&
    a.username === b.username &&
    a.password === b.password
  );
};

export const isSameAccountRecord = (prev: AccountInfo, next: AccountInfo): boolean => {
  if (prev === next) return true;
  if (!prev || !next || prev.id !== next.id) return false;
  return (
    prev.is_active === next.is_active &&
    prev.is_pinned === next.is_pinned &&
    prev.sort_order === next.sort_order &&
    prev.status === next.status &&
    prev.added_at === next.added_at &&
    prev.last_refreshed_at === next.last_refreshed_at &&
    prev.last_error_message === next.last_error_message &&
    prev.custom_note === next.custom_note &&
    prev.gemini_status === next.gemini_status &&
    prev.claude_status === next.claude_status &&
    prev.cloud_code_project_id === next.cloud_code_project_id &&
    prev.has_usable_credential === next.has_usable_credential &&
    prev.has_refresh_token === next.has_refresh_token &&
    prev.needs_aicode_reauth === next.needs_aicode_reauth &&
    isSameProfile(prev.profile, next.profile) &&
    isSameTokens(prev.tokens, next.tokens) &&
    sameStringList(prev.tags, next.tags) &&
    isSameProxyConfig(prev.proxy_config, next.proxy_config)
  );
};

export const reconcileAccountsList = (prev: AccountInfo[], incoming: AccountInfo[]): AccountInfo[] => {
  if (prev.length === 0 || incoming.length === 0) return incoming;
  const prevById = new Map<string, AccountInfo>();
  for (const item of prev) {
    if (item?.id) prevById.set(item.id, item);
  }
  let allSameOrderAndRef = prev.length === incoming.length;
  const reconciled = incoming.map((item, idx) => {
    const existing = item?.id ? prevById.get(item.id) : undefined;
    if (existing && isSameAccountRecord(existing, item)) {
      if (prev[idx] !== existing) allSameOrderAndRef = false;
      return existing;
    }
    allSameOrderAndRef = false;
    return item;
  });
  return allSameOrderAndRef ? prev : reconciled;
};
