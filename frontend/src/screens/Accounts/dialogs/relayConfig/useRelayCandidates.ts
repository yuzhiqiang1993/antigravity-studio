import { useMemo, useState, type Dispatch } from 'react';
import {
  isRelayTokenInvalid,
  relayCandidateIDsInPriority,
  relayCandidateSearchText,
  relayCandidateSelectionState,
  resolveRelayPoolDisableReason,
  type RelayCandidateContext,
} from '../../../../domain/quota/accountPoolRelayLogic';
import { sortAccountsByTier } from '../../../../domain/quota/tierBadgeStyle';
import { isClaudeEligibleAccount } from '../../../../domain/quota/types';
import {
  relayPreviewMatchesDraft,
  type AccountPoolRelayConfigDialogProps,
  type RelayDialogDraftState,
  type RelayDialogDraftAction,
} from './relayDraft';

function useCandidateFilter(props: AccountPoolRelayConfigDialogProps) {
  const { accounts, quotas } = props;
  const [searchQuery, setSearchQuery] = useState('');
  const [selectedTag, setSelectedTag] = useState<string | null>(null);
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
    if (!selectedTag && !query) return candidates;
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
  const { excludedIDs, enabled } = draft;
  const filter = useCandidateFilter(props);
  const { candidates, filteredCandidates } = filter;
  const { relayHostAccountIDs } = props;
  const previewMatchesDraft = relayPreviewMatchesDraft(draft, props.config, props.configRevision, accounts);
  const hasClaudeAccounts = useMemo(
    () => accounts.some((account) => isClaudeEligibleAccount(account, quotas[account.id])),
    [accounts, quotas]
  );
  const relayContext: RelayCandidateContext = {
    quotas,
    schedulingGroup: previewMatchesDraft ? previewGroup : undefined,
    excludedIDs,
    servingIDs: relayHostAccountIDs,
    topRelayAccountIDs: topRelayAccounts.map((account) => account.id),
  };
  const orderedCandidateIDs = relayCandidateIDsInPriority(candidates, relayContext);
  const primaryStandbyID = orderedCandidateIDs[0] || null;

  const selection = relayCandidateSelectionState(candidates, quotas, excludedIDs);
  const visibleSelection = filteredCandidates === candidates
    ? selection
    : relayCandidateSelectionState(filteredCandidates, quotas, excludedIDs);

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

  const relayDisableReason = resolveRelayPoolDisableReason(accounts, quotas, excludedIDs, relayHostAccountIDs);
  return {
    relayDisableReason,
    pool: { ...filter, relayContext, primaryStandbyID, hasClaudeAccounts, visibleSelection,
      selectedCandidateCount: selection.selectedCount, enabled, previewGroup, previewMatchesDraft, isPrivacyMode, isDark, onPreviewGroupChange,
      onSetCandidateSelected: setCandidateSelected, onSetVisibleCandidatesSelected: setVisibleCandidatesSelected },
  };
}
