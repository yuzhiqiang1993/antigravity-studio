import { useEffect, useMemo, useState } from 'react';
import { useTranslation } from '../../../i18n';
import type { AccountInfo } from '../../../types';
import { sortAccountsByTier } from '../tierBadge';
import {
  modelSeriesKey,
  resolveBackendDispatchUnavailableReason,
  type DispatchAccountUnavailableReason,
  type DispatchModelSeriesOption,
} from '../../../domain/quota/modelDispatchLogic';
import type { ModelDispatchConfigSectionProps } from './ModelDispatchConfigSection';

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

export function useDispatchEditor({ accounts, quotas, preferredAccounts, modelOptions, focusAccountId,
  onChangePreferredAccounts }: ModelDispatchConfigSectionProps) {
  const { t } = useTranslation();
  const [modelQuery, setModelQuery] = useState('');
  const [accountSearch, setAccountSearch] = useState('');
  const [expandedSeriesKey, setExpandedSeriesKey] = useState<string | null>(() => {
    if (focusAccountId) {
      const matched = modelOptions.find((opt) =>
        (preferredAccounts[opt.seriesKey] ?? []).includes(focusAccountId),
      );
      if (matched) return matched.seriesKey;
    }
    return modelOptions[0]?.seriesKey ?? null;
  });

  useEffect(() => {
    if (focusAccountId) {
      const matched = modelOptions.find((opt) =>
        (preferredAccounts[opt.seriesKey] ?? []).includes(focusAccountId),
      );
      if (matched) {
        setExpandedSeriesKey(matched.seriesKey);
        return;
      }
    }
    if (expandedSeriesKey && modelOptions.some((opt) => opt.seriesKey === expandedSeriesKey)) {
      return;
    }
    setExpandedSeriesKey(modelOptions[0]?.seriesKey ?? null);
  }, [focusAccountId, modelOptions, preferredAccounts, expandedSeriesKey]);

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
