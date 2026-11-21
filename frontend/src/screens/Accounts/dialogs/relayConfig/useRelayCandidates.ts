import { useEffect, useMemo, useState, type Dispatch } from 'react';
import {
  isRelayTokenInvalid,
  relayCandidateIDsInPriority,
  relayCandidateSearchText,
  relayCandidateSelectionState,
  resolveRelayPoolDisableReason,
  type RelayCandidateContext,
} from '../../../../domain/quota/accountPoolRelayLogic';
import { sortAccountsByTier } from '../../tierBadge';
import { isClaudeEligibleAccount } from '../../../../domain/quota/types';
import type { AccountPoolRelayConfigDialogProps } from '../AccountPoolRelayConfigDialog';
import { relayPreviewMatchesDraft, type RelayDialogDraftState, type RelayDialogDraftAction } from './relayDraft';

function useRelayHosts({ accounts, activeHostEmails, ideActiveEmail, appCliActiveEmail }: AccountPoolRelayConfigDialogProps) {
  const hostAccountIDs = useMemo(() => {
    const emails = new Set(
      (activeHostEmails ?? [ideActiveEmail, appCliActiveEmail])
        .map((email) => String(email || '').trim().toLowerCase())
        .filter(Boolean)
    );
    const ids = new Set(
      accounts
        .filter((account) => emails.has(String(account.profile?.email || '').toLowerCase()))
        .map((account) => account.id)
    );
    if (activeHostEmails === undefined && ids.size === 0) {
      const active = accounts.find((account) => account.is_active);
      if (active) ids.add(active.id);
    }
    return ids;
  }, [accounts, activeHostEmails, ideActiveEmail, appCliActiveEmail]);
  const relayDisableHostIDs = useMemo(() => {
    if (hostAccountIDs.size > 0) return hostAccountIDs;
    return new Set(
      accounts
        .filter((acc) => acc.is_active && acc.status !== 'ERROR' && acc.status !== 'EXPIRED')
        .map((acc) => acc.id)
    );
  }, [accounts, hostAccountIDs]);
  return { hostAccountIDs, relayDisableHostIDs };
}

function useCandidateFilter(props: AccountPoolRelayConfigDialogProps) {
  const { accounts, quotas, open, initialModelDispatchEnabled, initialDispatchTab } = props;
  const [searchQuery, setSearchQuery] = useState('');
  const [selectedTag, setSelectedTag] = useState<string | null>(null);
  useEffect(() => {
    if (!open) return;
    setSearchQuery('');
    setSelectedTag(null);
  }, [open, initialModelDispatchEnabled, initialDispatchTab]);
  const candidates = useMemo(() => {
    const tierSorted = sortAccountsByTier(accounts, quotas);
    return tierSorted.sort((a, b) => {
      const invalidA = isRelayTokenInvalid(a, quotas[a.id]) ? 1 : 0;
      const invalidB = isRelayTokenInvalid(b, quotas[b.id]) ? 1 : 0;
      return invalidA - invalidB;
    });
  }, [accounts, quotas]);

  // 单次 O(N) 遍历同时构建排好序的唯一标签列表与各标签计数 Map
  const { candidateTags, candidateTagCounts } = useMemo(() => {
    const counts = new Map<string, number>();
    for (const account of candidates) {
      for (const tag of account.tags || []) {
        counts.set(tag, (counts.get(tag) || 0) + 1);
      }
    }
    return {
      candidateTags: Array.from(counts.keys()).sort(),
      candidateTagCounts: counts,
    };
  }, [candidates]);

  const filteredCandidates = useMemo(() => {
    const query = searchQuery.trim().toLowerCase();
    return candidates.filter((account) => {
      if (selectedTag && !(account.tags || []).includes(selectedTag)) return false;
      return query === '' || relayCandidateSearchText(account).includes(query);
    });
  }, [candidates, searchQuery, selectedTag]);
  return { candidates, filteredCandidates, candidateTags, candidateTagCounts, searchQuery, selectedTag,
    onSearchQueryChange: setSearchQuery, onSelectedTagChange: setSelectedTag };
}

export function useRelayCandidates(props: AccountPoolRelayConfigDialogProps, draft: RelayDialogDraftState,
  dispatchDraft: Dispatch<RelayDialogDraftAction>,
) {
  const { accounts, quotas, topRelayAccounts, previewGroup, onPreviewGroupChange, isDark, isPrivacyMode } = props;
  const { excludedIDs, candidateMinPercent, enabled } = draft;
  const filter = useCandidateFilter(props);
  const { candidates, filteredCandidates } = filter;
  const { hostAccountIDs, relayDisableHostIDs } = useRelayHosts(props);
  const previewMatchesDraft = relayPreviewMatchesDraft(draft, props.config, props.configRevision, accounts);
  const hasClaudeAccounts = useMemo(
    () => accounts.some((account) => isClaudeEligibleAccount(account, quotas[account.id])),
    [accounts, quotas]
  );
  const relayContext: RelayCandidateContext = {
    quotas,
    schedulingGroup: previewMatchesDraft ? previewGroup : undefined,
    excludedIDs,
    servingIDs: hostAccountIDs,
    topRelayAccountIDs: topRelayAccounts.map((account) => account.id),
    candidateMinPercent,
  };
  const orderedCandidateIDs = relayCandidateIDsInPriority(candidates, relayContext);
  const primaryStandbyID = orderedCandidateIDs[0] || null;

  const { selectedCount: selectedCandidateCount } = relayCandidateSelectionState(candidates, quotas, excludedIDs);
  const visibleSelection = relayCandidateSelectionState(filteredCandidates, quotas, excludedIDs);

  const setCandidateSelected = (accountID: string, selected: boolean) => {
    dispatchDraft({
      type: 'UPDATE_EXCLUDED',
      updater: (previous) => {
        const next = new Set(previous);
        if (selected) next.delete(accountID);
        else next.add(accountID);
        return next;
      },
    });
  };

  const setVisibleCandidatesSelected = (selected: boolean) => {
    dispatchDraft({
      type: 'UPDATE_EXCLUDED',
      updater: (previous) => {
        const next = new Set(previous);
        filteredCandidates.forEach((account) => {
          if (isRelayTokenInvalid(account, quotas[account.id])) return;
          if (selected) next.delete(account.id);
          else next.add(account.id);
        });
        return next;
      },
    });
  };

  const relayDisableReason = resolveRelayPoolDisableReason(accounts, quotas, excludedIDs, relayDisableHostIDs);
  return {
    relayDisableReason,
    pool: { ...filter, quotas, excludedIDs, relayContext, primaryStandbyID, hasClaudeAccounts, visibleSelection,
      selectedCandidateCount, enabled, previewGroup, previewMatchesDraft, isPrivacyMode, isDark, onPreviewGroupChange,
      onSetCandidateSelected: setCandidateSelected, onSetVisibleCandidatesSelected: setVisibleCandidatesSelected },
  };
}
