import { useEffect, useMemo, useState } from 'react';
import { useTranslation } from '../../../i18n';
import type { AccountInfo, AccountQuotaSnapshot } from '../../../types';
import type { DispatchAccountAvailability } from '../../../types/ipc';
import { sortAccountsByTier } from '../tierBadge';
import {
  modelSeriesKey,
  resolveBackendDispatchUnavailableReason,
  type DispatchAccountUnavailableReason,
  type DispatchModelSeriesOption,
} from '../../../domain/quota/modelDispatchLogic';

export interface ModelDispatchConfigSectionProps {
  accounts: AccountInfo[];
  quotas: Record<string, AccountQuotaSnapshot>;
  excludedIDs: Set<string>;
  /** 后端 `EvaluateModelDispatch` 返回的权威 `(seriesKey -> accountId -> availability)` 映射。 */
  availabilityBySeries?: Record<string, Record<string, DispatchAccountAvailability>>;
  modelOptions: DispatchModelSeriesOption[];
  preferredAccounts: Record<string, string[]>;
  focusAccountId?: string | null;
  isPrivacyMode: boolean;
  isDark: boolean;
  onChangePreferredAccounts: (next: Record<string, string[]>) => void;
}

function matchesAccountSearch(account: AccountInfo, query: string): boolean {
  if (!query) return true;
  const hay = [
    account.profile?.email || '',
    account.custom_note || '',
    ...(account.tags || []),
  ]
    .join(' ')
    .toLowerCase();
  return hay.includes(query);
}

function resolveDefaultExpandedSeriesKey(
  modelOptions: DispatchModelSeriesOption[],
  preferredAccounts: Record<string, string[]>,
  focusAccountId?: string | null,
): string | null {
  if (focusAccountId) {
    const matched = modelOptions.find((opt) =>
      (preferredAccounts[opt.seriesKey] ?? []).includes(focusAccountId),
    );
    if (matched) return matched.seriesKey;
  }
  return modelOptions[0]?.seriesKey ?? null;
}

export function useDispatchEditor({ accounts, quotas, preferredAccounts, modelOptions, focusAccountId,
  onChangePreferredAccounts }: ModelDispatchConfigSectionProps) {
  const { t } = useTranslation();
  const [modelQuery, setModelQuery] = useState('');
  const [accountSearch, setAccountSearch] = useState('');
  const focusKey = focusAccountId ?? '';
  const [initializedFocusKey, setInitializedFocusKey] = useState<string | null>(() =>
    modelOptions.length > 0 ? focusKey : null,
  );
  const [expandedSeriesKey, setExpandedSeriesKey] = useState<string | null>(() =>
    resolveDefaultExpandedSeriesKey(modelOptions, preferredAccounts, focusAccountId),
  );

  useEffect(() => {
    if (modelOptions.length === 0) return;
    if (initializedFocusKey !== focusKey) {
      setInitializedFocusKey(focusKey);
      setExpandedSeriesKey(
        resolveDefaultExpandedSeriesKey(modelOptions, preferredAccounts, focusAccountId),
      );
      return;
    }
    if (expandedSeriesKey !== null && !modelOptions.some((opt) => opt.seriesKey === expandedSeriesKey)) {
      setExpandedSeriesKey(modelOptions[0]?.seriesKey ?? null);
    }
  }, [focusKey, focusAccountId, initializedFocusKey, modelOptions, preferredAccounts, expandedSeriesKey]);

  const sortedAccounts = useMemo(
    () => sortAccountsByTier(accounts, quotas),
    [accounts, quotas],
  );

  const accountById = useMemo(() => {
    const map = new Map<string, AccountInfo>();
    for (const acc of accounts) {
      map.set(acc.id, acc);
    }
    return map;
  }, [accounts]);

  const filteredModels = useMemo(() => {
    const q = modelQuery.trim().toLowerCase();
    if (!q) return modelOptions;
    return modelOptions.filter(
      (opt) =>
        opt.displayName.toLowerCase().includes(q) ||
        opt.seriesKey.toLowerCase().includes(q) ||
        opt.aliases.some((alias) => alias.toLowerCase().includes(q)),
    );
  }, [modelOptions, modelQuery]);

  const normalizedAccountSearch = accountSearch.trim().toLowerCase();

  const configuredModelCount = useMemo(
    () =>
      Object.entries(preferredAccounts).filter(
        ([k, list]) => modelSeriesKey(k) !== '' && Array.isArray(list) && list.length > 0,
      ).length,
    [preferredAccounts],
  );

  const setModelPreferredList = (seriesKey: string, list: string[]) => {
    const key = modelSeriesKey(seriesKey);
    if (!key) return;
    const next = { ...preferredAccounts };
    const clean = Array.from(new Set(list.map((id) => id.trim()).filter(Boolean)));
    if (clean.length === 0) {
      delete next[key];
    } else {
      next[key] = clean;
    }
    onChangePreferredAccounts(next);
  };

  const toggleModelAccount = (seriesKey: string, accountId: string) => {
    const key = modelSeriesKey(seriesKey);
    if (!key) return;
    const current = new Set(preferredAccounts[key] ?? []);
    if (current.has(accountId)) {
      current.delete(accountId);
    } else {
      current.add(accountId);
    }
    setModelPreferredList(key, Array.from(current));
  };
  return {
    t, modelQuery, setModelQuery, accountSearch, setAccountSearch, expandedSeriesKey, setExpandedSeriesKey,
    sortedAccounts, accountById, filteredModels, normalizedAccountSearch, configuredModelCount, setModelPreferredList, toggleModelAccount
  };
}

export type DispatchSeriesProps = ModelDispatchConfigSectionProps & ReturnType<typeof useDispatchEditor> & { opt: DispatchModelSeriesOption };

export function seriesSelection(
  { preferredAccounts, opt, expandedSeriesKey, sortedAccounts, availabilityBySeries, excludedIDs,
    normalizedAccountSearch }: DispatchSeriesProps
) {
  const selectedIds = preferredAccounts[opt.seriesKey] ?? [];
  const selectedSet = new Set(selectedIds);
  const hasRule = selectedIds.length > 0;
  const isExpanded = expandedSeriesKey === opt.seriesKey;

  const unavailableReasonById = new Map<string, DispatchAccountUnavailableReason>();
  const availableAccounts: AccountInfo[] = [];
  for (const acc of sortedAccounts) {
    const reason = resolveBackendDispatchUnavailableReason(
      availabilityBySeries,
      opt.seriesKey,
      acc.id,
      excludedIDs,
    );
    if (reason === null) {
      availableAccounts.push(acc);
    } else {
      unavailableReasonById.set(acc.id, reason);
    }
  }
  const availableIdSet = new Set(availableAccounts.map((acc) => acc.id));
  const selectableAccounts = availableAccounts.filter((acc) =>
    matchesAccountSearch(acc, normalizedAccountSearch),
  );
  const unavailableSelectedIds = selectedIds.filter((id) => !availableIdSet.has(id));
  return {
    isExpanded, hasRule, selectedIds, unavailableReasonById, availableAccounts, selectableAccounts,
    selectedSet, unavailableSelectedIds
  };
}
