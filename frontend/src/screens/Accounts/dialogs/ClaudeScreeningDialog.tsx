import React, { useEffect, useMemo, useState } from 'react';
import {
  X,
  Check,
  Loader2,
  Play,
  Square,
  Sparkles,
  Search,
  CheckCircle2,
  Clock,
  Ban,
  HelpCircle,
} from 'lucide-react';
import type { AccountInfo } from '../../../types';
import { StudioApi, events } from '../../../ipc/bindings';
import { StudioModalBackdrop } from '../../../components/StudioModalBackdrop';
import { StudioButton } from '../../../components/StudioButton';
import type {
  ClaudeModelOption,
  ClaudeScreeningProgress,
} from '../../../ipc/bindings';
import { useTranslation } from '../../../i18n';
import { notify } from '../../../stores/useNotificationStore';
import { maskEmail } from '../types';

export interface ClaudeScreeningDialogProps {
  accounts: AccountInfo[];
  isPrivacyMode: boolean;
  initialSelectedAccountId?: string | null;
  onDismiss: () => void;
  onApplied?: () => void;
}

const EMPTY_PROGRESS: ClaudeScreeningProgress = {
  is_running: false,
  total_count: 0,
  finished_count: 0,
  success_count: 0,
  failed_count: 0,
  states: {},
};

export const ClaudeScreeningDialog: React.FC<ClaudeScreeningDialogProps> = ({
  accounts,
  isPrivacyMode,
  initialSelectedAccountId,
  onDismiss,
  onApplied,
}) => {
  const { t } = useTranslation();

  // 配置项
  const [models, setModels] = useState<ClaudeModelOption[]>([]);
  const [selectedModelIds, setSelectedModelIds] = useState<Set<string>>(new Set());
  const [rounds, setRounds] = useState<number>(1);
  const [concurrency, setConcurrency] = useState<number>(3);
  const [searchQuery, setSearchQuery] = useState<string>('');

  // 状态机
  const [progress, setProgress] = useState<ClaudeScreeningProgress>(EMPTY_PROGRESS);
  const [isApplying, setIsApplying] = useState<boolean>(false);

  // 入场动画


  // 监听 ESC 键关闭
  useEffect(() => {
    const handleKeyDown = (e: KeyboardEvent) => {
      if (e.key === 'Escape' && !isApplying) {
        e.preventDefault();
        handleClose();
      }
    };
    window.addEventListener('keydown', handleKeyDown);
    return () => window.removeEventListener('keydown', handleKeyDown);
  }, [isApplying, progress.is_running]);

  // 加载支持的 Claude 模型选项并初始化筛查上下文
  useEffect(() => {
    let active = true;

    const init = async () => {
      try {
        const available = await StudioApi.getAvailableClaudeModels();
        if (!active) return;
        setModels(available || []);
        const defaultSelected = new Set((available || []).map((m) => m.id));
        setSelectedModelIds(defaultSelected);

        // 获取当前是否已有在运行中的任务
        const currentProgress = await StudioApi.getClaudeScreeningProgress();
        if (!active) return;

        if (currentProgress && (currentProgress.is_running || currentProgress.total_count > 0)) {
          setProgress(currentProgress);
        } else {
          // 初始化准备
          const p = await StudioApi.prepareClaudeScreening(1, defaultSelected.size);
          if (active && p) {
            setProgress(p);

            // 若有传入指定账号，则单独聚焦勾选该账号
            if (initialSelectedAccountId) {
              await StudioApi.setAllClaudeScreeningSelected(false);
              await StudioApi.toggleClaudeScreeningAccount(initialSelectedAccountId, true);
              const reloaded = await StudioApi.getClaudeScreeningProgress();
              if (active && reloaded) setProgress(reloaded);
            }
          }
        }
      } catch (err) {
        console.error('Failed to prepare Claude screening:', err);
      }
    };

    init();

    return () => {
      active = false;
    };
  }, [initialSelectedAccountId]);

  // 监听后端推送的实时进度事件
  useEffect(() => {
    const unbind = events.claudeScreeningProgress?.on?.((p: ClaudeScreeningProgress) => {
      if (p) {
        setProgress(p);
      }
    });

    return () => {
      if (typeof unbind === 'function') unbind();
    };
  }, []);

  // 勾选操作
  const handleToggleModel = (modelId: string) => {
    if (progress.is_running) return;
    setSelectedModelIds((prev) => {
      const next = new Set(prev);
      if (next.has(modelId)) {
        if (next.size > 1) next.delete(modelId);
      } else {
        next.add(modelId);
      }
      return next;
    });
  };

  const handleToggleAccount = async (accountId: string, selected: boolean) => {
    if (progress.is_running) return;
    try {
      await StudioApi.toggleClaudeScreeningAccount(accountId, selected);
      setProgress((prev) => ({
        ...prev,
        states: {
          ...prev.states,
          [accountId]: {
            ...(prev.states[accountId] || {
              account_id: accountId,
              email: accounts.find((a) => a.id === accountId)?.profile?.email || '',
              status: 'PENDING',
              current_attempt: 0,
              total_attempts: rounds,
              message: '',
              is_selected: selected,
              assigned_status: 'UNTESTED',
            }),
            is_selected: selected,
          },
        },
      }));
    } catch (err) {
      console.error('Failed to toggle account:', err);
    }
  };

  const handleSelectAll = async (selected: boolean) => {
    if (progress.is_running) return;
    try {
      await StudioApi.setAllClaudeScreeningSelected(selected);
      setProgress((prev) => {
        const nextStates = { ...prev.states };
        for (const id in nextStates) {
          nextStates[id] = { ...nextStates[id], is_selected: selected };
        }
        return { ...prev, states: nextStates };
      });
    } catch (err) {
      console.error('Failed to set all accounts selection:', err);
    }
  };

  const handleSelectUntestedOnly = async () => {
    if (progress.is_running) return;
    try {
      await StudioApi.setAllClaudeScreeningSelected(false);
      const nextStates = { ...progress.states };
      for (const acc of accounts) {
        const isUntested = !acc.claude_status || acc.claude_status === 'UNTESTED';
        if (isUntested) {
          await StudioApi.toggleClaudeScreeningAccount(acc.id, true);
          if (nextStates[acc.id]) {
            nextStates[acc.id] = { ...nextStates[acc.id], is_selected: true };
          }
        } else if (nextStates[acc.id]) {
          nextStates[acc.id] = { ...nextStates[acc.id], is_selected: false };
        }
      }
      setProgress((prev) => ({ ...prev, states: nextStates }));
    } catch (err) {
      console.error('Failed to select untested only:', err);
    }
  };

  // 启动筛查
  const handleStart = async () => {
    if (progress.is_running) return;
    const modelList = Array.from(selectedModelIds);
    if (modelList.length === 0) {
      notify.warning(t('claudeScreeningModelsTitle'));
      return;
    }
    const selectedCount = Object.values(progress.states).filter((s) => s.is_selected).length;
    if (selectedCount === 0) {
      notify.warning(t('claudeScreeningSelectAll'));
      return;
    }

    try {
      await StudioApi.startClaudeScreening(modelList, rounds, concurrency);
    } catch (err: any) {
      notify.error(err?.message || 'Failed to start screening');
    }
  };

  // 中断筛查
  const handleStop = async () => {
    try {
      await StudioApi.stopClaudeScreening();
      notify.info(t('claudeScreeningStopped'));
    } catch (err: any) {
      notify.error(err?.message || 'Failed to stop screening');
    }
  };

  // 应用结果并完成
  const handleApply = async () => {
    setIsApplying(true);
    try {
      const updatedCount = await StudioApi.applyClaudeScreeningResults();
      notify.success(t('claudeScreeningAppliedNotice', { count: updatedCount }));
      if (onApplied) onApplied();
      onDismiss();
    } catch (err: any) {
      notify.error(err?.message || 'Failed to apply screening results');
    } finally {
      setIsApplying(false);
    }
  };

  // 关闭处理
  const handleClose = () => {
    if (progress.is_running) {
      notify.info(t('claudeScreeningRunningNotice'));
    }
    onDismiss();
  };

  // 过滤后的账号项
  const filteredAccounts = useMemo(() => {
    const q = searchQuery.trim().toLowerCase();
    return accounts.filter((acc) => {
      if (!q) return true;
      const email = (acc.profile?.email || '').toLowerCase();
      const note = (acc.custom_note || '').toLowerCase();
      return email.includes(q) || note.includes(q);
    });
  }, [accounts, searchQuery]);

  const selectedAccountsCount = useMemo(() => {
    return Object.values(progress.states).filter((s) => s.is_selected).length;
  }, [progress.states]);

  // 渲染单账号状态徽章
  const renderStatusBadge = (state?: (typeof progress.states)[string], account?: AccountInfo) => {
    if (state && state.status === 'TESTING') {
      return (
        <span className="inline-flex items-center gap-1.5 rounded-full bg-[color-mix(in_srgb,var(--studio-status-warning)_12%,transparent)] px-2.5 py-0.5 text-[11px] font-semibold text-[var(--studio-status-warning)]">
          <Loader2 className="h-3 w-3 animate-spin" />
          <span>{`轮次 ${state.current_attempt}/${state.total_attempts}`}</span>
        </span>
      );
    }

    const assigned = state?.assigned_status || account?.claude_status || 'UNTESTED';
    switch (assigned) {
      case 'AVAILABLE':
        return (
          <span className="inline-flex items-center gap-1 rounded-full bg-[color-mix(in_srgb,var(--studio-status-success)_12%,transparent)] px-2 py-0.5 text-[11px] font-semibold text-[var(--studio-status-success)]">
            <CheckCircle2 className="h-3 w-3" />
            <span>{t('claudeScreeningStatusAvailable')}</span>
          </span>
        );
      case 'RATE_LIMITED':
        return (
          <span className="inline-flex items-center gap-1 rounded-full bg-[color-mix(in_srgb,var(--studio-status-warning)_12%,transparent)] px-2 py-0.5 text-[11px] font-semibold text-[var(--studio-status-warning)]">
            <Clock className="h-3 w-3" />
            <span>{t('claudeScreeningStatusRateLimited')}</span>
          </span>
        );
      case 'RESTRICTED':
        return (
          <span className="inline-flex items-center gap-1 rounded-full bg-[color-mix(in_srgb,var(--studio-status-error)_12%,transparent)] px-2 py-0.5 text-[11px] font-semibold text-[var(--studio-status-error)]">
            <Ban className="h-3 w-3" />
            <span>{t('claudeScreeningStatusRestricted')}</span>
          </span>
        );
      default:
        return (
          <span className="inline-flex items-center gap-1 rounded-full bg-[color-mix(in_srgb,var(--studio-text-muted)_15%,transparent)] px-2 py-0.5 text-[11px] font-semibold text-[var(--studio-text-muted)]">
            <HelpCircle className="h-3 w-3" />
            <span>{t('claudeScreeningStatusUntested')}</span>
          </span>
        );
    }
  };

  return (
    <StudioModalBackdrop
      onDismiss={handleClose}
      disableBackdropClose={isApplying}
      disableEscapeKey={isApplying}
    >
      <div
        className="flex max-h-[92vh] w-full flex-col overflow-hidden rounded-3xl border shadow-2xl outline-none transition-all duration-200 ease-out"
        style={{
          width: 'min(780px, 94vw)',
          minWidth: 580,
          height: 'min(680px, 92vh)',
          backgroundColor: 'var(--md-sys-color-surface-container-high, #FFFFFF)',
          borderColor: 'var(--md-sys-color-outline-variant, #E2E8F0)',
          boxShadow:
            '0 25px 50px -12px rgba(0, 0, 0, 0.28), 0 0 0 1px color-mix(in srgb, var(--md-sys-color-outline-variant, #CBD5E1) 50%, transparent)',
        }}
      >
        {/* 1. 顶栏 Header */}
        <div className="flex shrink-0 items-center justify-between border-b px-6 py-4" style={{ borderColor: 'var(--md-sys-color-outline-variant)' }}>
          <div className="flex items-center gap-3">
            <div className="flex h-10 w-10 items-center justify-center rounded-xl bg-[color-mix(in_srgb,var(--studio-brand-claude,#C2410C)_12%,transparent)] text-[var(--studio-brand-claude,#C2410C)]">
              <Sparkles className="h-5 w-5" />
            </div>
            <div>
              <h2 className="text-lg font-semibold text-[var(--studio-text-primary,#0F172A)] dark:text-[var(--studio-text-primary,#F8FAFC)] leading-6">
                {t('claudeScreeningTitle')}
              </h2>
              <p className="text-xs text-[var(--studio-text-secondary,#334155)] dark:text-[var(--studio-text-secondary,#CBD5E1)] leading-4 mt-0.5">
                {t('claudeScreeningSubtitle')}
              </p>
            </div>
          </div>
          <button
            type="button"
            disabled={isApplying}
            onClick={handleClose}
            className="flex h-8 w-8 items-center justify-center rounded-lg text-[var(--studio-text-muted)] transition-colors hover:bg-[color-mix(in_srgb,var(--md-sys-color-on-surface)_8%,transparent)] hover:text-[var(--studio-text-primary)] cursor-pointer"
          >
            <X className="h-5 w-5" />
          </button>
        </div>

        {/* 2. 主体区（双栏/流式面板） */}
        <div className="flex min-h-0 flex-1 flex-col gap-4 overflow-y-auto px-6 py-4">
          {/* 配置卡片组 */}
          <div className="grid grid-cols-1 gap-3 md:grid-cols-2">
            {/* 模型多选面板 */}
            <div className="flex flex-col gap-2 rounded-xl border border-slate-200/80 bg-slate-50/50 p-3.5 dark:border-slate-800 dark:bg-slate-900/40">
              <span className="text-[12px] font-semibold text-slate-700 dark:text-slate-300">
                {t('claudeScreeningModelsTitle')}
              </span>
              <div className="flex flex-wrap gap-2">
                {models.map((m) => {
                  const isChecked = selectedModelIds.has(m.id);
                  return (
                    <button
                      key={m.id}
                      type="button"
                      disabled={progress.is_running}
                      onClick={() => handleToggleModel(m.id)}
                      className={`inline-flex items-center gap-1.5 rounded-lg border px-2.5 py-1 text-[12px] font-medium transition-all ${
                        isChecked
                          ? 'border-orange-500/60 bg-orange-500/10 text-orange-700 dark:border-orange-400/50 dark:text-orange-300'
                          : 'border-slate-200 bg-white text-slate-600 hover:border-slate-300 dark:border-slate-700 dark:bg-slate-800 dark:text-slate-400'
                      }`}
                    >
                      <span
                        className={`flex h-3.5 w-3.5 items-center justify-center rounded border ${
                          isChecked
                            ? 'border-orange-500 bg-orange-500 text-white dark:border-orange-400 dark:bg-orange-400 dark:text-slate-900'
                            : 'border-slate-300 dark:border-slate-600'
                        }`}
                      >
                        {isChecked && <Check className="h-2.5 w-2.5 stroke-[3]" />}
                      </span>
                      <span>{m.display_name}</span>
                    </button>
                  );
                })}
              </div>
            </div>

            {/* 参数微调面板：轮数 & 并发数 */}
            <div className="flex flex-col justify-between gap-2 rounded-xl border border-slate-200/80 bg-slate-50/50 p-3.5 dark:border-slate-800 dark:bg-slate-900/40">
              {/* 轮数调节 */}
              <div className="flex items-center justify-between">
                <span className="text-[12px] font-semibold text-slate-700 dark:text-slate-300">
                  {t('claudeScreeningRounds')}
                </span>
                <div className="flex items-center gap-1.5">
                  {[1, 2, 3].map((r) => (
                    <button
                      key={r}
                      type="button"
                      disabled={progress.is_running}
                      onClick={() => setRounds(r)}
                      className={`h-6 min-w-[28px] rounded px-1.5 text-[11px] font-bold transition-all ${
                        rounds === r
                          ? 'bg-orange-500 text-white shadow-sm dark:bg-orange-500'
                          : 'bg-slate-200/70 text-slate-600 hover:bg-slate-300 dark:bg-slate-800 dark:text-slate-400'
                      }`}
                    >
                      {`${r} 轮`}
                    </button>
                  ))}
                </div>
              </div>

              {/* 并发数调节 */}
              <div className="flex items-center justify-between">
                <span className="text-[12px] font-semibold text-slate-700 dark:text-slate-300">
                  {t('claudeScreeningConcurrency')}
                </span>
                <div className="flex items-center gap-1.5">
                  {[1, 2, 3, 4, 6].map((c) => (
                    <button
                      key={c}
                      type="button"
                      disabled={progress.is_running}
                      onClick={() => setConcurrency(c)}
                      className={`h-6 min-w-[28px] rounded px-1.5 text-[11px] font-bold transition-all ${
                        concurrency === c
                          ? 'bg-orange-500 text-white shadow-sm dark:bg-orange-500'
                          : 'bg-slate-200/70 text-slate-600 hover:bg-slate-300 dark:bg-slate-800 dark:text-slate-400'
                      }`}
                    >
                      {c}
                    </button>
                  ))}
                </div>
              </div>
            </div>
          </div>

          {/* 全局进度指示条（运行中或已结束时展示） */}
          {(progress.is_running || progress.finished_count > 0) && (
            <div className="flex flex-col gap-1.5 rounded-xl border border-orange-500/20 bg-orange-500/5 p-3.5 dark:border-orange-500/20 dark:bg-orange-500/10">
              <div className="flex items-center justify-between text-[12px]">
                <span className="font-semibold text-orange-950 dark:text-orange-200">
                  {t('claudeScreeningProgressOverview', {
                    finished: progress.finished_count,
                    total: progress.total_count,
                    success: progress.success_count,
                    failed: progress.failed_count,
                  })}
                </span>
                <span className="font-mono font-bold text-orange-600 dark:text-orange-400">
                  {progress.total_count > 0
                    ? `${Math.round((progress.finished_count / progress.total_count) * 100)}%`
                    : '0%'}
                </span>
              </div>
              <div className="h-2 w-full overflow-hidden rounded-full bg-orange-200/50 dark:bg-orange-900/40">
                <div
                  className="h-full bg-gradient-to-r from-orange-500 to-amber-500 transition-all duration-300 ease-out"
                  style={{
                    width: `${
                      progress.total_count > 0
                        ? (progress.finished_count / progress.total_count) * 100
                        : 0
                    }%`,
                  }}
                />
              </div>
            </div>
          )}

          {/* 账号列表与快捷勾选区 */}
          <div className="flex min-h-0 flex-1 flex-col rounded-xl border border-slate-200 bg-white dark:border-slate-800 dark:bg-slate-900/60">
            {/* 列表头部检索与快捷操作 */}
            <div className="flex flex-wrap items-center justify-between gap-2 border-b border-slate-200/80 px-3.5 py-2.5 dark:border-slate-800">
              <div className="flex items-center gap-1.5">
                <button
                  type="button"
                  disabled={progress.is_running}
                  onClick={() => handleSelectAll(true)}
                  className="rounded px-2 py-1 text-[11px] font-medium text-slate-600 transition-colors hover:bg-slate-100 dark:text-slate-300 dark:hover:bg-slate-800"
                >
                  {t('claudeScreeningSelectAll')}
                </button>
                <span className="text-slate-300 dark:text-slate-700">|</span>
                <button
                  type="button"
                  disabled={progress.is_running}
                  onClick={handleSelectUntestedOnly}
                  className="rounded px-2 py-1 text-[11px] font-medium text-slate-600 transition-colors hover:bg-slate-100 dark:text-slate-300 dark:hover:bg-slate-800"
                >
                  {t('claudeScreeningSelectUntested')}
                </button>
                <span className="text-slate-300 dark:text-slate-700">|</span>
                <button
                  type="button"
                  disabled={progress.is_running}
                  onClick={() => handleSelectAll(false)}
                  className="rounded px-2 py-1 text-[11px] font-medium text-slate-600 transition-colors hover:bg-slate-100 dark:text-slate-300 dark:hover:bg-slate-800"
                >
                  {t('claudeScreeningDeselectAll')}
                </button>
              </div>

              {/* 搜索过滤框 */}
              <div className="flex items-center gap-1.5 rounded-lg border border-slate-200 bg-slate-50 px-2 py-1 dark:border-slate-700 dark:bg-slate-800">
                <Search className="h-3.5 w-3.5 text-slate-400" />
                <input
                  type="text"
                  value={searchQuery}
                  onChange={(e) => setSearchQuery(e.target.value)}
                  placeholder="搜索邮箱或备注..."
                  className="w-36 bg-transparent text-[11px] outline-none placeholder:text-slate-400 dark:text-slate-200"
                />
              </div>
            </div>

            {/* 账号项目列表 */}
            <div className="min-h-0 flex-1 divide-y divide-slate-100 overflow-y-auto dark:divide-slate-800/80">
              {filteredAccounts.map((acc) => {
                const st = progress.states[acc.id];
                const isChecked = st ? st.is_selected : true;
                const email = acc.profile?.email || acc.id;
                const displayEmail = isPrivacyMode ? maskEmail(email) : email;

                return (
                  <div
                    key={acc.id}
                    onClick={() => {
                      if (!progress.is_running) {
                        handleToggleAccount(acc.id, !isChecked);
                      }
                    }}
                    className={`flex items-center justify-between px-3.5 py-2.5 transition-colors ${
                      progress.is_running
                        ? 'cursor-default'
                        : 'cursor-pointer hover:bg-slate-50/80 dark:hover:bg-slate-800/40'
                    }`}
                  >
                    <div className="flex min-w-0 flex-1 items-center gap-3">
                      <span
                        className={`flex h-4 w-4 shrink-0 items-center justify-center rounded border transition-colors ${
                          isChecked
                            ? 'border-orange-500 bg-orange-500 text-white dark:border-orange-400 dark:bg-orange-400 dark:text-slate-900'
                            : 'border-slate-300 dark:border-slate-600'
                        }`}
                      >
                        {isChecked && <Check className="h-3 w-3 stroke-[3]" />}
                      </span>
                      <div className="flex min-w-0 flex-1 flex-col">
                        <div className="flex items-center gap-2">
                          <span className="truncate text-[13px] font-medium text-slate-900 dark:text-slate-100">
                            {displayEmail}
                          </span>
                          {acc.custom_note && (
                            <span className="truncate text-[11px] text-slate-500 dark:text-slate-400">
                              ({acc.custom_note})
                            </span>
                          )}
                        </div>
                        {st?.message && (
                          <span className="truncate font-mono text-[10px] text-slate-400 dark:text-slate-500">
                            {st.message}
                          </span>
                        )}
                      </div>
                    </div>

                    <div className="flex shrink-0 items-center pl-3">
                      {renderStatusBadge(st, acc)}
                    </div>
                  </div>
                );
              })}

              {filteredAccounts.length === 0 && (
                <div className="flex h-32 items-center justify-center text-[12px] text-slate-400">
                  没有匹配的账号
                </div>
              )}
            </div>
          </div>
        </div>

        {/* 3. 底栏操作栏 */}
        <div className="flex shrink-0 items-center justify-between border-t px-6 py-3.5 select-none" style={{ borderColor: 'var(--md-sys-color-outline-variant)', backgroundColor: 'color-mix(in srgb, var(--md-sys-color-surface-container, #111827) 50%, transparent)' }}>
          <div className="text-xs text-[var(--studio-text-secondary)]">
            <span>已选 </span>
            <span className="font-semibold text-[var(--studio-brand-claude,#C2410C)]">
              {selectedAccountsCount}
            </span>
            <span> / {accounts.length} 账号</span>
          </div>

          <div className="flex items-center gap-2.5">
            {progress.is_running ? (
              <StudioButton
                type="button"
                variant="destructive"
                size="sm"
                icon={<Square className="h-3.5 w-3.5 fill-current" />}
                onClick={handleStop}
              >
                <span>{t('claudeScreeningStop')}</span>
              </StudioButton>
            ) : progress.finished_count > 0 ? (
              <>
                <StudioButton
                  type="button"
                  variant="outlined"
                  size="sm"
                  onClick={handleClose}
                >
                  {t('claudeScreeningClose')}
                </StudioButton>
                <StudioButton
                  type="button"
                  size="sm"
                  loading={isApplying}
                  icon={<Check className="h-4 w-4 stroke-[3]" />}
                  onClick={handleApply}
                  style={{
                    backgroundColor: 'var(--studio-brand-claude, #C2410C)',
                    color: '#FFFFFF',
                  }}
                >
                  <span>{t('claudeScreeningApplyAndClose')}</span>
                </StudioButton>
              </>
            ) : (
              <>
                <StudioButton
                  type="button"
                  variant="outlined"
                  size="sm"
                  onClick={handleClose}
                >
                  {t('commonCancel') || '取消'}
                </StudioButton>
                <StudioButton
                  type="button"
                  size="sm"
                  disabled={selectedAccountsCount === 0 || selectedModelIds.size === 0}
                  onClick={handleStart}
                  icon={<Play className="h-3.5 w-3.5 fill-current" />}
                  style={{
                    backgroundColor: 'var(--studio-brand-claude, #C2410C)',
                    color: '#FFFFFF',
                  }}
                >
                  <span>{t('claudeScreeningStart')}</span>
                </StudioButton>
              </>
            )}
          </div>
        </div>
      </div>
    </StudioModalBackdrop>
  );
};
