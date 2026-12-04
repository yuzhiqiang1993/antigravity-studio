import { useCallback, useEffect, useMemo, useState } from 'react';
import type { TranslationContext } from '../../../i18n';
import type { AccountInfo, AccountQuotaSnapshot, ActiveSessionTrack, RelayServingAssignment } from '../../../types';
import {
  isClaudeEligibleAccount,
  modelTabFamilyKey,
  SORT_MODE_DEFAULT_DIRECTION,
  type AccountModelTab,
  type AccountPoolRelayConfig,
  type AccountsSortDirection,
  type AccountsSortMode,
} from '../../../domain/quota/types';
import { runtimeSchedulingGroup } from '../../../domain/quota/modelCapabilities';
import {
  isConfiguredPoolAccount,
  relayCandidateSelectionState,
  shouldShowPoolFilterOption,
  type RelayPoolDisableReason,
} from '../../../domain/quota/accountPoolRelayLogic';
import { resolveTierGroup, type TierGroup } from '../../../domain/quota/tierResolver';
import type { TierFilterOption, TierFilterValue } from '../TierFilterChips';
import {
  collectAccountModelActivity,
  collectActiveAccountRelays,
} from '../../../domain/quota/accountActivity';
import { buildAccountRelayBadges } from '../accountRelayBadges';
import {
  applyActivePromotionOrder,
  calculateDisplayAccounts,
} from '../displaySorter';
import { useStickyActivePromotion } from '../activePromotionTracker';
import { useCoalescedGridOrder, useFlipGridAnimation } from '../../../hooks/useFlipGridAnimation';
import { useAccountsTransition } from '../useAccountsTransition';
import { computeAccountTagStats } from '../accountTagStats';

export function useAccountsListPipeline(props: UseAccountsListPipelineOptions) {


  const accountScopeState = useAccountScope(props);
  // 所有可用标签与计数（合并全局自定义标签库与账号已绑定标签）
  const tagCountsState = useTagCounts(props);

  const relayActivityState = useRelayActivity(props);
  // 过滤与排序后的展示列表；与在途活跃请求解耦（活跃状态由卡片流光体现），避免选中/释放时卡片反复跳动。
  const visibleAccountOrderState = useVisibleAccountOrder(props, accountScopeState);
  // 鼠标悬停在卡片网格上时，冻结一切自动重排与滞留退回，防止刚要点击卡片突然跑位；窗口失焦或列表清空自动复位。
  const gridTransitionState = useGridTransition(props, relayActivityState, visibleAccountOrderState);

  return { ...accountScopeState, ...tagCountsState, ...relayActivityState, ...visibleAccountOrderState, ...gridTransitionState };
}

type UseAccountsListPipelineOptions = {
  accounts: AccountInfo[];
  quotas: Record<string, AccountQuotaSnapshot>;
  customTags: string[];
  modelTab: AccountModelTab;
  setModelTab: (tab: AccountModelTab) => void;
  searchQuery: string;
  selectedTag: string | null;
  tierFilter: TierFilterValue;
  setTierFilter: (filter: TierFilterValue) => void;
  sortMode: AccountsSortMode;
  setSortMode: (mode: AccountsSortMode) => void;
  sortDirection: AccountsSortDirection;
  setSortDirection: (dir: AccountsSortDirection) => void;
  isCompactMode: boolean;
  isPrivacyMode: boolean;
  availabilityNowSeconds: number;
  activeSessions: Readonly<ActiveSessionTrack>[];
  activeRelayAssignments: Readonly<RelayServingAssignment>[];
  resolvedHostEmails: Record<string, string>;
  relayConfig: AccountPoolRelayConfig;
  excludedAccountSet: Set<string>;
  relayDisableReason: RelayPoolDisableReason;
  dashboardHostAccount: AccountInfo | null;
  t: TranslationContext['t'];
};

function useAccountScope(
  { accounts, quotas, modelTab, t, tierFilter, setTierFilter, setModelTab, sortMode, setSortMode,
    setSortDirection, relayConfig, excludedAccountSet, relayDisableReason }: UseAccountsListPipelineOptions
) {
  const claudeEligibleAccounts = useMemo(
    () => accounts.filter((acc) => isClaudeEligibleAccount(acc, quotas[acc.id])),
    [accounts, quotas]
  );
  const claudeCount = claudeEligibleAccounts.length;
  const geminiCount = accounts.length;

  const targetScopeAccounts = useMemo(
    () => (modelTab === 'CLAUDE' ? claudeEligibleAccounts : accounts),
    [modelTab, claudeEligibleAccounts, accounts]
  );

  // 订阅层级分布：按当前模型族标签页统计
  const tierCounts = useMemo(() => {
    const counts: Record<TierGroup, number> = {
      ULTRA: 0,
      PRO: 0,
      FREE: 0,
      UNAVAILABLE: 0,
      UNKNOWN: 0,
    };
    for (const account of targetScopeAccounts) {
      counts[resolveTierGroup(quotas[account.id], account.status)] += 1;
    }
    return counts;
  }, [targetScopeAccounts, quotas]);

  const poolSelection = useMemo(
    () => relayCandidateSelectionState(targetScopeAccounts, quotas, excludedAccountSet),
    [targetScopeAccounts, quotas, excludedAccountSet]
  );
  const showPoolFilter = shouldShowPoolFilterOption(
    relayConfig.enabled,
    relayDisableReason,
    poolSelection
  );

  const tierFilterOptions = useMemo<TierFilterOption[]>(() => {
    const options: TierFilterOption[] = [
      { value: 'ALL', label: t('accountsTierFilterAll'), count: targetScopeAccounts.length },
    ];
    if (showPoolFilter) {
      options.push({ value: 'POOL', label: t('accountsTierFilterPool'), count: poolSelection.selectedCount });
    }
    // 数量为 0 的分类不展示，避免表头堆一排无意义的 0。
    const groups: Array<[TierGroup, string]> = [
      ['ULTRA', t('accountsTierGroupUltra')],
      ['PRO', t('accountsTierGroupPro')],
      ['FREE', t('accountsTierGroupFree')],
      ['UNAVAILABLE', t('accountsTierGroupUnavailable')],
      ['UNKNOWN', t('accountsTierGroupUnknown')],
    ];
    for (const [group, label] of groups) {
      if (tierCounts[group] > 0) {
        options.push({ value: group, label, count: tierCounts[group] });
      }
    }
    return options;
  }, [t, targetScopeAccounts.length, showPoolFilter, poolSelection.selectedCount, tierCounts]);

  // 当前筛选的分类归零或账号池开关/成员变化导致入口消失时，自动回到全部。
  useEffect(() => {
    if (tierFilter === 'POOL') {
      if (!showPoolFilter) setTierFilter('ALL');
      return;
    }
    if (tierFilter !== 'ALL' && tierCounts[tierFilter] === 0) setTierFilter('ALL');
  }, [tierFilter, showPoolFilter, tierCounts, setTierFilter]);

  // 当账号池中没有 Claude 账号时，自动回到 Gemini 模型族
  useEffect(() => {
    if (claudeCount === 0 && modelTab !== 'GEMINI') {
      setModelTab('GEMINI');
    }
  }, [claudeCount, modelTab, setModelTab]);

  // 切换模型族 Tab 并联动默认排序
  const handleSelectModelTab = useCallback(
    (tab: AccountModelTab) => {
      if (modelTab === tab) return;
      setModelTab(tab);
      if (tab === 'CLAUDE' && sortMode === 'DEFAULT') {
        setSortMode('CLAUDE_PRIORITY');
        setSortDirection(SORT_MODE_DEFAULT_DIRECTION.CLAUDE_PRIORITY);
      } else if (tab === 'GEMINI' && sortMode === 'CLAUDE_PRIORITY') {
        setSortMode('DEFAULT');
        setSortDirection(SORT_MODE_DEFAULT_DIRECTION.DEFAULT);
      }
    },
    [modelTab, sortMode, setModelTab, setSortMode, setSortDirection]
  );
  return {
    targetScopeAccounts, claudeEligibleAccounts, claudeCount, geminiCount, tierFilterOptions,
    handleSelectModelTab
  };
}

function useTagCounts(
  { customTags, accounts }: UseAccountsListPipelineOptions
) {
  return useMemo(() => computeAccountTagStats(accounts, customTags), [accounts, customTags]);
}

function useRelayActivity(
  { modelTab, accounts, activeSessions, activeRelayAssignments, resolvedHostEmails, relayConfig,
    isPrivacyMode, t }: UseAccountsListPipelineOptions
) {
  const targetFamily = modelTabFamilyKey(modelTab);

  const accountActivity = useMemo(
    () => collectAccountModelActivity(accounts, activeSessions),
    [accounts, activeSessions]
  );
  const activeTabRelays = useMemo(
    () => collectActiveAccountRelays(accounts, activeRelayAssignments, accountActivity).filter((assignment) =>
      modelTab === 'GEMINI' ? runtimeSchedulingGroup(assignment) !== 'claude' : runtimeSchedulingGroup(assignment) === 'claude'),
    [accounts, activeRelayAssignments, accountActivity, modelTab]
  );

  const relayByGroupByAccountId = useMemo(
    () => buildAccountRelayBadges(
      accounts, activeTabRelays, resolvedHostEmails, relayConfig.candidate_min_percent, isPrivacyMode, t
    ),
    [activeTabRelays, accounts, resolvedHostEmails, relayConfig.candidate_min_percent, isPrivacyMode, t]
  );
  return { accountActivity, targetFamily, activeTabRelays, relayByGroupByAccountId };
}

function useVisibleAccountOrder(
  { searchQuery, sortMode, sortDirection, quotas, selectedTag, modelTab, resolvedHostEmails,
    relayConfig, excludedAccountSet, dashboardHostAccount, availabilityNowSeconds, tierFilter }: UseAccountsListPipelineOptions,
  { targetScopeAccounts }: ReturnType<typeof useAccountScope>
) {
  const displayAccounts = useMemo(() => {
    // 与卡片共用四宿主身份；全部清空时不能把默认主号重新当成运行中的宿主。
    return calculateDisplayAccounts(
      targetScopeAccounts,
      searchQuery,
      sortMode,
      sortDirection,
      quotas,
      selectedTag,
      modelTab,
      Math.floor(Date.now() / 1000),
      {
        activeHostEmails: Object.values(resolvedHostEmails),
        candidateMinPercent: relayConfig.candidate_min_percent,
        pinActive: true,
        fallbackHostAccountId: dashboardHostAccount?.id,
      }
    );
  }, [
    targetScopeAccounts,
    searchQuery,
    sortMode,
    sortDirection,
    quotas,
    selectedTag,
    modelTab,
    availabilityNowSeconds,
    resolvedHostEmails,
    relayConfig.candidate_min_percent,
    dashboardHostAccount?.id,
  ]);

  // 层级筛选在静态排序结果之后叠加，不改变现有搜索/标签语义
  const visibleAccounts = useMemo(
    () => displayAccounts.filter((account) => {
      if (tierFilter === 'ALL') return true;
      if (tierFilter === 'POOL') {
        return isConfiguredPoolAccount(account, quotas[account.id], excludedAccountSet);
      }
      return resolveTierGroup(quotas[account.id], account.status) === tierFilter;
    }),
    [displayAccounts, tierFilter, quotas, excludedAccountSet]
  );
  return { visibleAccounts, displayAccounts };
}

function useGridTransition(
  { accounts, modelTab, quotas, resolvedHostEmails, dashboardHostAccount, searchQuery, selectedTag,
    tierFilter, sortMode, sortDirection, isCompactMode }: UseAccountsListPipelineOptions,
  { accountActivity }: ReturnType<typeof useRelayActivity>,
  { visibleAccounts }: ReturnType<typeof useVisibleAccountOrder>
) {
  const [isGridHovered, setIsGridHovered] = useState(false);
  useEffect(() => {
    const clearHover = () => setIsGridHovered(false);
    window.addEventListener('blur', clearHover);
    return () => window.removeEventListener('blur', clearHover);
  }, []);
  useEffect(() => {
    if (visibleAccounts.length === 0) setIsGridHovered(false);
  }, [visibleAccounts.length]);

  const validAccountIds = useMemo(
    () => new Set(accounts.map((acc) => acc.id)),
    [accounts]
  );
  const promotedActiveOrder = useStickyActivePromotion(
    accountActivity,
    modelTab,
    validAccountIds,
    isGridHovered
  );

  // 正在活跃或处于 18s 热滞留期的可用非宿主账号按 FIFO 顺序稳定浮至宿主账号之后
  const promotedVisibleAccounts = useMemo(
    () => applyActivePromotionOrder(visibleAccounts, promotedActiveOrder, quotas, modelTab, {
      activeHostEmails: Object.values(resolvedHostEmails),
      pinActive: true,
      fallbackHostAccountId: dashboardHostAccount?.id,
    }),
    [visibleAccounts, promotedActiveOrder, quotas, modelTab, resolvedHostEmails, dashboardHostAccount?.id]
  );

  const orderResetKey = JSON.stringify([modelTab, searchQuery, selectedTag, tierFilter, sortMode, sortDirection]);
  const renderedAccounts = useCoalescedGridOrder(promotedVisibleAccounts, orderResetKey, isGridHovered);
  const gridContainerRef = useFlipGridAnimation(renderedAccounts, {
    animate: true,
    skipPlacement: searchQuery.trim() !== '',
    durationMs: 380,
    resetKey: orderResetKey,
  });
  const transitionRef = useAccountsTransition({
    modelTab,
    isCompactMode,
    tierFilter,
  });
  return { isGridHovered, setIsGridHovered, renderedAccounts, gridContainerRef, transitionRef };
}
