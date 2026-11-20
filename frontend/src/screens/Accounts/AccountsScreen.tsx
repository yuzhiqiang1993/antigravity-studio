import React, { useMemo, useState, useEffect, useRef, useCallback } from 'react';
import { RefreshCw } from 'lucide-react';
import { useShallow } from 'zustand/react/shallow';
import type { AccountInfo, AccountQuotaSnapshot } from '../../types';
import { StudioApi } from '../../ipc/bindings';
import type { AccountWakeProgress as BackendWakeProgress } from '../../ipc/bindings';
import { notify } from '../../stores/useNotificationStore';
import { useAccountStore } from '../../stores/useAccountStore';
import { useModelStore } from '../../stores/useModelStore';
import { useOverviewStore } from '../../stores/useOverviewStore';
import { usePrivacyStore } from '../../stores/usePrivacyStore';
import { useAccountViewStore } from '../../stores/useAccountViewStore';
import { useTranslation } from '../../i18n';
import { AccountsTopBar } from './AccountsTopBar';
import { AccountPoolDashboard } from './AccountPoolDashboard';
import { AccountCardItem, EMPTY_SESSIONS, type AccountCardHandlers } from './AccountCardItem';
import { buildAccountRelayBadges, resolveAccountHostActivity } from './accountRelayBadges';
import {
  AccountPoolRelayConfig,
  AccountPoolRelayStrategy,
  type AccountModelTab,
  type AccountCardState,
  isClaudeEligibleAccount,
  isAccountPoolMember,
  modelTabFamilyKey,
  maskEmail,
  SORT_MODE_DEFAULT_DIRECTION,
  DEFAULT_CANDIDATE_MIN_PERCENT,
  DEFAULT_RATE_LIMIT_COOLDOWN_SECONDS,
} from './types';
import {
  applyActivePromotionOrder,
  calculateDisplayAccounts,
} from './displaySorter';
import { useStickyActivePromotion } from './activePromotionTracker';
import { runtimeSchedulingGroup, type SchedulingGroup } from './modelCapabilities';
import { resolveTierGroup, type TierGroup } from './tierResolver';
import { TierFilterChips, type TierFilterOption } from './TierFilterChips';
import { useCoalescedGridOrder, useFlipGridAnimation } from '../../hooks/useFlipGridAnimation';
import { useAccountsTransition } from './useAccountsTransition';
import { useAccountSwitchFeedback } from './useAccountSwitchFeedback';
import { useAccountActions } from './useAccountActions';
import { useQuotaResetClock } from '../../hooks/useQuotaResetClock';
import {
  accountSessionSignature,
  collectAccountModelActivity,
  collectActiveAccountRelays,
  resolveAccountHostEmails,
} from './accountActivity';
import { accountPoolStrategyLabel } from '../../utils/accountPoolStrategy';
import {
  hasModelDispatchRules,
  aggregateDispatchModelSeries,
  buildPreferredModelsByAccountMap,
  resolveCorePoolStrategy,
  resolveModelDispatchEnabled,
} from './dialogs/modelDispatchLogic';
import {
  relayCandidateSelectionState,
  resolveRelayPoolDisableReason,
} from './dialogs/accountPoolRelayLogic';
import { configSaveErrorMessage, runConfigSave } from '../../utils/configSave';
import { dragRegionStyle, noDragStyle } from '../../utils/windowControls';

const AccountExportDialog = React.lazy(() => import('./dialogs/AccountExportDialog').then(m => ({ default: m.AccountExportDialog })));
const AccountAPIDebugDialog = React.lazy(() => import('./dialogs/AccountAPIDebugDialog').then(m => ({ default: m.AccountAPIDebugDialog })));
import { AccountsDialogsHost } from './dialogs/AccountsDialogsHost';
import type { ClaudeScreeningProgress } from '../../ipc/bindings';
import { StudioEvents } from '../../ipc/events';

const EMPTY_RELAY_BY_GROUP: NonNullable<AccountCardState['relayByGroup']> = {};


const EMPTY_PREFERRED_MODELS_MAP: Record<string, string[]> = {};
const EMPTY_PREFERRED_MODELS: string[] = [];

export interface AccountsScreenProps {
  accounts?: AccountInfo[];
  quotas?: Record<string, AccountQuotaSnapshot>;
  onRefresh?: () => void;
  isDark?: boolean;
  onNavigateToSession?: (sessionId: string) => void;
  openRelayConfigRequest?: {
    nonce: number;
    modelDispatchEnabled?: boolean;
    tab?: 'accounts' | 'pool';
    focusAccountId?: string | null;
  } | null;
  onConsumeOpenRelayConfigRequest?: () => void;
}

export const AccountsScreen: React.FC<AccountsScreenProps> = ({
  accounts: propAccounts,
  quotas: propQuotas,
  onRefresh = () => {},
  isDark = false,
  onNavigateToSession,
  openRelayConfigRequest,
  onConsumeOpenRelayConfigRequest,
}) => {
  const storeAccounts = useAccountStore((s) => s.accounts);
  const customTags = useAccountStore((s) => s.customTags);
  const storeQuotas = useAccountStore((s) => s.quotas);
  const accounts = propAccounts ?? storeAccounts;
  const quotas = propQuotas ?? storeQuotas;
  const quotaRefreshFailures = useAccountStore((state) => state.quotaRefreshFailures);
  const availabilityNowSeconds = useQuotaResetClock(quotas);
  const { t, s, language } = useTranslation();
  const isDebugMode = useModelStore((state) => Boolean(state.config?.developer_mode));
  const [debugAccount, setDebugAccount] = useState<{ id: string; email: string } | null>(null);

  useEffect(() => {
    if (!isDebugMode) setDebugAccount(null);
  }, [isDebugMode]);

  // 1. 模型族分段选项 (Gemini / Claude) — 提升至 store，切页后保留
  const modelTab = useAccountStore((s) => s.modelTab);
  const setModelTab = useAccountStore((s) => s.setModelTab);

  // 2. 搜索与筛选
  const searchQuery = useAccountStore((s) => s.searchQuery);
  const setSearchQuery = useAccountStore((s) => s.setSearchQuery);
  const selectedTag = useAccountStore((s) => s.selectedTag);
  const setSelectedTag = useAccountStore((s) => s.setSelectedTag);
  const tierFilter = useAccountStore((s) => s.tierFilter);
  const setTierFilter = useAccountStore((s) => s.setTierFilter);


  // 3. 排序模式与升降序
  const sortMode = useAccountStore((s) => s.sortMode);
  const setSortMode = useAccountStore((s) => s.setSortMode);
  const sortDirection = useAccountStore((s) => s.sortDirection);
  const setSortDirection = useAccountStore((s) => s.setSortDirection);

  // 4. 脱敏模式（对齐 CMP 全局 ActivityRepository.isPrivacyMode）
  const isPrivacyMode = usePrivacyStore((state) => state.isPrivacyMode);
  const togglePrivacyMode = usePrivacyStore((state) => state.togglePrivacyMode);
  const isCompactMode = useAccountViewStore((state) => state.isCompactMode);
  const toggleCompactMode = useAccountViewStore((state) => state.toggleCompactMode);

  // 5. 正在刷新的账号 ID 集合与全局刷新状态
  const refreshingAccountIds = useAccountStore((state) => state.refreshingAccountIds);
  const isRefreshingAll = useAccountStore((state) => state.isRefreshingAll);
  const quotaRefreshStates = useAccountStore((state) => state.quotaRefreshStates);

  // 6. 已提交配置读取共享 store；排除列表内容未变时保持引用，避免重复查询候选账号。
  const configRevision = useModelStore((state) => state.config?.config_revision ?? null);
  const relayEnabled = useModelStore((state) => state.config?.account_pool_relay_config?.enabled ?? true);
  const modelDispatchEnabled = useModelStore((state) =>
    resolveModelDispatchEnabled(state.config?.account_pool_relay_config)
  );
  const relayStrategy = useModelStore((state) =>
    resolveCorePoolStrategy(state.config?.account_pool_relay_config)
  );
  const candidateMinPercent = useModelStore((state) => state.config?.account_pool_relay_config?.candidate_min_percent ?? DEFAULT_CANDIDATE_MIN_PERCENT);
  const rateLimitCooldownSeconds = useModelStore((state) => state.config?.account_pool_relay_config?.rate_limit_cooldown_seconds || DEFAULT_RATE_LIMIT_COOLDOWN_SECONDS);
  const excludedAccountIds = useModelStore(useShallow((state) => state.config?.account_pool_relay_config?.excluded_account_ids ?? []));
  const modelPriorityFallback = useModelStore(
    (state) => state.config?.account_pool_relay_config?.model_priority_fallback
  );
  const modelPreferredAccounts = useModelStore(
    (state) => state.config?.account_pool_relay_config?.model_preferred_accounts ?? EMPTY_PREFERRED_MODELS_MAP
  );
  const officialCatalogModels = useModelStore((state) => state.officialCatalog?.models);
  const relayConfig = useMemo<AccountPoolRelayConfig>(() => ({
    enabled: relayEnabled,
    model_dispatch_enabled: modelDispatchEnabled,
    strategy: relayStrategy as AccountPoolRelayStrategy,
    candidate_min_percent: candidateMinPercent,
    rate_limit_cooldown_seconds: rateLimitCooldownSeconds,
    excluded_account_ids: excludedAccountIds,
    model_priority_fallback: modelPriorityFallback,
    model_preferred_accounts: modelPreferredAccounts,
  }), [
    relayEnabled,
    modelDispatchEnabled,
    relayStrategy,
    candidateMinPercent,
    rateLimitCooldownSeconds,
    excludedAccountIds,
    modelPriorityFallback,
    modelPreferredAccounts,
  ]);
  const excludedAccountSet = useMemo(() => new Set(excludedAccountIds), [excludedAccountIds]);

  const preferredModelsByAccountId = useMemo(() => {
    if (!relayConfig.enabled || !modelDispatchEnabled) {
      return new Map<string, string[]>();
    }
    const rawMap = buildPreferredModelsByAccountMap(modelPreferredAccounts);
    const entries = Object.entries(rawMap);
    if (entries.length === 0) return new Map<string, string[]>();
    const seriesList = aggregateDispatchModelSeries(officialCatalogModels ?? [], quotas);
    const displayByKey = new Map(seriesList.map((item) => [item.seriesKey, item.displayName]));
    const result = new Map<string, string[]>();
    for (const [accountId, models] of entries) {
      if (!models || models.length === 0) continue;
      result.set(accountId, models.map((id) => displayByKey.get(id) ?? id));
    }
    return result;
  }, [relayConfig.enabled, modelDispatchEnabled, modelPreferredAccounts, officialCatalogModels, quotas]);

  const relaySavePending = useRef(false);
  const [relaySaving, setRelaySaving] = useState(false);

  // 7. 配额自动刷新设置 (真实持久化状态)
  const quotaAutoRefreshEnabled = useModelStore((state) => state.config?.quota_auto_refresh_enabled ?? true);
  const quotaActiveIntervalSeconds = useModelStore((state) => state.config?.quota_active_interval_seconds ?? 60);
  const quotaBackgroundIntervalSeconds = useModelStore((state) => state.config?.quota_background_interval_seconds ?? 1800);

  useEffect(() => {
    // Only reads backend scheduling state; never starts an upstream quota fetch.
    void useAccountStore.getState().fetchQuotaRefreshStates();
  }, [accounts, quotaAutoRefreshEnabled, quotaActiveIntervalSeconds, quotaBackgroundIntervalSeconds]);

  // 8. 宿主状态与在途会话（真实运行态）
  const hosts = useOverviewStore((state) => state.hosts);
  const refreshSwitchHosts = React.useCallback(() => useOverviewStore.getState().fetchHosts(true), []);
  const [activeSessions, setActiveSessions] = useState<any[]>([]);
  const [hostActiveEmails, setHostActiveEmails] = useState<Record<string, string>>({});
  const resolvedHostEmails = useMemo(() => resolveAccountHostEmails(hostActiveEmails, hosts), [hostActiveEmails, hosts]);
  const hostEmailSnapshotVersion = useRef(0);
  const refreshHostActiveEmails = useCallback(async () => {
    const version = ++hostEmailSnapshotVersion.current;
    const emails = await StudioApi.getHostActiveEmails();
    if (version === hostEmailSnapshotVersion.current) setHostActiveEmails(emails);
  }, []);

  // 9. 弹窗状态
  const [showAddModal, setShowAddModal] = useState(false);
  const [exportMode, setExportMode] = useState<'copy' | 'file' | null>(null);
  const [showWakeModal, setShowWakeModal] = useState(false);
  const [wakeAccountId, setWakeAccountId] = useState<string | null>(null);
  const [showSwitchModal, setShowSwitchModal] = useState(false);
  const [accountToSwitch, setAccountToSwitch] = useState<AccountInfo | null>(null);

  const [showAnomalyModal, setShowAnomalyModal] = useState(false);
  const [accountForAnomaly, setAccountForAnomaly] = useState<AccountInfo | null>(null);
  const [showTagsModal, setShowTagsModal] = useState(false);
  const [accountForTags, setAccountForTags] = useState<AccountInfo | null>(null);
  const [showManageTagsModal, setShowManageTagsModal] = useState(false);
  const [showProxyModal, setShowProxyModal] = useState(false);
  const [accountForProxy, setAccountForProxy] = useState<AccountInfo | null>(null);
  const [showQuotaRefreshModal, setShowQuotaRefreshModal] = useState(false);
  const [showRelayConfigModal, setShowRelayConfigModal] = useState(false);
  const [relayDialogDraft, setRelayDialogDraft] = useState<{
    modelDispatchEnabled?: boolean | null;
    tab?: 'accounts' | 'pool' | null;
    focusAccountId?: string | null;
  } | null>(null);

  useEffect(() => {
    if (!openRelayConfigRequest) return;
    setRelayDialogDraft({
      modelDispatchEnabled: openRelayConfigRequest.modelDispatchEnabled ?? null,
      tab: openRelayConfigRequest.tab ?? null,
      focusAccountId: openRelayConfigRequest.focusAccountId ?? null,
    });
    setShowRelayConfigModal(true);
    onConsumeOpenRelayConfigRequest?.();
  }, [openRelayConfigRequest, onConsumeOpenRelayConfigRequest]);
  const [showClaudeScreeningModal, setShowClaudeScreeningModal] = useState(false);
  const [claudeScreeningAccountId, setClaudeScreeningAccountId] = useState<string | null>(null);
  const [claudeScreeningProgress, setClaudeScreeningProgress] = useState<ClaudeScreeningProgress | null>(null);
  const [accountWakeProgress, setAccountWakeProgress] = useState<BackendWakeProgress | null>(null);
  const {
    switchingAccountId,
    setSwitchingAccountId,
    switchFeedbackByAccountId,
    beginSwitchFeedback,
    finishSwitchFeedback,
  } = useAccountSwitchFeedback(t('accountsSwitching'));
  const [relayPreviewGroup, setRelayPreviewGroup] = useState<SchedulingGroup>(modelTabFamilyKey(modelTab));
  const [relayPreview, setRelayPreview] = useState<{ group: SchedulingGroup; revision: number | null; accounts: AccountInfo[] } | null>(null);
  const topRelayAccounts = relayPreview?.group === relayPreviewGroup && relayPreview.revision === configRevision ? relayPreview.accounts : [];
  const [activeRelayAssignments, setActiveRelayAssignments] = useState<any[]>([]);

  const refreshServingState = React.useCallback(async () => {
    try {
      const assignments = await StudioApi.getActiveRelayAssignments();
      setActiveRelayAssignments(assignments || []);
    } catch (err) {
      console.warn('[AccountsScreen] refreshServingState error:', err);
    }
  }, []);

  // 配置由 App 全局初始化和订阅；本页同步宿主及原始在途会话。
  useEffect(() => {
    let disposed = false;
    let receivedSessionEvent = false;
    refreshServingState();
    const unlistenServing = StudioEvents.onAccountPoolServingChanged(() => {
      refreshServingState();
    });

    const refreshHostsAndSessions = async () => {
      if (disposed) return;
      void useOverviewStore.getState().fetchHosts();
      const data = await StudioApi.getOverviewData().catch(() => null);
      if (!disposed && !receivedSessionEvent && Array.isArray(data?.topology_sessions)) {
        setActiveSessions(data.topology_sessions);
      }
      if (!disposed) await refreshHostActiveEmails().catch(() => {});
    };

    StudioApi.syncHostAccounts()
      .then(() => refreshHostsAndSessions())
      .catch(() => refreshHostsAndSessions());

    // 实时监听活跃会话事件更新（加入结构性状态比对，阻断流式期间高频 token 广播引发的无意义全屏重渲染）
    const unlistenSessions = StudioEvents.onActiveSessions((sessions: any) => {
      if (!Array.isArray(sessions) || disposed) return;
      receivedSessionEvent = true;
      setActiveSessions((prev) => {
        if (prev.length !== sessions.length) return sessions;
        let isSame = true;
        for (let i = 0; i < sessions.length; i++) {
          const a = prev[i];
          const b = sessions[i];
          if (!a || !b) {
            isSame = false;
            break;
          }
          if (accountSessionSignature(a) !== accountSessionSignature(b)) {
            isSame = false;
            break;
          }
        }
        return isSame ? prev : sessions;
      });
    });
    const unlistenHosts = StudioEvents.onHostStatusChanged(() => {
      void useOverviewStore.getState().fetchHosts();
      void refreshHostActiveEmails().catch(() => {});
    });
    const unlistenActiveEmails = StudioEvents.onHostActiveEmailsChanged((emails) => {
      if (disposed) return;
      ++hostEmailSnapshotVersion.current;
      setHostActiveEmails(emails);
    });

    const unlistenScreening = StudioEvents.onClaudeScreeningProgress((p: ClaudeScreeningProgress) => {
      if (p) setClaudeScreeningProgress(p);
    });
    const unlistenWake = StudioEvents.onAccountWakeProgress((p) => {
      if (p) setAccountWakeProgress(p);
    });
    // 挂载时拉取一次当前筛查状态
    StudioApi.getClaudeScreeningProgress().then((p) => {
      if (p) setClaudeScreeningProgress(p);
    }).catch(() => {});
    StudioApi.getAccountWakeProgress().then((p) => {
      if (p) setAccountWakeProgress(p);
    }).catch(() => {});

    return () => {
      disposed = true;
      ++hostEmailSnapshotVersion.current;
      if (typeof unlistenServing === 'function') unlistenServing();
      if (typeof unlistenSessions === 'function') unlistenSessions();
      if (typeof unlistenHosts === 'function') unlistenHosts();
      if (typeof unlistenActiveEmails === 'function') unlistenActiveEmails();
      if (typeof unlistenScreening === 'function') unlistenScreening();
      if (typeof unlistenWake === 'function') unlistenWake();
    };
  }, []);

  // ── 统计计算 ──
  const claudeEligibleAccounts = useMemo(
    () => accounts.filter((acc) => isClaudeEligibleAccount(acc, quotas[acc.id])),
    [accounts, quotas]
  );
  const claudeCount = claudeEligibleAccounts.length;
  const geminiCount = accounts.length;
  const poolAccountCount = relayCandidateSelectionState(
    accounts, quotas, new Set(relayConfig.excluded_account_ids)
  ).selectedCount;

  const relayHostAccountIDs = useMemo(() => {
    const emailSet = new Set(
      Object.values(resolvedHostEmails)
        .map((email) => String(email || '').trim().toLowerCase())
        .filter(Boolean)
    );
    const ids = new Set(
      accounts
        .filter((acc) => emailSet.has(String(acc.profile?.email || '').trim().toLowerCase()))
        .map((acc) => acc.id)
    );
    if (ids.size > 0) return ids;
    return new Set(
      accounts
        .filter((acc) => acc.is_active && acc.status !== 'ERROR' && acc.status !== 'EXPIRED')
        .map((acc) => acc.id)
    );
  }, [accounts, resolvedHostEmails]);

  const relayDisableReason = useMemo(
    () => resolveRelayPoolDisableReason(accounts, quotas, excludedAccountSet, relayHostAccountIDs),
    [accounts, quotas, excludedAccountSet, relayHostAccountIDs]
  );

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

  const tierFilterOptions = useMemo<TierFilterOption[]>(() => {
    const options: TierFilterOption[] = [
      { value: 'ALL', label: t('accountsTierFilterAll'), count: targetScopeAccounts.length },
    ];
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
  }, [t, targetScopeAccounts.length, tierCounts]);

  // 当前筛选的分类归零时（如切到 Claude 标签页）自动回到全部，避免停在空列表。
  useEffect(() => {
    if (tierFilter !== 'ALL' && tierCounts[tierFilter] === 0) setTierFilter('ALL');
  }, [tierFilter, tierCounts]);

  // 当账号池中没有 Claude 账号时，自动回到 Gemini 模型族，对齐老逻辑
  useEffect(() => {
    if (claudeCount === 0 && modelTab !== 'GEMINI') {
      setModelTab('GEMINI');
    }
  }, [claudeCount, modelTab]);

  // 切换模型族 Tab 并联动默认排序（对齐老逻辑）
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
    [modelTab, sortMode]
  );

  const dashboardHostAccount = useMemo(
    () => accounts.find((account) => account.is_active) ?? accounts[0] ?? null,
    [accounts]
  );

  useEffect(() => {
    setRelayPreviewGroup(modelTabFamilyKey(modelTab));
  }, [modelTab]);

  useEffect(() => {
    if (!relayConfig.enabled || !dashboardHostAccount || configRevision === null) {
      setRelayPreview(null);
      return;
    }
    let cancelled = false;
    setRelayPreview(null);
    StudioApi.getTopRelayBackupAccounts(
      dashboardHostAccount.id,
      relayPreviewGroup
    )
      .then((accounts) => {
        if (!cancelled) setRelayPreview({ group: relayPreviewGroup, revision: configRevision, accounts });
      })
      .catch(() => {
        if (!cancelled) setRelayPreview(null);
      });
    return () => {
      cancelled = true;
    };
  }, [
    accounts,
    dashboardHostAccount?.id,
    relayPreviewGroup,
    configRevision,
    quotas,
    relayConfig.enabled,
    relayConfig.strategy,
    relayConfig.candidate_min_percent,
    relayConfig.excluded_account_ids,
  ]);

  // 所有可用标签与计数（合并全局自定义标签库与账号已绑定标签）
  const { allAvailableTags, tagCounts } = useMemo(() => {
    const counts: Record<string, number> = {};
    const set = new Set<string>();
    (customTags || []).forEach((tag) => {
      const trimmed = tag.trim();
      if (trimmed) {
        set.add(trimmed);
        counts[trimmed] = counts[trimmed] || 0;
      }
    });
    accounts.forEach((acc) => {
      (acc.tags || []).forEach((tag) => {
        const trimmed = tag.trim();
        if (trimmed) {
          set.add(trimmed);
          counts[trimmed] = (counts[trimmed] || 0) + 1;
        }
      });
    });
    return { allAvailableTags: Array.from(set).sort(), tagCounts: counts };
  }, [accounts, customTags]);

  // 保留的绑定只有匹配来源主号、服务账号、调度组与请求策略的在途请求才能激活。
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

  // 过滤与排序后的展示列表；与在途活跃请求解耦（活跃状态由卡片流光体现），避免选中/释放时卡片反复跳动。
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
    () => displayAccounts.filter((account) =>
      tierFilter === 'ALL' || resolveTierGroup(quotas[account.id], account.status) === tierFilter),
    [displayAccounts, tierFilter, quotas]
  );

  // 鼠标悬停在卡片网格上时，冻结一切自动重排与滞留退回，防止刚要点击卡片突然跑位；窗口失焦或列表清空自动复位。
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

  // ── 账号业务操作（刷新 / 删除 / 置顶 / 失效清理 / 导出 / 复制） ──
  const exportAccountCount = accounts.filter((account) => account.has_refresh_token === true).length;
  const {
    handleRefreshAllQuotas,
    handleRefreshSingleAccount,
    handleDeleteAccount,
    handleTogglePin,
    handleCleanInvalidAccounts,
    handleAccountExport,
    handleCopyToken,
    handleCopyEmail,
  } = useAccountActions({
    isPrivacyMode,
    exportMode,
    exportAccountCount,
    onRefresh,
  });

  const saveRelayConfig = async (
    next: AccountPoolRelayConfig,
    expectedRevision: number,
    successMessage = t('accountsRelayConfigSaved'),
  ): Promise<boolean> => {
    // 同页整份 relay 草稿只允许一个写入，防止快速操作用旧快照覆盖前一次保存。
    if (relaySavePending.current) return false;
    relaySavePending.current = true;
    setRelaySaving(true);
    try {
      await StudioApi.setRelayConfig(next, expectedRevision);
      await useModelStore.getState().fetchConfig();
      notify.success(successMessage);
      // 保存已经提交；刷新失败不能变成保存失败，也不应阻止弹窗关闭。
      void refreshServingState().catch((error) => {
        console.warn('[AccountsScreen] relay saved, refresh failed:', error);
      });
      return true;
    } finally {
      relaySavePending.current = false;
      setRelaySaving(false);
    }
  };

  const refreshRelayConfig = async () => {
    const config = await StudioApi.getConfig();
    useModelStore.getState().applyConfig(config);
    const latest = useModelStore.getState().config;
    if (!latest?.account_pool_relay_config || latest.config_revision == null) {
      throw new Error(t('accountsRelayConfigUnavailable'));
    }
    return { config: latest.account_pool_relay_config as AccountPoolRelayConfig, revision: latest.config_revision };
  };

  const handleQuickRelaySave = (next: AccountPoolRelayConfig, successMessage?: string) =>
    runConfigSave(
      () => {
        if (configRevision === null) throw new Error(t('accountsRelayConfigUnavailable'));
        return saveRelayConfig(next, configRevision, successMessage);
      },
      () => {},
      (error) => notify.error(t('accountsRelayConfigSaveFailed', { error: configSaveErrorMessage(error) })),
    );

  const handleSelectStrategy = (strategy: AccountPoolRelayStrategy) =>
    handleQuickRelaySave(
      { ...relayConfig, enabled: relayDisableReason !== null ? false : relayConfig.enabled, strategy },
      `${t('accountsPoolStrategyLabel' as never) || '调度策略已切换'}: ${accountPoolStrategyLabel(strategy, t, language)}`,
    );

  const openModelDispatchDialog = (focusAccountId: string | null = null) => {
    setRelayDialogDraft({
      modelDispatchEnabled: true,
      tab: 'accounts',
      focusAccountId,
    });
    setShowRelayConfigModal(true);
  };

  const handleToggleModelDispatch = (enabled: boolean) => {
    if (enabled && !hasModelDispatchRules(relayConfig)) {
      notify.info(t('accountsModelDispatchNeedsConfigToast'));
      openModelDispatchDialog(null);
      return Promise.resolve(false);
    }
    const strategyName = accountPoolStrategyLabel(relayConfig.strategy, t, language);
    const msg = enabled
      ? `${t('accountsPoolModelDispatchLabel')} · ${t('accountsPoolModelDispatchOnDesc', { strategy: strategyName })}`
      : `${t('accountsPoolModelDispatchLabel')} · ${t('accountsPoolModelDispatchOffDesc')}`;
    return handleQuickRelaySave(
      { ...relayConfig, enabled: relayDisableReason !== null ? false : relayConfig.enabled, model_dispatch_enabled: enabled },
      msg,
    );
  };

  const handleToggleRelayEnabled = (enabled: boolean) => {
    if (enabled && relayDisableReason !== null) return Promise.resolve(false);
    return handleQuickRelaySave({ ...relayConfig, enabled });
  };

  const handleUpdateCandidateMinPercent = (percent: number) =>
    handleQuickRelaySave(
      { ...relayConfig, enabled: relayDisableReason !== null ? false : relayConfig.enabled, candidate_min_percent: percent },
      `${t('accountsPoolThreshold' as never) || '换号阈值已更新为'} ${percent}%`,
    );

  const unimportedHostEmail = useMemo(() => {
    const activeEmails = Object.values(resolvedHostEmails).filter(Boolean);

    const accountEmails = new Set(
      accounts.map((a) => (a.profile?.email || '').trim().toLowerCase()).filter(Boolean)
    );

    for (const email of activeEmails) {
      if (!accountEmails.has(email)) {
        return email;
      }
    }
    return null;
  }, [resolvedHostEmails, accounts]);

  const handlersRef = useRef<AccountCardHandlers>({} as AccountCardHandlers);
  handlersRef.current = {
    onSetActive: (acc) => {
      setAccountToSwitch(acc);
      setShowSwitchModal(true);
    },
    onRefresh: handleRefreshSingleAccount,
    onCopyToken: handleCopyToken,
    onDelete: handleDeleteAccount,
    onTogglePin: handleTogglePin,
    onCopyEmail: handleCopyEmail,
    onConfigureProxy: (acc) => {
      setAccountForProxy(acc);
      setShowProxyModal(true);
    },
    onConfigureModelDispatch: (acc) => openModelDispatchDialog(acc.id),
    onWake: (accountId) => {
      setWakeAccountId(accountId);
      setShowWakeModal(true);
    },
    onManageTags: (acc) => {
      setAccountForTags(acc);
      setShowTagsModal(true);
    },
    onScreenClaude: (accountId) => {
      setClaudeScreeningAccountId(accountId);
      setShowClaudeScreeningModal(true);
    },
    onNavigateToSession: (sessionId) => onNavigateToSession?.(sessionId),
    onDebugAPI: (acc) => setDebugAccount({ id: acc.id, email: acc.profile?.email || acc.id }),
    onOpenAnomaly: (acc) => {
      setAccountForAnomaly(acc);
      setShowAnomalyModal(true);
    },
  };

  const stableHandlers = useMemo<AccountCardHandlers>(() => ({
    onSetActive: (acc) => handlersRef.current.onSetActive(acc),
    onRefresh: (id) => handlersRef.current.onRefresh(id),
    onCopyToken: (acc) => handlersRef.current.onCopyToken(acc),
    onDelete: (acc) => handlersRef.current.onDelete(acc),
    onTogglePin: (id) => handlersRef.current.onTogglePin(id),
    onCopyEmail: (acc) => handlersRef.current.onCopyEmail(acc),
    onConfigureProxy: (acc) => handlersRef.current.onConfigureProxy(acc),
    onConfigureModelDispatch: (acc) => handlersRef.current.onConfigureModelDispatch(acc),
    onWake: (id) => handlersRef.current.onWake(id),
    onManageTags: (acc) => handlersRef.current.onManageTags(acc),
    onScreenClaude: (id) => handlersRef.current.onScreenClaude(id),
    onNavigateToSession: (sid) => handlersRef.current.onNavigateToSession(sid),
    onDebugAPI: (acc) => handlersRef.current.onDebugAPI(acc),
    onOpenAnomaly: (acc) => handlersRef.current.onOpenAnomaly(acc),
  }), []);
  const hasNavigateToSession = Boolean(onNavigateToSession);

  return (
    <div className="flex flex-col h-full overflow-hidden bg-transparent select-none">
      {/* 顶部吸顶区域（Header + 一体化 TopBar）：绝对固定在顶部，支持拖拽与双击最大化，滚动时纹丝不动 */}
      <div className="shrink-0 px-8 pt-5 pb-2 space-y-3 z-20">
        {/* 1. 顶部 Header 行（1:1 对齐 CMP PageHeader，支持窗口拖动与双击最大化） */}
        <div
          className="flex flex-wrap items-center justify-between gap-3 app-region-drag cursor-default"
          data-app-region="drag"
          style={dragRegionStyle}
        >
          <div className="flex min-w-0 items-center gap-3">
            <h1
              className="shrink-0 text-2xl font-bold tracking-tight"
              style={{ color: 'var(--studio-text-accent, #075985)' }}
            >
              {s.navAccounts || '账号'}
            </h1>

            {/* 订阅层级筛选条（点击只看该层级，再点回到全部） */}
            <div className="min-w-0" style={noDragStyle}>
              <TierFilterChips
                options={tierFilterOptions}
                value={tierFilter}
                onChange={setTierFilter}
              />
            </div>
          </div>
        </div>


        {/* 2. 一体化合并顶栏卡片 (搜索 + 排序 + 调度池合并为单一卡片整体，1:1 对齐 CMP) */}
        <AccountsTopBar
          searchQuery={searchQuery}
          onSearchQueryChange={setSearchQuery}
          sortMode={sortMode}
          onSortModeChange={(mode) => {
            setSortMode(mode);
            setSortDirection(SORT_MODE_DEFAULT_DIRECTION[mode]);
          }}
          direction={sortDirection}
          onDirectionChange={setSortDirection}
          modelTab={modelTab}
          onAddAccountClick={() => setShowAddModal(true)}
          isRefreshingQuotas={isRefreshingAll}
          onRefreshAllQuotas={handleRefreshAllQuotas}
          quotaAutoRefreshEnabled={quotaAutoRefreshEnabled}
          quotaActiveIntervalSeconds={quotaActiveIntervalSeconds}
          quotaBackgroundIntervalSeconds={quotaBackgroundIntervalSeconds}
          onOpenQuotaRefreshConfigDialog={() => setShowQuotaRefreshModal(true)}
          isPrivacyMode={isPrivacyMode}
          onTogglePrivacyMode={togglePrivacyMode}
          isCompactMode={isCompactMode}
          onToggleCompactMode={toggleCompactMode}
          accounts={targetScopeAccounts}
          allAvailableTags={allAvailableTags}
          tagCounts={tagCounts}
          selectedTag={selectedTag}
          onSelectTag={setSelectedTag}
          onManageTags={() => setShowManageTagsModal(true)}
          onOpenModelDispatch={() => {
            if (!relaySavePending.current) openModelDispatchDialog(null);
          }}
          onOpenWakeDialog={() => {
            setWakeAccountId(null);
            setShowWakeModal(true);
          }}
          isWakeRunning={accountWakeProgress?.is_running ?? false}
          wakeFinishedCount={accountWakeProgress?.finished_count ?? 0}
          wakeTotalCount={accountWakeProgress?.total_count ?? 0}
          onOpenClaudeScreening={() => {
            setClaudeScreeningAccountId(null);
            setShowClaudeScreeningModal(true);
          }}
          isClaudeScreeningRunning={claudeScreeningProgress?.is_running ?? false}
          claudeScreeningFinishedCount={claudeScreeningProgress?.finished_count ?? 0}
          claudeScreeningTotalCount={claudeScreeningProgress?.total_count ?? 0}
          exportAccountCount={exportAccountCount}
          onCopyAllAccounts={() => setExportMode('copy')}
          onExportAccountsToFile={() => setExportMode('file')}
          onCleanInvalidAccounts={handleCleanInvalidAccounts}
          isDark={isDark}
          poolRelayContent={
            <fieldset disabled={relaySaving || showRelayConfigModal} aria-busy={relaySaving} className="m-0 min-w-0 border-0 p-0">
              <AccountPoolDashboard
                totalAccountCount={accounts.length}
                poolAccountCount={poolAccountCount}
                relayDisableReason={relayDisableReason}
                relayConfig={relayConfig}
                onToggleEnabled={handleToggleRelayEnabled}
                onToggleModelDispatch={handleToggleModelDispatch}
                onSelectStrategy={handleSelectStrategy}
                onUpdateCandidateMinPercent={handleUpdateCandidateMinPercent}
                onOpenSettings={() => {
                  if (!relaySavePending.current) {
                    setRelayDialogDraft(null);
                    setShowRelayConfigModal(true);
                  }
                }}
                modelTab={modelTab}
                onSelectModelTab={handleSelectModelTab}
                geminiCount={geminiCount}
                claudeCount={claudeCount}
                accounts={targetScopeAccounts}
                quotas={quotas}
                isDark={isDark}
              />
            </fieldset>
          }
        />
      </div>

      {/* 3. 独立内部滚动区域 (只滚动卡片列表，下滑时卡片穿入吸顶栏下方) */}
      <div className="flex-1 overflow-y-auto px-8 pb-8 pt-2 min-h-0">
        <div ref={transitionRef} className="w-full min-h-full">
        {unimportedHostEmail && (
          <div
            className="mb-3 flex items-center gap-2 rounded-lg border px-3.5 py-2 text-xs font-medium"
            style={{
              backgroundColor: 'color-mix(in srgb, var(--md-sys-color-primary, #0284C7) 8%, transparent)',
              borderColor: 'color-mix(in srgb, var(--md-sys-color-primary, #0284C7) 25%, transparent)',
              color: 'var(--studio-text-primary, #0F172A)',
            }}
          >
            <RefreshCw size={14} className="animate-spin shrink-0 text-[var(--md-sys-color-primary,#0284C7)]" />
            <span>{t('accountsHostUnimportedNotice', { email: unimportedHostEmail })}</span>
          </div>
        )}
        {visibleAccounts.length === 0 ? (
          <div className="flex flex-col items-center justify-center py-20 text-[var(--studio-text-muted)]">
            <p className="text-sm">
              {tierFilter === 'ALL' ? '没有匹配的账号' : t('accountsTierFilteredEmpty')}
            </p>
            <button
              type="button"
              onClick={() => {
                setSearchQuery('');
                setSelectedTag(null);
                setTierFilter('ALL');

              }}
              className="mt-3 text-xs text-[var(--studio-text-accent)] underline cursor-pointer"
            >
              {t('accountsTierClearFilters')}
            </button>
          </div>
        ) : (
          <div
            ref={gridContainerRef}
            onPointerEnter={() => setIsGridHovered(true)}
            onPointerLeave={() => setIsGridHovered(false)}
            className={
              isCompactMode
                ? "grid grid-cols-1 min-[540px]:grid-cols-2 min-[880px]:grid-cols-3 min-[1240px]:grid-cols-4 min-[1600px]:grid-cols-5 gap-3 pb-12"
                : "grid grid-cols-1 min-[640px]:grid-cols-2 min-[1000px]:grid-cols-3 min-[1480px]:grid-cols-4 gap-4 pb-12"
            }
          >
          {renderedAccounts.map((acc) => {
            const snap = quotas[acc.id] || null;
            const isSingleRefreshing = quotaRefreshStates[acc.id]?.isRefreshing ?? refreshingAccountIds.has(acc.id);
            const hostActivity = resolveAccountHostActivity(acc, resolvedHostEmails);

            const activity = accountActivity.get(acc.id);
            const isGeminiActive = activity?.gemini ?? false;
            const isArgonActive = activity?.argon ?? false;
            const isClaudeActive = activity?.claude ?? false;
            const isActivelyServing = modelTab === 'GEMINI' ? isGeminiActive || isArgonActive : isClaudeActive;
            const servingModelFamily = modelTab === 'GEMINI' && isArgonActive && !isGeminiActive ? 'gemini-argon' : targetFamily;
            const isInPool = isAccountPoolMember(acc, snap ?? undefined, excludedAccountSet);
            const quotaRefreshFailed = quotaRefreshFailures[acc.id] !== undefined &&
              (!snap || snap.fetchedAt <= quotaRefreshFailures[acc.id]);

            return (
              <AccountCardItem
                key={acc.id}
                acc={acc}
                snap={snap}
                isSingleRefreshing={isSingleRefreshing}
                quotaRefreshState={quotaRefreshStates[acc.id]}
                quotaRefreshFailed={quotaRefreshFailed}
                availabilityNowSeconds={availabilityNowSeconds}
                isPrivacyMode={isPrivacyMode}
                isIdeActive={hostActivity.isIdeActive}
                isAppCliActive={hostActivity.isAppCliActive}
                isAppActive={hostActivity.isAppActive}
                isSwitching={switchingAccountId === acc.id}
                switchFeedback={switchFeedbackByAccountId[acc.id] ?? null}
                relayByGroup={relayByGroupByAccountId.get(acc.id) ?? EMPTY_RELAY_BY_GROUP}
                rawAccountSessions={activity?.sessions ?? EMPTY_SESSIONS}
                isInPool={isInPool}
                isActivelyServing={isActivelyServing}
                servingModelFamily={servingModelFamily}
                isGeminiActive={isGeminiActive}
                isArgonActive={isArgonActive}
                isClaudeActive={isClaudeActive}
                preferredModels={preferredModelsByAccountId.get(acc.id) ?? EMPTY_PREFERRED_MODELS}
                isDebugMode={isDebugMode}
                modelTab={modelTab}
                isDark={isDark}
                isCompactMode={isCompactMode}
                hasNavigateToSession={hasNavigateToSession}
                handlers={stableHandlers}
                s={s}
              />
            );
          })}
        </div>
      )}
        </div>
      </div>

      {/* ── 5. 全量 8 大 Dialog 挂载（Suspense 懒加载包装，按需挂载） ── */}
      <React.Suspense fallback={null}>
        {exportMode && (
          <AccountExportDialog
            mode={exportMode}
            accountCount={exportAccountCount}
            onConfirm={handleAccountExport}
            onDismiss={() => setExportMode(null)}
          />
        )}
        {isDebugMode && debugAccount && accounts.some((acc) => acc.id === debugAccount.id) && (
          <AccountAPIDebugDialog
            key={debugAccount.id}
            accountId={debugAccount.id}
            accountEmail={isPrivacyMode ? maskEmail(debugAccount.email) : debugAccount.email}
            onDismiss={() => setDebugAccount(null)}
          />
        )}
        <AccountsDialogsHost
          showAddModal={showAddModal}
          setShowAddModal={setShowAddModal}
          onRefresh={onRefresh}
          showSwitchModal={showSwitchModal}
          setShowSwitchModal={setShowSwitchModal}
          accountToSwitch={accountToSwitch}
          setAccountToSwitch={setAccountToSwitch}
          switchingAccountId={switchingAccountId}
          setSwitchingAccountId={setSwitchingAccountId}
          beginSwitchFeedback={beginSwitchFeedback}
          finishSwitchFeedback={finishSwitchFeedback}
          refreshSwitchHosts={refreshSwitchHosts}
          refreshHostActiveEmails={refreshHostActiveEmails}
          refreshServingState={refreshServingState}
          showAnomalyModal={showAnomalyModal}
          setShowAnomalyModal={setShowAnomalyModal}
          accountForAnomaly={accountForAnomaly}
          setAccountForAnomaly={setAccountForAnomaly}
          handleRefreshSingleAccount={handleRefreshSingleAccount}
          showTagsModal={showTagsModal}
          setShowTagsModal={setShowTagsModal}
          accountForTags={accountForTags}
          setAccountForTags={setAccountForTags}
          allAvailableTags={allAvailableTags}
          tagCounts={tagCounts}
          showManageTagsModal={showManageTagsModal}
          setShowManageTagsModal={setShowManageTagsModal}
          selectedTag={selectedTag}
          setSelectedTag={setSelectedTag}
          showProxyModal={showProxyModal}
          setShowProxyModal={setShowProxyModal}
          accountForProxy={accountForProxy}
          setAccountForProxy={setAccountForProxy}
          showWakeModal={showWakeModal}
          setShowWakeModal={setShowWakeModal}
          wakeAccountId={wakeAccountId}
          setWakeAccountId={setWakeAccountId}
          showRelayConfigModal={showRelayConfigModal}
          setShowRelayConfigModal={(open) => {
            setShowRelayConfigModal(open);
            if (!open) setRelayDialogDraft(null);
          }}
          relayDialogDraft={relayDialogDraft}
          relayConfig={relayConfig}
          configRevision={configRevision}
          refreshRelayConfig={refreshRelayConfig}
          topRelayAccounts={topRelayAccounts}
          relayPreviewGroup={relayPreviewGroup}
          setRelayPreviewGroup={setRelayPreviewGroup}
          resolvedHostEmails={resolvedHostEmails}
          onSave={saveRelayConfig}
          saveRelayConfig={saveRelayConfig}
          showQuotaRefreshModal={showQuotaRefreshModal}
          setShowQuotaRefreshModal={setShowQuotaRefreshModal}
          quotaAutoRefreshEnabled={quotaAutoRefreshEnabled}
          quotaActiveIntervalSeconds={quotaActiveIntervalSeconds}
          quotaBackgroundIntervalSeconds={quotaBackgroundIntervalSeconds}
          showClaudeScreeningModal={showClaudeScreeningModal}
          setShowClaudeScreeningModal={setShowClaudeScreeningModal}
          claudeScreeningAccountId={claudeScreeningAccountId}
          setClaudeScreeningAccountId={setClaudeScreeningAccountId}
          targetScopeAccounts={targetScopeAccounts}
          accounts={accounts}
          isPrivacyMode={isPrivacyMode}
          isDark={isDark}
          quotas={quotas}
          hosts={hosts}
        />
      </React.Suspense>
    </div>
  );
};
