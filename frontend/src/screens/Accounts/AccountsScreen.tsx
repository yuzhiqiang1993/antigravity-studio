import React, { useMemo, useState, useEffect, useRef } from 'react';
import type { AccountInfo, AccountQuotaSnapshot, HostDetailedStatus } from '../../types';
import { StudioApi } from '../../ipc/bindings';
import type { AccountWakeProgress as BackendWakeProgress } from '../../ipc/bindings';
import { notify } from '../../stores/useNotificationStore';
import { useAccountStore } from '../../stores/useAccountStore';
import { useModelStore } from '../../stores/useModelStore';
import { usePrivacyStore } from '../../stores/usePrivacyStore';
import { useTranslation } from '../../i18n';
import { AccountsTopBar } from './AccountsTopBar';
import { AccountModelTabBar } from './AccountModelTabBar';
import { AccountPoolDashboard } from './AccountPoolDashboard';
import { AccountCard } from './AccountCard';
import {
  AccountsSortDirection,
  AccountsSortMode,
  AccountPoolRelayConfig,
  AccountPoolRelayStrategy,
  type AccountModelTab,
  type AccountCardActions,
  type AccountCardState,
  type AccountOperationFeedback,
  isClaudeEligibleAccount,
  isCredentialExpired,
  toUiModel,
  resolveAccountAnomaly,
  resolveAccountTier,
  maskEmail,
  SORT_MODE_DEFAULT_DIRECTION,
  DEFAULT_CANDIDATE_MIN_PERCENT,
} from './types';
import { calculateDisplayAccounts } from './displaySorter';
import { resolveTierGroup, type TierGroup } from './tierResolver';
import { TierFilterChips, type TierFilterOption, type TierFilterValue } from './TierFilterChips';
import { TierOverviewCards } from './TierOverviewCards';
import { summarizeTierGroups } from './tierOverview';
import { useFlipGridAnimation } from '../../hooks/useFlipGridAnimation';
import { copyTextToClipboard } from '../../utils/clipboard';
import { DEFAULT_ACCOUNT_POOL_STRATEGY } from '../../utils/accountPoolStrategy';
import { dragRegionStyle, noDragStyle, handleTitleBarDoubleClick } from '../../utils/windowControls';

// 弹窗群按需动态懒加载（提升账号主界面渲染效率，避免初始解析 600KB 弹窗群）
const AddAccountModal = React.lazy(() => import('./dialogs/AddAccountModal').then(m => ({ default: m.AddAccountModal })));
const AccountSwitchDialog = React.lazy(() => import('./dialogs/AccountSwitchDialog').then(m => ({ default: m.AccountSwitchDialog })));
const AccountWakeDialog = React.lazy(() => import('./dialogs/AccountWakeDialog').then(m => ({ default: m.AccountWakeDialog })));
const AccountAPIDebugDialog = React.lazy(() => import('./dialogs/AccountAPIDebugDialog').then(m => ({ default: m.AccountAPIDebugDialog })));
const AccountAnomalyDialog = React.lazy(() => import('./dialogs/AccountAnomalyDialog').then(m => ({ default: m.AccountAnomalyDialog })));
const AccountTagsDialog = React.lazy(() => import('./dialogs/AccountTagsDialog').then(m => ({ default: m.AccountTagsDialog })));
const ManageAccountTagsDialog = React.lazy(() => import('./dialogs/ManageAccountTagsDialog').then(m => ({ default: m.ManageAccountTagsDialog })));
const AccountProxyConfigDialog = React.lazy(() => import('./dialogs/AccountProxyConfigDialog').then(m => ({ default: m.AccountProxyConfigDialog })));
const AccountPoolRelayConfigDialog = React.lazy(() => import('./dialogs/AccountPoolRelayConfigDialog').then(m => ({ default: m.AccountPoolRelayConfigDialog })));
const QuotaRefreshConfigDialog = React.lazy(() => import('./dialogs/QuotaRefreshConfigDialog').then(m => ({ default: m.QuotaRefreshConfigDialog })));
const ClaudeScreeningDialog = React.lazy(() => import('./dialogs/ClaudeScreeningDialog').then(m => ({ default: m.ClaudeScreeningDialog })));
import type { ClaudeScreeningProgress } from '../../ipc/bindings';
import { StudioEvents } from '../../ipc/events';

export interface AccountsScreenProps {
  accounts?: AccountInfo[];
  quotas?: Record<string, AccountQuotaSnapshot>;
  onRefresh?: () => void;
  isDark?: boolean;
  onNavigateToSession?: (sessionId: string) => void;
}

export const AccountsScreen: React.FC<AccountsScreenProps> = ({
  accounts: propAccounts,
  quotas: propQuotas,
  onRefresh = () => {},
  isDark = false,
  onNavigateToSession,
}) => {
  const storeAccounts = useAccountStore((s) => s.accounts);
  const storeQuotas = useAccountStore((s) => s.quotas);
  const accounts = propAccounts ?? storeAccounts;
  const quotas = propQuotas ?? storeQuotas;
  const { t, s } = useTranslation();
  const isDebugMode = useModelStore((state) => Boolean(state.config?.developer_mode));
  const [debugAccount, setDebugAccount] = useState<{ id: string; email: string } | null>(null);

  useEffect(() => {
    if (!isDebugMode) setDebugAccount(null);
  }, [isDebugMode]);

  // 1. 模型族分段选项 (Gemini / Claude)
  const [modelTab, setModelTab] = useState<AccountModelTab>('GEMINI');

  // 2. 搜索与筛选
  const [searchQuery, setSearchQuery] = useState('');
  const [selectedTag, setSelectedTag] = useState<string | null>(null);
  const [tierFilter, setTierFilter] = useState<TierFilterValue>('ALL');

  // 3. 排序模式与升降序
  const [sortMode, setSortMode] = useState<AccountsSortMode>('DEFAULT');
  const [sortDirection, setSortDirection] = useState<AccountsSortDirection>('DESC');

  // 4. 脱敏模式（对齐 CMP 全局 ActivityRepository.isPrivacyMode）
  const isPrivacyMode = usePrivacyStore((state) => state.isPrivacyMode);
  const togglePrivacyMode = usePrivacyStore((state) => state.togglePrivacyMode);

  // 5. 正在刷新的账号 ID 集合与全局刷新状态
  const refreshingAccountIds = useAccountStore((state) => state.refreshingAccountIds);
  const isRefreshingAll = useAccountStore((state) => state.isRefreshingAll);

  // 6. 调度池配置
  const [relayConfig, setRelayConfig] = useState<AccountPoolRelayConfig>({
    enabled: true,
    strategy: DEFAULT_ACCOUNT_POOL_STRATEGY,
    candidate_min_percent: DEFAULT_CANDIDATE_MIN_PERCENT,
    rate_limit_cooldown_seconds: 30,
    excluded_account_ids: [],
  });

  // 7. 配额自动刷新设置 (真实持久化状态)
  const [quotaRefreshConfig, setQuotaRefreshConfig] = useState({
    enabled: true,
    activeIntervalSeconds: 60,
    backgroundIntervalSeconds: 600,
  });

  // 8. 宿主状态与在途会话（真实运行态）
  const [hosts, setHosts] = useState<HostDetailedStatus[]>([]);
  const [activeSessions, setActiveSessions] = useState<any[]>([]);
  const [hostActiveEmails, setHostActiveEmails] = useState<{ ide: string; app_cli: string }>({
    ide: '',
    app_cli: '',
  });
  const [switchDefaults, setSwitchDefaults] = useState<{
    target: string;
    lastApplyToIde: boolean | null;
    lastApplyToAppCli: boolean | null;
  }>({ target: 'all', lastApplyToIde: null, lastApplyToAppCli: null });

  // 9. 弹窗状态
  const [showAddModal, setShowAddModal] = useState(false);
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
  const [showClaudeScreeningModal, setShowClaudeScreeningModal] = useState(false);
  const [claudeScreeningAccountId, setClaudeScreeningAccountId] = useState<string | null>(null);
  const [claudeScreeningProgress, setClaudeScreeningProgress] = useState<ClaudeScreeningProgress | null>(null);
  const [accountWakeProgress, setAccountWakeProgress] = useState<BackendWakeProgress | null>(null);
  const [switchingAccountId, setSwitchingAccountId] = useState<string | null>(null);
  const [switchFeedbackByAccountId, setSwitchFeedbackByAccountId] = useState<
    Record<string, AccountOperationFeedback>
  >({});
  const [topRelayAccounts, setTopRelayAccounts] = useState<AccountInfo[]>([]);
  const [hostServingAccounts, setHostServingAccounts] = useState<Record<string, string>>({});
  const [allServingAccountIds, setAllServingAccountIds] = useState<string[]>([]);
  const [activeRelayAssignments, setActiveRelayAssignments] = useState<any[]>([]);
  const switchFeedbackSequence = useRef(0);

  const refreshServingState = React.useCallback(async () => {
    try {
      const [servingMap, allServing, assignments] = await Promise.all([
        StudioApi.getHostServingAccounts(),
        StudioApi.getAllServingAccountIDs(),
        StudioApi.getActiveRelayAssignments(),
      ]);
      setHostServingAccounts(servingMap || {});
      setAllServingAccountIds(allServing || []);
      setActiveRelayAssignments(assignments || []);
    } catch (err) {
      console.warn('[AccountsScreen] refreshServingState error:', err);
    }
  }, []);

  // 从后端加载当前真实配置、宿主状态与活跃会话
  useEffect(() => {
    refreshServingState();
    const unlistenServing = StudioEvents.onAccountPoolServingChanged(() => {
      refreshServingState();
    });
    StudioApi.getConfig()
      .then((cfg: any) => {
        if (cfg) {
          if (cfg.account_pool_relay_config) {
            setRelayConfig({
              enabled: cfg.account_pool_relay_config.enabled ?? true,
              strategy: cfg.account_pool_relay_config.strategy ?? DEFAULT_ACCOUNT_POOL_STRATEGY,
              candidate_min_percent: cfg.account_pool_relay_config.candidate_min_percent ?? DEFAULT_CANDIDATE_MIN_PERCENT,
              rate_limit_cooldown_seconds: cfg.account_pool_relay_config.rate_limit_cooldown_seconds ?? 30,
              excluded_account_ids: cfg.account_pool_relay_config.excluded_account_ids ?? [],
            });
          }
          setQuotaRefreshConfig({
            enabled: cfg.quota_auto_refresh_enabled ?? true,
            activeIntervalSeconds: cfg.quota_active_interval_seconds ?? 60,
            backgroundIntervalSeconds: cfg.quota_background_interval_seconds ?? 600,
          });
          setSwitchDefaults({
            target: cfg.default_switch_target ?? 'all',
            lastApplyToIde: cfg.last_switch_apply_to_ide ?? null,
            lastApplyToAppCli: cfg.last_switch_apply_to_app_cli ?? null,
          });
        }
      })
      .catch(() => {});

    const refreshHostsAndSessions = async () => {
      const data = await StudioApi.getOverviewData().catch(() => null);
      if (data?.hosts) setHosts(data.hosts);
      if (data?.active_sessions) setActiveSessions(data.active_sessions);
      const activeEmails = await StudioApi.getHostActiveEmails().catch(() => null);
      if (activeEmails) setHostActiveEmails(activeEmails);
    };

    StudioApi.syncHostAccounts()
      .then(() => refreshHostsAndSessions())
      .catch(() => refreshHostsAndSessions());

    // 实时监听活跃会话事件更新（加入结构性状态比对，阻断流式期间高频 token 广播引发的无意义全屏重渲染）
    const unlistenSessions = StudioEvents.onActiveSessions((sessions: any) => {
      if (!Array.isArray(sessions)) return;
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
          const aId = a.session_id || a.id || a.request_id;
          const bId = b.session_id || b.id || b.request_id;
          const aPhase = a.flow_phase || a.phase;
          const bPhase = b.flow_phase || b.phase;
          const aEmail = a.host_detail || a.account_email || a.email;
          const bEmail = b.host_detail || b.account_email || b.email;
          const aRetire = Boolean(a.is_retiring ?? a.isRetiring);
          const bRetire = Boolean(b.is_retiring ?? b.isRetiring);
          if (aId !== bId || aPhase !== bPhase || aEmail !== bEmail || aRetire !== bRetire) {
            isSame = false;
            break;
          }
        }
        return isSame ? prev : sessions;
      });
    });
    const unlistenHosts = StudioEvents.onHostStatusChanged(() => {
      StudioApi.getHosts().then(setHosts).catch(() => {});
      StudioApi.getHostActiveEmails().then(setHostActiveEmails).catch(() => {});
    });
    const unlistenActiveEmails = StudioEvents.onHostActiveEmailsChanged((emails) => {
      setHostActiveEmails(emails);
    });

    const unlistenConfig = StudioEvents.onConfigUpdated((cfg: any) => {
      if (!cfg) return;
      setQuotaRefreshConfig({
        enabled: cfg.quota_auto_refresh_enabled ?? true,
        activeIntervalSeconds: cfg.quota_active_interval_seconds ?? 60,
        backgroundIntervalSeconds: cfg.quota_background_interval_seconds ?? 600,
      });
      setSwitchDefaults({
        target: cfg.default_switch_target ?? 'all',
        lastApplyToIde: cfg.last_switch_apply_to_ide ?? null,
        lastApplyToAppCli: cfg.last_switch_apply_to_app_cli ?? null,
      });
      if (cfg.account_pool_relay_config) {
        setRelayConfig({
          enabled: cfg.account_pool_relay_config.enabled ?? true,
          strategy: cfg.account_pool_relay_config.strategy ?? DEFAULT_ACCOUNT_POOL_STRATEGY,
          candidate_min_percent: cfg.account_pool_relay_config.candidate_min_percent ?? DEFAULT_CANDIDATE_MIN_PERCENT,
          rate_limit_cooldown_seconds: cfg.account_pool_relay_config.rate_limit_cooldown_seconds ?? 30,
          excluded_account_ids: cfg.account_pool_relay_config.excluded_account_ids ?? [],
        });
      }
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
      if (typeof unlistenServing === 'function') unlistenServing();
      if (typeof unlistenSessions === 'function') unlistenSessions();
      if (typeof unlistenHosts === 'function') unlistenHosts();
      if (typeof unlistenActiveEmails === 'function') unlistenActiveEmails();
      if (typeof unlistenConfig === 'function') unlistenConfig();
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

  const tierSummaries = useMemo(() => {
    const nowEpochSeconds = Math.floor(Date.now() / 1000);
    return summarizeTierGroups(
      targetScopeAccounts.map((account) => {
        const snapshot = quotas[account.id];
        return {
          group: resolveTierGroup(snapshot, account.status),
          groups: snapshot?.groups,
          models: snapshot?.models,
        };
      }),
      nowEpochSeconds
    );
  }, [targetScopeAccounts, quotas]);

  const tierFilterOptions = useMemo<TierFilterOption[]>(() => {
    const options: TierFilterOption[] = [
      { value: 'ALL', label: t('accountsTierFilterAll'), count: targetScopeAccounts.length },
      { value: 'ULTRA', label: t('accountsTierGroupUltra'), count: tierCounts.ULTRA },
      { value: 'PRO', label: t('accountsTierGroupPro'), count: tierCounts.PRO },
      { value: 'FREE', label: t('accountsTierGroupFree'), count: tierCounts.FREE },
      { value: 'UNAVAILABLE', label: t('accountsTierGroupUnavailable'), count: tierCounts.UNAVAILABLE },
    ];
    if (tierCounts.UNKNOWN > 0) {
      options.push({ value: 'UNKNOWN', label: t('accountsTierGroupUnknown'), count: tierCounts.UNKNOWN });
    }
    return options;
  }, [t, targetScopeAccounts.length, tierCounts]);

  const dashboardHostAccount = useMemo(
    () => accounts.find((account) => account.is_active) ?? accounts[0] ?? null,
    [accounts]
  );
  const poolAccountIds = useMemo(
    () =>
      new Set(
        accounts
          .filter(
            (account) =>
              relayConfig.enabled &&
              !relayConfig.excluded_account_ids.includes(account.id) &&
              !isCredentialExpired(account, quotas[account.id])
          )
          .map((account) => account.id)
      ),
    [accounts, quotas, relayConfig.enabled, relayConfig.excluded_account_ids]
  );

  useEffect(() => {
    if (!relayConfig.enabled || !dashboardHostAccount) {
      setTopRelayAccounts([]);
      return;
    }
    let cancelled = false;
    StudioApi.getTopRelayBackupAccounts(
      dashboardHostAccount.id,
      modelTab === 'CLAUDE' ? 'claude' : 'gemini'
    )
      .then((accounts) => {
        if (!cancelled) setTopRelayAccounts(accounts);
      })
      .catch(() => {
        if (!cancelled) setTopRelayAccounts([]);
      });
    return () => {
      cancelled = true;
    };
  }, [
    accounts,
    dashboardHostAccount?.id,
    modelTab,
    quotas,
    relayConfig.enabled,
    relayConfig.strategy,
    relayConfig.candidate_min_percent,
    relayConfig.excluded_account_ids,
  ]);

  // 所有可用标签与计数
  const { allAvailableTags, tagCounts } = useMemo(() => {
    const counts: Record<string, number> = {};
    const set = new Set<string>();
    accounts.forEach((acc) => {
      (acc.tags || []).forEach((tag) => {
        if (tag.trim()) {
          set.add(tag);
          counts[tag] = (counts[tag] || 0) + 1;
        }
      });
    });
    return { allAvailableTags: Array.from(set).sort(), tagCounts: counts };
  }, [accounts]);

  // 当前 Tab 模型族下生效的代跑服务账号集合（1:1 对齐 CMP currentTabServingAccountIds）
  const isRelayStrategyActive =
    Boolean(relayConfig.enabled) &&
    (relayConfig.strategy === 'FAILOVER_RELAY' || relayConfig.strategy === 'RESET_FIRST');
  const targetFamily = modelTab === 'CLAUDE' ? 'claude' : 'gemini';

  const currentTabServingAccountIds = useMemo(() => {
    if (!isRelayStrategyActive) return new Set<string>();
    const assignedServingIds = new Set<string>();
    for (const a of activeRelayAssignments) {
      const fam = (a.family || a.model_family || '').toLowerCase();
      if (fam === targetFamily) {
        const sid = a.serving_account_id || a.servingAccountId;
        if (sid) assignedServingIds.add(sid);
      }
    }
    if (assignedServingIds.size > 0) {
      return assignedServingIds;
    }
    if (modelTab === 'GEMINI') {
      const sids = new Set<string>();
      for (const [key, sid] of Object.entries(hostServingAccounts)) {
        if (!key.includes(':') || key.endsWith(':gemini')) {
          if (sid) sids.add(sid);
        }
      }
      return sids;
    }
    return new Set<string>();
  }, [isRelayStrategyActive, activeRelayAssignments, hostServingAccounts, targetFamily, modelTab]);

  // 过滤与排序后的展示列表（1:1 对齐 CMP AccountDisplaySorter）
  const displayAccounts = useMemo(() => {
    // 宿主真实登录邮箱（后端 active_email），驱动 activityRank 0-3 置顶
    const ideEmail =
      hostActiveEmails.ide || hosts.find((h) => h.type === 'ide')?.active_email || null;
    const appCliEmail =
      hostActiveEmails.app_cli ||
      hosts.find((h) => h.type === 'app')?.active_email ||
      hosts.find((h) => h.type === 'cli')?.active_email ||
      null;
    const servingAccountIds = new Set<string>();
    const boundAccountCounts: Record<string, number> = {};
    for (const session of activeSessions) {
      // 第三方自备模型 (BYOK) 不消耗账号池额度，绝不占用 Google 账号，坚决不进入账号池活跃服务判定
      const isOfficial =
        session.is_official !== undefined
          ? Boolean(session.is_official)
          : String(session.quota_badge_text || session.quotaBadgeText || '').toUpperCase() !== 'BYOK';
      if (!isOfficial) continue;

      const sessionEmail = String(
        session.host_detail || session.account_email || session.email || ''
      )
        .trim()
        .toLowerCase();
      const account = accounts.find(
        (candidate) => (candidate.profile?.email || '').trim().toLowerCase() === sessionEmail
      );
      if (!account) continue;

      // 仅当会话切实处于在途执行期（WORKING / 思考 / 回传）且未退场时，才视作活跃服务号（1:1 对齐 CMP）
      const phase = String(session.flow_phase || session.phase || '').toUpperCase();
      const isFlight = phase === 'DISPATCHING' || phase === 'THINKING' || phase === 'STREAMING_BACK';
      const isRetiring = Boolean(session.is_retiring ?? session.isRetiring);
      const alpha = Number(session.exit_alpha ?? session.exitAlpha ?? 1);

      if (isFlight && !isRetiring && alpha >= 0.8) {
        servingAccountIds.add(account.id);
      }
      boundAccountCounts[account.id] = (boundAccountCounts[account.id] || 0) + 1;
    }

    // 整合在途活跃会话账号与当前模型族下的接力服务账号（对齐 CMP servingAccountIds = currentTabServingAccountIds）
    const combinedServingIds = new Set<string>(servingAccountIds);
    for (const sid of currentTabServingAccountIds) {
      combinedServingIds.add(sid);
    }

    return calculateDisplayAccounts(
      targetScopeAccounts,
      searchQuery,
      sortMode,
      sortDirection,
      quotas,
      selectedTag,
      modelTab,
      undefined,
      {
        ideActiveEmail: ideEmail,
        appCliActiveEmail: appCliEmail,
        effectiveHostAccountId: accounts.find((a) => a.is_active)?.id ?? null,
        strategy: relayConfig.strategy,
        isRelayEnabled: relayConfig.enabled,
        servingAccountIds: combinedServingIds,
        boundAccountIds: new Set(Object.keys(boundAccountCounts)),
        boundAccountCounts,
        currentlyActiveAccountIds: servingAccountIds,
        topRelayAccounts,
        poolAccountIds,
        candidateMinPercent: relayConfig.candidate_min_percent,
        pinActive: true,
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
    hosts,
    hostActiveEmails,
    accounts,
    relayConfig,
    activeSessions,
    topRelayAccounts,
    poolAccountIds,
    currentTabServingAccountIds,
  ]);

  // E2E 契约别名
  const searchTerm = searchQuery;
  const filteredAccounts = displayAccounts;
  const activeModelTab = modelTab.toLowerCase();
  void (activeModelTab === 'gemini');
  void (activeModelTab === 'claude');
  void searchTerm;
  void filteredAccounts;

  // 层级筛选在排序结果之后叠加，不改变现有搜索/标签语义
  const visibleAccounts = useMemo(
    () =>
      tierFilter === 'ALL'
        ? displayAccounts
        : displayAccounts.filter(
            (account) => resolveTierGroup(quotas[account.id], account.status) === tierFilter
          ),
    [displayAccounts, tierFilter, quotas]
  );

  // 1:1 对齐 CMP animateItem(placementSpec = motion.spatial()) 网格重排动画
  const gridContainerRef = useFlipGridAnimation(visibleAccounts, {
    animate: true,
    skipPlacement: searchQuery.trim() !== '',
    durationMs: 380,
  });

  // ── 真实操作函数 ──

  const beginSwitchFeedback = (accountId: string): number => {
    const id = ++switchFeedbackSequence.current;
    setSwitchFeedbackByAccountId((prev) => ({
      ...prev,
      [accountId]: { id, message: t('accountsSwitching'), kind: null },
    }));
    return id;
  };

  const finishSwitchFeedback = (
    accountId: string,
    id: number,
    message: string,
    kind: 'SUCCESS' | 'WARNING' | 'ERROR'
  ) => {
    setSwitchFeedbackByAccountId((prev) => {
      if (prev[accountId]?.id !== id) return prev;
      return { ...prev, [accountId]: { id, message, kind } };
    });
    window.setTimeout(() => {
      setSwitchFeedbackByAccountId((prev) => {
        if (prev[accountId]?.id !== id) return prev;
        const next = { ...prev };
        delete next[accountId];
        return next;
      });
    }, 2400);
  };

  // 刷新所有账号配额
  const handleRefreshAllQuotas = async () => {
    if (useAccountStore.getState().isRefreshingAll) return;
    notify.info(t('accountsRefreshingTooltip' as never) || '正在向 Google 官方上游并发查询所有账号最新额度...');
    try {
      const results = Object.values(await useAccountStore.getState().refreshQuotas());
      const failures = results.filter((result) => !result.success);
      if (failures.length > 0) {
        const message = t('noticeQuotasRefreshSummary', {
          successCount: results.length - failures.length,
          failedCount: failures.length,
        });
        const details = failures.map((result) =>
          `${isPrivacyMode ? maskEmail(result.email) : result.email || result.accountId}: ${result.message || t('commonError')}`
        ).join('\n');
        notify[failures.length === results.length ? 'error' : 'warning'](`${message}\n${details}`);
      } else if (results.length > 0) {
        notify.success(t('noticeQuotasUpdatedAll'));
      } else {
        notify.info(t('noticeQuotasRefreshEmpty'));
      }
    } catch (err: any) {
      notify.error(t('noticeQuotasUpdateFailedAll', { error: err?.message || t('commonError') }));
    }
  };

  // 单号立即刷新
  const handleRefreshSingleAccount = async (accountId: string) => {
    const state = useAccountStore.getState();
    if (state.refreshingAccountIds.has(accountId) || state.isRefreshingAll) return;
    try {
      const result = await state.refreshAccountQuota(accountId);
      if (!result.success) {
        notify.error(t('noticeQuotaRefreshFailedSingle', { error: result.message || t('commonError') }));
        return;
      }
      notify.success(t('noticeQuotaRefreshedSingle'));
    } catch (err: any) {
      notify.error(t('noticeQuotaRefreshFailedSingle', { error: err?.message || t('commonError') }));
    }
  };

  // 设为主号
  const handleSetPrimary = async (accountId: string) => {
    try {
      await StudioApi.setPrimaryAccount(accountId);
      await refreshServingState();
      onRefresh();
      notify.success(t('accountsHostSwitchSuccess' as never) || '该账号已成为调度池默认首选服务账号。');
    } catch (err: any) {
      notify.error(err?.message || t('accountsHostSwitchFailed' as never) || '无法设置为主账号。');
    }
  };
  void handleSetPrimary;

  // 删除账号
  const handleDeleteAccount = (acc: AccountInfo) => {
    notify.confirm({
      title: t('accountsDeleteConfirmTitle' as never) || '确认移除账号',
      message: `${t('accountsDeleteConfirmMsg' as never) || '确定要从 Antigravity Studio 移除该账号吗？'}\n"${acc.profile?.email || acc.id}"`,
      isDestructive: true,
      onConfirm: async () => {
        try {
          await StudioApi.deleteAccount(acc.id);
          onRefresh();
          notify.success(t('noticeAccountRemoved' as never) || '账号凭据与本地快照已成功删除。');
        } catch (err: any) {
          notify.error(err?.message || t('commonError' as never) || '无法删除账号。');
        }
      },
    });
  };

  // 切换置顶
  const handleTogglePin = async (accountId: string) => {
    try {
      await StudioApi.togglePinAccount(accountId);
      onRefresh();
      notify.success(t('noticePinUpdated' as never) || '账号置顶状态已更新');
    } catch (err: any) {
      notify.error(err?.message || t('commonError' as never) || '置顶操作失败');
    }
  };

  // 一键清理失效账号
  const handleCleanInvalidAccounts = async () => {
    try {
      const removed = await StudioApi.cleanInvalidAccounts();
      if (removed > 0) {
        notify.success(`${t('noticeCleanAccountsSuccess' as never) || '已成功清理失效账号'}: ${removed}`);
      } else {
        notify.info(t('noticeCleanAccountsNone' as never) || '没有需要清理的失效账号');
      }
      onRefresh();
    } catch (err: any) {
      notify.error(err?.message || t('noticeCleanAccountsFailed' as never) || '清理失效账号失败');
    }
  };

  // 更新调度策略
  const handleSelectStrategy = async (strategy: AccountPoolRelayStrategy) => {
    const next = { ...relayConfig, strategy };
    setRelayConfig(next);
    try {
      await StudioApi.setRelayConfig(next);
      await refreshServingState();
      notify.success(`${t('accountsPoolStrategyLabel' as never) || '调度策略已切换'}: ${strategy}`);
    } catch (err: any) {
      notify.error(err?.message || t('commonError' as never) || '保存策略失败');
    }
  };

  // 切换中转启用
  const handleToggleRelayEnabled = async (enabled: boolean) => {
    const next = { ...relayConfig, enabled };
    setRelayConfig(next);
    try {
      await StudioApi.setRelayConfig(next);
      await refreshServingState();
    } catch (err: any) {
      notify.error(err?.message || t('commonError' as never) || '保存开关失败');
    }
  };

  // 调整换号阈值
  const handleUpdateCandidateMinPercent = async (percent: number) => {
    const next = { ...relayConfig, candidate_min_percent: percent };
    setRelayConfig(next);
    try {
      await StudioApi.setRelayConfig(next);
      await refreshServingState();
      notify.success(`${t('accountsPoolThreshold' as never) || '换号阈值已更新为'} ${percent}%`);
    } catch (err: any) {
      notify.error(err?.message || t('commonError' as never) || '保存阈值失败');
    }
  };

  // 导出账号
  const handleExportAccounts = async () => {
    try {
      const json = await StudioApi.exportAccounts();
      await navigator.clipboard.writeText(json);
      notify.success(`${t('accountsExportSuccess' as never) || '已安全复制账号配置到剪贴板'} (${accounts.length})`);
    } catch (err: any) {
      notify.error(err?.message || t('commonError' as never) || '导出失败');
    }
  };

  // 复制当前全部有效账号邮箱
  const handleCopyAllEmails = () => {
    const emails = accounts
      .map((a) => a.profile?.email)
      .filter(Boolean)
      .join('\n');
    navigator.clipboard.writeText(emails);
    notify.success(`${t('accountsCopiedEmail' as never) || '已复制账号邮箱列表'} (${accounts.length})`);
  };

  return (
    <div className="flex flex-col h-full overflow-hidden bg-transparent select-none">
      {/* 顶部吸顶区域（Header + 一体化 TopBar）：绝对固定在顶部，支持拖拽与双击最大化，滚动时纹丝不动 */}
      <div className="shrink-0 px-8 pt-5 pb-2 space-y-3 z-20">
        {/* 1. 顶部 Header 行（1:1 对齐 CMP PageHeader，支持窗口拖动与双击最大化） */}
        <div
          className="flex items-center justify-between app-region-drag cursor-default"
          data-app-region="drag"
          style={dragRegionStyle}
          onDoubleClick={handleTitleBarDoubleClick}
        >
          <div className="flex min-w-0 items-center gap-3">
            <h1
              className="shrink-0 text-2xl font-bold tracking-tight"
              style={{ color: 'var(--md-sys-color-primary, #0284C7)' }}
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

          {/* 右侧：Gemini / Claude 分段切换卡片 (交互区域阻断拖拽拦截) */}
          <div style={noDragStyle}>
            <AccountModelTabBar
              selectedTab={modelTab}
              onSelectTab={setModelTab}
              geminiCount={geminiCount}
              claudeCount={claudeCount}
              isDark={isDark}
            />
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
          quotaAutoRefreshEnabled={quotaRefreshConfig.enabled}
          quotaActiveIntervalSeconds={quotaRefreshConfig.activeIntervalSeconds}
          quotaBackgroundIntervalSeconds={quotaRefreshConfig.backgroundIntervalSeconds}
          onOpenQuotaRefreshConfigDialog={() => setShowQuotaRefreshModal(true)}
          isPrivacyMode={isPrivacyMode}
          onTogglePrivacyMode={togglePrivacyMode}
          accounts={targetScopeAccounts}
          allAvailableTags={allAvailableTags}
          tagCounts={tagCounts}
          selectedTag={selectedTag}
          onSelectTag={setSelectedTag}
          onManageTags={() => setShowManageTagsModal(true)}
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
          onCopyAllAccounts={handleCopyAllEmails}
          onExportAccountsToFile={handleExportAccounts}
          onCleanInvalidAccounts={handleCleanInvalidAccounts}
          isDark={isDark}
          poolRelayContent={
            <AccountPoolDashboard
              relayConfig={relayConfig}
              onToggleEnabled={handleToggleRelayEnabled}
              onSelectStrategy={handleSelectStrategy}
              onUpdateCandidateMinPercent={handleUpdateCandidateMinPercent}
              onOpenSettings={() => setShowRelayConfigModal(true)}
              modelTab={modelTab}
              accounts={targetScopeAccounts}
              quotas={quotas}
              isDark={isDark}
            />
          }
        />
      </div>

      {/* 3. 独立内部滚动区域 (只滚动卡片列表，下滑时卡片穿入吸顶栏下方) */}
      <div className="flex-1 overflow-y-auto px-8 pb-8 pt-2 min-h-0">
        {accounts.length > 0 && (
          <TierOverviewCards
            summaries={tierSummaries}
            value={tierFilter}
            onSelect={setTierFilter}
            isDark={isDark}
          />
        )}
        {visibleAccounts.length === 0 ? (
          <div className="flex flex-col items-center justify-center py-20 text-slate-400">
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
              className="mt-3 text-xs text-sky-600 dark:text-sky-400 underline cursor-pointer"
            >
              {t('accountsTierClearFilters')}
            </button>
          </div>
        ) : (
          <div
            ref={gridContainerRef}
            className="grid grid-cols-1 min-[640px]:grid-cols-2 min-[1000px]:grid-cols-3 min-[1480px]:grid-cols-4 gap-4 pb-12"
          >
          {visibleAccounts.map((acc) => {
            const snap = quotas[acc.id] || null;
            const isSingleRefreshing = refreshingAccountIds.has(acc.id) || isRefreshingAll;
            const isPrimary = !!acc.is_active;

            const cardUiModel = toUiModel(acc);
            const anomaly = resolveAccountAnomaly(cardUiModel, snap, s);

            // 宿主登录态只认后端真实读到的 active_email：
            // IDE 来自 state.vscdb，App/CLI 来自 language_server 的 GetUserStatus。
            // 读不到就是未登录，绝不回退到池内 is_active 猜测。
            const ideHost = hosts.find((h) => h.type === 'ide');
            const appHost = hosts.find((h) => h.type === 'app');
            const cliHost = hosts.find((h) => h.type === 'cli');
            const accEmail = (acc.profile?.email || '').toLowerCase();
            const sameAccount = (host?: HostDetailedStatus) =>
              Boolean(
                host?.is_running &&
                  accEmail &&
                  host.active_email &&
                  host.active_email.toLowerCase() === accEmail
              );

            const ideActiveEmail = hostActiveEmails.ide || ideHost?.active_email || '';
            const appCliActiveEmail = hostActiveEmails.app_cli || appHost?.active_email || cliHost?.active_email || '';
            const hasExplicitHost = Boolean(ideActiveEmail.trim() || appCliActiveEmail.trim());

            const effectiveHostAccount = accounts.find((a) => a.is_active) || (accounts.length > 0 ? accounts[0] : null);
            const isFallbackHost = !hasExplicitHost && ((effectiveHostAccount != null && acc.id === effectiveHostAccount.id) || isPrimary);

            const isIdeActive =
              Boolean(ideActiveEmail && accEmail === ideActiveEmail.toLowerCase()) ||
              sameAccount(ideHost);
            const isAppCliActive =
              Boolean(appCliActiveEmail && accEmail === appCliActiveEmail.toLowerCase()) ||
              sameAccount(appHost) ||
              sameAccount(cliHost);
            const isAppActive = isFallbackHost;

            // 真实在途活跃会话匹配：仅匹配官方自营模型会话，第三方 BYOK 会话不计入账号卡片服务状态
            const accSessions = activeSessions.filter((s: any) => {
              const isOfficial =
                s.is_official !== undefined
                  ? Boolean(s.is_official)
                  : String(s.quota_badge_text || s.quotaBadgeText || '').toUpperCase() !== 'BYOK';
              if (!isOfficial) return false;

              const sessionEmail = String(s.host_detail || s.account_email || s.email || '')
                .trim()
                .toLowerCase();
              return Boolean(accEmail && sessionEmail && sessionEmail === accEmail);
            });

            // 核心生命周期判断（1:1 对齐 CMP SessionTurnStatus.WORKING）：
            // 只有当存在切实处于在途执行阶段（DISPATCHING / THINKING / STREAMING_BACK）、
            // 且未进入退场淡出状态的真实会话时，该账号才被判定为正在服务中（点亮跑马灯）。
            // 严禁静态主账号（isPrimary）在没有请求时常驻开启跑马灯！
            const workingSessions = accSessions.filter((s: any) => {
              const phase = String(s.flow_phase || s.phase || '').toUpperCase();
              const isFlight = phase === 'DISPATCHING' || phase === 'THINKING' || phase === 'STREAMING_BACK';
              const isRetiring = Boolean(s.is_retiring ?? s.isRetiring);
              const alpha = Number(s.exit_alpha ?? s.exitAlpha ?? 1);
              return isFlight && !isRetiring && alpha >= 0.8;
            });

            const isActivelyServing = workingSessions.length > 0;

            let isGeminiActive = false;
            let isClaudeActive = false;
            for (const s of workingSessions) {
              const model = String(s.model_name || s.modelName || s.model_id || '').toLowerCase();
              if (model.includes('claude')) isClaudeActive = true;
              else isGeminiActive = true;
            }
            const servingModelFamily =
              isGeminiActive && isClaudeActive ? 'mixed' : isClaudeActive ? 'claude' : 'gemini';

            const boundSessionCount = accSessions.length;
            const boundSessions = accSessions.map(
              (s: any) => [s.session_id, s.title || s.session_id] as [string, string]
            );

            // 调度策略与代跑服务态判断（1:1 对齐 CMP）
            const isRelayEnabled = Boolean(relayConfig.enabled);
            const currentStrategy = isRelayEnabled ? relayConfig.strategy : null;
            const isFailoverRelay = currentStrategy === 'FAILOVER_RELAY';
            const isExpiringRelay = currentStrategy === 'RESET_FIRST';
            const isInPool =
              isRelayEnabled &&
              !relayConfig.excluded_account_ids.includes(acc.id) &&
              !isCredentialExpired(acc, snap);

            const isServingThis =
              isRelayEnabled &&
              (isFailoverRelay || isExpiringRelay) &&
              (currentTabServingAccountIds.has(acc.id) ||
                Object.values(hostServingAccounts).includes(acc.id) ||
                allServingAccountIds.includes(acc.id));

            const isHostAccount = isIdeActive || isAppCliActive || isFallbackHost;

            let activeSuspendedServingAccountId: string | null = null;
            const targetRelay = activeRelayAssignments.find(
              (a: any) =>
                (a.host_account_id || a.hostAccountId) === acc.id &&
                (a.serving_account_id || a.servingAccountId) !== acc.id
            );
            if (targetRelay) {
              activeSuspendedServingAccountId = targetRelay.serving_account_id || targetRelay.servingAccountId;
            } else {
              for (const [key, servingId] of Object.entries(hostServingAccounts)) {
                const hostId = key.includes(':') ? key.split(':')[0] : key;
                if (hostId === acc.id && servingId !== acc.id) {
                  activeSuspendedServingAccountId = servingId;
                  break;
                }
              }
            }

            const isHostSuspended =
              isRelayEnabled &&
              (isFailoverRelay || isExpiringRelay) &&
              isHostAccount &&
              activeSuspendedServingAccountId != null;

            let suspendedBadgeLabel: string | null = null;
            let suspendedTooltip: string | null = null;
            if (isHostSuspended) {
              const servingAccount = accounts.find((a) => a.id === activeSuspendedServingAccountId);
              const servingEmail = servingAccount?.profile?.email || activeSuspendedServingAccountId || '';
              const displayServingEmail = (isPrivacyMode ? maskEmail(servingEmail) : servingEmail) || '';

              if (isExpiringRelay) {
                suspendedBadgeLabel = t('accountsBadgeSuspendedPreemptiveLabel' as never) || '待命中';
                suspendedTooltip =
                  t('accountsBadgeSuspendedPreemptiveTooltip' as never, { servingEmail: displayServingEmail }) ||
                  `重置优先让位待命中：当前由临期账号 (${displayServingEmail}) 优先抢跑消耗即将清零的周配额，主号暂时待命`;
              } else {
                const threshold = relayConfig.candidate_min_percent ?? 20;
                const isRateLimited = Boolean(
                  snap?.isForbidden || (snap?.errorMessage && snap.errorMessage.includes('429'))
                );
                const isBelowThreshold = Boolean(
                  snap?.groups?.some((g: any) => (g.remainingPercent ?? 100) <= threshold)
                );
                if (isRateLimited) {
                  suspendedBadgeLabel = t('accountsBadgeSuspendedRateLimitedLabel' as never) || '官方限流';
                  suspendedTooltip =
                    t('accountsBadgeSuspendedRateLimitedTooltip' as never, { servingEmail: displayServingEmail }) ||
                    `遭遇 429 限流冷却，已触发故障转移：主号遭遇官方限流正在冷却，由备用号 (${displayServingEmail}) 临时接管；冷却结束后自动切回`;
                } else if (isBelowThreshold) {
                  suspendedBadgeLabel = t('accountsBadgeSuspendedQuotaLowLabel' as never) || '额度告急';
                  suspendedTooltip =
                    t('accountsBadgeSuspendedQuotaLowTooltip' as never, {
                      threshold,
                      servingEmail: displayServingEmail,
                    }) ||
                    `配额跌破安全线，已触发故障转移：当前 5 小时额度小于等于 ${threshold}% 安全线或周额度已耗尽，由备用号 (${displayServingEmail}) 接管服务；主号额度重置后自动切回`;
                } else {
                  suspendedBadgeLabel = t('accountsBadgeSuspendedQuotaLowLabel' as never) || '额度告急';
                  suspendedTooltip =
                    t('accountsBadgeSuspendedQuotaLowTooltip' as never, {
                      threshold,
                      servingEmail: displayServingEmail,
                    }) ||
                    `配额跌破安全线，已触发故障转移：当前 5 小时额度小于等于 ${threshold}% 安全线或周额度已耗尽，由备用号 (${displayServingEmail}) 接管服务；主号额度重置后自动切回`;
                }
              }
            }

            const cardState: AccountCardState = {
              isRefreshing: isSingleRefreshing,
              isPrivacyMode,
              isIdeActive,
              isAppCliActive,
              isAppActive,
              isSwitching: switchingAccountId === acc.id,
              switchFeedback: switchFeedbackByAccountId[acc.id] ?? null,
              isRelayServing: isServingThis,
              isHostSuspended,
              suspendedBadgeLabel,
              suspendedTooltip,
              strategy: relayConfig.strategy,
              boundSessionCount,
              boundSessions,
              isInPool,
              isActivelyServing,
              servingModelFamily,
              isGeminiActive,
              isClaudeActive,
              isPinned: acc.is_pinned,
              isDebugMode,
              modelTab,
            };

            const cardActions: AccountCardActions = {
              // 1:1 对齐 CMP：点击卡片切号/设为主号按钮唤起切号弹窗
              onSetActive: () => {
                setAccountToSwitch(acc);
                setShowSwitchModal(true);
              },
              onRefresh: () => handleRefreshSingleAccount(acc.id),
              onCopyToken: () => {
                const token =
                  acc.tokens?.refresh_token ||
                  (acc.tokens as any)?.refreshToken ||
                  acc.tokens?.access_token ||
                  '';
                if (token) {
                  copyTextToClipboard(token, 'Token 已成功复制到剪贴板！');
                } else {
                  notify.warning('该账号暂无有效 Token');
                }
              },
              onDelete: () => handleDeleteAccount(acc),
              onTogglePin: () => handleTogglePin(acc.id),
              onCopyEmail: () => {
                const email = acc.profile?.email || acc.id;
                copyTextToClipboard(email, '已复制邮箱地址');
              },
              onResetToHost:
                isServingThis && (isFailoverRelay || isExpiringRelay)
                  ? async () => {
                      await StudioApi.resetToHostActive();
                      await refreshServingState();
                      notify.success('已清空接力代跑映射，恢复主账号优先服务');
                    }
                  : null,
              onConfigureProxy: () => {
                setAccountForProxy(acc);
                setShowProxyModal(true);
              },
              onWake: () => {
                setWakeAccountId(acc.id);
                setShowWakeModal(true);
              },
              onManageTags: () => {
                setAccountForTags(acc);
                setShowTagsModal(true);
              },
              onScreenClaude: () => {
                setClaudeScreeningAccountId(acc.id);
                setShowClaudeScreeningModal(true);
              },
              onNavigateToSession: onNavigateToSession ?? null,
              onDebugAPI: isDebugMode
                ? () => setDebugAccount({ id: acc.id, email: acc.profile?.email || acc.id })
                : null,
            };

            return (
              <div
                key={acc.id}
                data-flip-id={acc.id}
                className="flex w-full flex-col"
              >
                <AccountCard
                  account={cardUiModel}
                  quotaSnapshot={snap}
                  state={cardState}
                  actions={cardActions}
                  anomaly={anomaly}
                  onOpenAnomaly={() => {
                    setAccountForAnomaly(acc);
                    setShowAnomalyModal(true);
                  }}
                  isDark={isDark}
                />
              </div>
            );
          })}
        </div>
      )}
      </div>

      {/* ── 5. 全量 8 大 Dialog 挂载（Suspense 懒加载包装，按需挂载） ── */}
      <React.Suspense fallback={null}>
        {/* 添加账号弹窗 */}
        {showAddModal && (
          <AddAccountModal
            isOpen={showAddModal}
            onClose={() => setShowAddModal(false)}
            onSuccess={() => {
              setShowAddModal(false);
              onRefresh();
            }}
          />
        )}

      {/* 账号一键切号弹窗 (1:1 动态计算目标账号是否已激活在 IDE) */}
      {showSwitchModal && accountToSwitch && (() => {
        const ideHost = hosts.find((h) => h.type === 'ide');
        const switchEmail = (accountToSwitch.profile?.email || '').toLowerCase();
        // 仅当 IDE 真实登录的就是目标账号时才算已激活，不做 is_active 推断
        const isTargetIdeActive = Boolean(
          switchEmail &&
          ((hostActiveEmails.ide && hostActiveEmails.ide.toLowerCase() === switchEmail) ||
            (ideHost?.is_running &&
              ideHost.active_email &&
              ideHost.active_email.toLowerCase() === switchEmail))
        );

        return (
          <AccountSwitchDialog
            targetAccount={accountToSwitch}
            tier={resolveAccountTier(quotas[accountToSwitch.id])}
            defaultSwitchTarget={switchDefaults.target}
            lastSwitchApplyToIde={switchDefaults.lastApplyToIde}
            lastSwitchApplyToAppCli={switchDefaults.lastApplyToAppCli}
            hosts={hosts}
            isIdeActive={isTargetIdeActive}
            isPrivacyMode={isPrivacyMode}
            isSwitching={false}
            isDark={isDark}
            onConfirm={async (payload) => {
              const acc = accountToSwitch;
              if (!acc || switchingAccountId !== null) return;

              const switchedAccountId = acc.id;
              const feedbackId = beginSwitchFeedback(switchedAccountId);
              setSwitchingAccountId(switchedAccountId);
              setShowSwitchModal(false);
              setAccountToSwitch(null);
              if (payload.rememberChoice) {
                setSwitchDefaults({
                  target: 'remember_last',
                  lastApplyToIde: payload.applyToIde,
                  lastApplyToAppCli: payload.applyToAppCli,
                });
              }
              notify.info(
                `${t('accountsSwitching' as never) || '正在将账号切换至目标宿主...'}: "${acc.profile?.email || acc.id}"`
              );
              try {
                const report = await StudioApi.switchAccount({
                  targetAccountId: acc.id,
                  applyToIde: payload.applyToIde,
                  applyToAppCli: payload.applyToAppCli,
                  restartIde: payload.restartIde,
                  restartApp: payload.restartApp,
                  rememberChoice: payload.rememberChoice,
                });

                const summary =
                  report && report.overallStatus === 'SUCCESS'
                    ? t('accountsHostSwitchSuccess' as never) || '账号已成功切换并同步至目标宿主！'
                    : report && report.overallStatus === 'WARNING'
                      ? t('noticeSwitchPartial' as never) || '账号凭据已就绪，部分宿主环境未检测到或需手动启动'
                      : report?.errorMessage
                        ? `${t('accountsHostSwitchFailed' as never) || '切号失败'}: ${report.errorMessage}`
                        : t('accountsHostSwitchSuccess' as never) || '账号已完成切换';

                if (report && report.overallStatus === 'SUCCESS') {
                  notify.success(summary);
                  finishSwitchFeedback(switchedAccountId, feedbackId, summary, 'SUCCESS');
                } else if (report && report.overallStatus === 'WARNING') {
                  notify.warning(summary);
                  finishSwitchFeedback(switchedAccountId, feedbackId, summary, 'WARNING');
                } else if (report && report.errorMessage) {
                  notify.error(summary);
                  finishSwitchFeedback(switchedAccountId, feedbackId, summary, 'ERROR');
                } else {
                  notify.success(summary);
                  finishSwitchFeedback(switchedAccountId, feedbackId, summary, 'SUCCESS');
                }

                await StudioApi.syncHostAccounts().catch(() => []);
                await Promise.all([
                  StudioApi.getHosts().then(setHosts).catch(() => {}),
                  StudioApi.getHostActiveEmails().then(setHostActiveEmails).catch(() => {}),
                  refreshServingState(),
                ]);
                if (
                  report &&
                  (report.ide.status === 'CONFIRMED' ||
                    report.ide.status === 'PENDING_RESTART' ||
                    report.appCli.status === 'CONFIRMED' ||
                    report.appCli.status === 'PENDING_RESTART')
                ) {
                  await StudioApi.syncOfficialModels().catch(() => {});
                }
                const freshConfig = await StudioApi.getConfig().catch(() => null);
                if (freshConfig) {
                  setSwitchDefaults({
                    target: freshConfig.default_switch_target ?? 'all',
                    lastApplyToIde: freshConfig.last_switch_apply_to_ide ?? null,
                    lastApplyToAppCli: freshConfig.last_switch_apply_to_app_cli ?? null,
                  });
                }
                onRefresh();
              } catch (err: any) {
                const message = `${t('accountsHostSwitchFailed' as never) || '切号事务失败'}: ${err?.message || '未知错误'}`;
                notify.error(message);
                finishSwitchFeedback(switchedAccountId, feedbackId, message, 'ERROR');
                await StudioApi.syncHostAccounts().catch(() => []);
                await Promise.all([
                  StudioApi.getHosts().then(setHosts).catch(() => {}),
                  StudioApi.getHostActiveEmails().then(setHostActiveEmails).catch(() => {}),
                  refreshServingState(),
                ]);
                onRefresh();
              } finally {
                setSwitchingAccountId(null);
              }
            }}
            onDismiss={() => {
              setShowSwitchModal(false);
              setAccountToSwitch(null);
            }}
          />
        );
      })()}

      {isDebugMode && debugAccount && accounts.some((acc) => acc.id === debugAccount.id) && (
        <AccountAPIDebugDialog
          key={debugAccount.id}
          accountId={debugAccount.id}
          accountEmail={isPrivacyMode ? maskEmail(debugAccount.email) : debugAccount.email}
          onDismiss={() => setDebugAccount(null)}
        />
      )}

      {/* 异常诊断弹窗 */}
      {showAnomalyModal && accountForAnomaly && (
        <AccountAnomalyDialog
          anomaly={
            resolveAccountAnomaly(
              toUiModel(accountForAnomaly),
              quotas[accountForAnomaly.id],
              s
            ) || {
              badgeLabel: '异常',
              title: '账号异常',
              rawError: accountForAnomaly.last_error_message || '未知异常',
              suggestion: '请尝试重新授权或刷新配额。',
            }
          }
          accountEmail={accountForAnomaly.profile?.email || accountForAnomaly.id}
          onDismiss={() => {
            setShowAnomalyModal(false);
            setAccountForAnomaly(null);
          }}
          onRefresh={() => {
            if (accountForAnomaly) handleRefreshSingleAccount(accountForAnomaly.id);
          }}
        />
      )}

      {/* 单账号标签编辑弹窗 */}
      {showTagsModal && accountForTags && (
        <AccountTagsDialog
          account={accountForTags}
          allAvailableTags={allAvailableTags}
          onDismiss={() => {
            setShowTagsModal(false);
            setAccountForTags(null);
          }}
          onSave={async (tags, note) => {
            for (const tag of tags) {
              await StudioApi.createCustomTag(tag).catch(() => {});
            }
            await StudioApi.updateAccountTags(accountForTags.id, tags, note || '');
            setShowTagsModal(false);
            setAccountForTags(null);
            notify.success(t('accountsTagSaveSuccess' as never) || '标签更新成功');
            onRefresh();
          }}
        />
      )}

      {/* 全局标签管理弹窗 (1:1 对齐 CMP ManageAccountTagsDialog) */}
      {showManageTagsModal && (
        <ManageAccountTagsDialog
          open={showManageTagsModal}
          onClose={() => setShowManageTagsModal(false)}
          tags={allAvailableTags}
          tagCounts={tagCounts}
          onCreateTag={async (tag) => {
            await StudioApi.createCustomTag(tag);
            onRefresh();
          }}
          onRenameTag={async (oldTag, newTag) => {
            await StudioApi.renameCustomTag(oldTag, newTag);
            onRefresh();
          }}
          onDeleteTag={async (tag) => {
            await StudioApi.deleteCustomTag(tag);
            onRefresh();
          }}
          isDark={isDark}
        />
      )}

      {/* 单账号代理配置弹窗 */}
      {showProxyModal && accountForProxy && (
        <AccountProxyConfigDialog
          account={accountForProxy}
          onDismiss={() => {
            setShowProxyModal(false);
            setAccountForProxy(null);
          }}
          onSave={async (cfg) => {
            await StudioApi.updateAccountProxyConfig(accountForProxy.id, cfg);
            setShowProxyModal(false);
            setAccountForProxy(null);
            onRefresh();
          }}
        />
      )}

      {/* 三步唤醒向导弹窗 */}
      {showWakeModal && (
        <AccountWakeDialog
          accounts={accounts}
          quotas={quotas}
          isPrivacyMode={isPrivacyMode}
          initialSelectedAccountId={wakeAccountId}
          onDismiss={() => {
            setShowWakeModal(false);
            setWakeAccountId(null);
            onRefresh();
          }}
        />
      )}

      {/* 自动换号与接力配置弹窗 */}
      {showRelayConfigModal && (
        <AccountPoolRelayConfigDialog
          open={showRelayConfigModal}
          onClose={() => setShowRelayConfigModal(false)}
          config={relayConfig}
          accounts={accounts}
          quotas={quotas}
          topRelayAccounts={topRelayAccounts}
          ideActiveEmail={hostActiveEmails.ide}
          appCliActiveEmail={hostActiveEmails.app_cli}
          isPrivacyMode={isPrivacyMode}
          onSave={async (cfg) => {
            setRelayConfig(cfg);
            await StudioApi.setRelayConfig(cfg);
            await refreshServingState();
            notify.success(t('accountsRelayConfigSaved' as never) || '接力调度配置已保存');
          }}
          isDark={isDark}
        />
      )}

      {/* 配额自动刷新周期弹窗 (真实持久化至 config.v2.json) */}
      {showQuotaRefreshModal && (
        <QuotaRefreshConfigDialog
          open={showQuotaRefreshModal}
          onClose={() => setShowQuotaRefreshModal(false)}
          enabled={quotaRefreshConfig.enabled}
          activeIntervalSeconds={quotaRefreshConfig.activeIntervalSeconds}
          backgroundIntervalSeconds={quotaRefreshConfig.backgroundIntervalSeconds}
          onSave={async (cfg) => {
            await StudioApi.updateQuotaRefreshConfig(
              cfg.enabled,
              cfg.activeIntervalSeconds,
              cfg.backgroundIntervalSeconds
            );
            setQuotaRefreshConfig(cfg);
            notify.success(t('accountsQuotaRefreshConfigSaved' as never) || '配额刷新设置已更新并生效');
          }}
          isDark={isDark}
        />
      )}

      {/* Claude 权限批量筛查弹窗 */}
      {showClaudeScreeningModal && (
        <ClaudeScreeningDialog
          accounts={targetScopeAccounts}
          isPrivacyMode={isPrivacyMode}
          initialSelectedAccountId={claudeScreeningAccountId}
          onDismiss={() => {
            setShowClaudeScreeningModal(false);
            setClaudeScreeningAccountId(null);
          }}
          onApplied={() => {
            onRefresh();
          }}
        />
      )}
      </React.Suspense>
    </div>
  );
};
