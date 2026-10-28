import React, { useMemo, useState } from 'react';
import {
  Zap,
  Copy,
  FolderOpen,
  Mail,
  Trash2,
  Tags,
  LayoutGrid,
  Rows3,
} from 'lucide-react';
import {
  RefreshIcon,
  TimerIcon,
  EyeIcon,
  EyeOffIcon,
  MoreVertIcon,
  AddIcon,
  SortIcon,
  ChevronDownIcon,
  ArrowDownwardIcon,
  ArrowUpwardIcon,
} from '../../components/icons/StudioIcons';
import type { AccountInfo } from '../../types';
import { StudioTooltip } from '../../components/StudioTooltip';
import { StudioButton } from '../../components/StudioButton';
import { StudioIconButton } from '../../components/StudioIconButton';
import { StudioGlassSurface } from '../../components/StudioGlassSurface';
import { StudioDropdownMenu, StudioDropdownMenuItem, StudioMenuSectionLabel, StudioMenuDivider } from './StudioMenu';
import { AccountTagSearchField } from './AccountTagSearchField';
import { AccountsSortMenuContent } from './AccountsSortMenu';
import { useTranslation } from '../../i18n';
import {
  AccountsSortDirection,
  AccountsSortMode,

  directionLabel,
  hasDisplayPreference,
  oppositeDirection,
  sortTabAwareChipLabel,
  type AccountModelTab,
} from './types';

/** 排序提示文案（1:1 对齐 CMP AccountsTopBar 内联 hint 分支） */
function buildSortHint(
  sortMode: AccountsSortMode,
  direction: AccountsSortDirection,
  modelTab: AccountModelTab,
  t: (key: never, params?: Record<string, string | number>) => string
): string {
  const isDesc = direction === 'DESC';
  switch (sortMode) {
    case 'DEFAULT':
      return t('accountsDefaultSortHint' as never, { descending: String(isDesc) } as never);
    case 'CLAUDE_PRIORITY':
      return t('accountsSortByClaudePriorityTooltip' as never, { descending: String(isDesc) } as never);
    case 'GEMINI_FIVE_HOUR_QUOTA_DESC':
    case 'GEMINI_WEEKLY_QUOTA_DESC':
      return modelTab === 'CLAUDE'
        ? t('accountsClaudeFieldSortHint' as never, { descending: String(isDesc), isQuota: 'true' } as never)
        : t('accountsGeminiFieldSortHint' as never, { descending: String(isDesc), isQuota: 'true' } as never);
    case 'GEMINI_FIVE_HOUR_RESET_ASC':
    case 'GEMINI_WEEKLY_RESET_ASC':
      return modelTab === 'CLAUDE'
        ? t('accountsClaudeFieldSortHint' as never, { descending: String(isDesc), isQuota: 'false' } as never)
        : t('accountsGeminiFieldSortHint' as never, { descending: String(isDesc), isQuota: 'false' } as never);
    case 'CLAUDE_AVAILABILITY':
      return t('accountsSortByClaudeAvailabilityTooltip' as never, { descending: String(isDesc) } as never);
    case 'EMAIL_ASC':
      return t('accountsSortByEmailAscTooltip' as never);
    default:
      return '';
  }
}

export interface AccountsTopBarProps {
  searchQuery: string;
  onSearchQueryChange: (query: string) => void;
  sortMode: AccountsSortMode;
  onSortModeChange: (mode: AccountsSortMode) => void;
  direction: AccountsSortDirection;
  onDirectionChange: (direction: AccountsSortDirection) => void;
  modelTab: AccountModelTab;
  onAddAccountClick: () => void;
  isRefreshingQuotas: boolean;
  onRefreshAllQuotas: () => void;
  quotaAutoRefreshEnabled: boolean;
  quotaActiveIntervalSeconds: number;
  quotaBackgroundIntervalSeconds: number;
  onOpenQuotaRefreshConfigDialog: () => void;
  isPrivacyMode: boolean;
  onTogglePrivacyMode: () => void;
  isCompactMode: boolean;
  onToggleCompactMode: () => void;
  accounts: AccountInfo[];
  allAvailableTags: string[];
  tagCounts: Record<string, number>;
  selectedTag: string | null;
  onSelectTag: (tag: string | null) => void;
  onManageTags: () => void;
  onOpenWakeDialog: () => void;
  isWakeRunning: boolean;
  wakeFinishedCount: number;
  wakeTotalCount: number;
  onOpenClaudeScreening?: () => void;
  isClaudeScreeningRunning?: boolean;
  claudeScreeningFinishedCount?: number;
  claudeScreeningTotalCount?: number;
  onCopyAllAccounts: () => void;
  onExportAccountsToFile: () => void;
  onCleanInvalidAccounts?: () => void;
  poolRelayContent?: React.ReactNode;
  isDark: boolean;
}

/**
 * 账号页顶栏（1:1 对齐 CMP `screens/AccountsTopBar.kt`）
 *
 * 第一行：搜索 + 标签筛选 + 排序胶囊（左） / 添加账号 + 辅助图标组（右）
 * 第二行：调度池看板（通过极细分割线过渡）
 */
export const AccountsTopBar: React.FC<AccountsTopBarProps> = ({
  searchQuery,
  onSearchQueryChange,
  sortMode,
  onSortModeChange,
  direction,
  onDirectionChange,
  modelTab,
  onAddAccountClick,
  isRefreshingQuotas,
  onRefreshAllQuotas,
  quotaAutoRefreshEnabled,
  quotaActiveIntervalSeconds,
  quotaBackgroundIntervalSeconds,
  onOpenQuotaRefreshConfigDialog,
  isPrivacyMode,
  onTogglePrivacyMode,
  isCompactMode,
  onToggleCompactMode,
  accounts,
  allAvailableTags,
  tagCounts,
  selectedTag,
  onSelectTag,
  onManageTags,
  onOpenWakeDialog,
  isWakeRunning,
  wakeFinishedCount,
  wakeTotalCount,
  onOpenClaudeScreening,
  isClaudeScreeningRunning = false,
  claudeScreeningFinishedCount = 0,
  claudeScreeningTotalCount = 0,
  onCopyAllAccounts,
  onExportAccountsToFile,
  onCleanInvalidAccounts,
  poolRelayContent,
  isDark,
}) => {
  const { t, s } = useTranslation();
  const [sortMenuOpen, setSortMenuOpen] = useState(false);
  const [moreMenuOpen, setMoreMenuOpen] = useState(false);

  const validAccountCount = useMemo(
    () => accounts.filter((a) => (a.tokens?.refresh_token || '').trim() !== '').length,
    [accounts]
  );

  const hasPreference = hasDisplayPreference(sortMode, direction, modelTab);
  const sortLabel = sortTabAwareChipLabel(
    sortMode,
    direction,
    s as unknown as Record<string, string>
  );
  const sortHint = buildSortHint(sortMode, direction, modelTab, t as never);
  const sortTooltip = [sortLabel, sortHint, t('accountsDisplayOnlyHint')]
    .filter((v) => v && v.trim() !== '')
    .join('\n');

  const reverseTooltip =
    sortMode === 'DEFAULT' || sortMode === 'CLAUDE_PRIORITY'
      ? direction === 'DESC'
        ? t('accountsDirectionDesc')
        : t('accountsDirectionAsc')
      : `${t('accountsDirectionSection')}: ${directionLabel(direction, t as unknown as Record<string, string>)} → ${directionLabel(oppositeDirection(direction), t as unknown as Record<string, string>)}`;

  const isAutoRefreshActive =
    quotaAutoRefreshEnabled &&
    (quotaActiveIntervalSeconds > 0 || quotaBackgroundIntervalSeconds > 0);

  const autoRefreshTooltip = quotaAutoRefreshEnabled
    ? t('accountsAutoRefreshTooltip', {
        activeSec: quotaActiveIntervalSeconds,
        bgMin: Math.floor(quotaBackgroundIntervalSeconds / 60),
      })
    : t('accountsAutoRefreshTooltip', { activeSec: 0, bgMin: 0 });

  const chipContainer = hasPreference
    ? 'var(--md-sys-color-primary-container, #E0F2FE)'
    : 'color-mix(in srgb, var(--md-sys-color-surface-variant, #F1F5F9) 40%, transparent)';
  const chipBorder = hasPreference
    ? 'var(--md-sys-color-primary, #0284C7)'
    : 'color-mix(in srgb, var(--md-sys-color-outline-variant, #CBD5E1) 50%, transparent)';
  const chipContent = hasPreference
    ? 'var(--md-sys-color-on-primary-container, #075985)'
    : 'var(--md-sys-color-on-surface, #0F172A)';
  const chipIcon = hasPreference
    ? 'var(--md-sys-color-on-primary-container, #075985)'
    : 'var(--studio-icon-base, #334155)';

  return (
    <StudioGlassSurface
      variant="card"
      className="w-full overflow-visible rounded-2xl border shadow-xs"
      style={{
        borderColor: isDark
          ? 'rgba(255, 255, 255, 0.1)'
          : 'color-mix(in srgb, var(--md-sys-color-outline-variant, #CBD5E1) 65%, transparent)',
      }}
    >
      {/* 第一行：检索工具栏 */}
      <div className="flex w-full items-center justify-between gap-3 px-4 py-2.5">
        {/* 左侧：搜索 + 排序胶囊 */}
        <div className="flex min-w-0 items-center gap-2">
          <AccountTagSearchField
            searchQuery={searchQuery}
            onSearchQueryChange={onSearchQueryChange}
            selectedTag={selectedTag}
            onSelectTag={onSelectTag}
            allAvailableTags={allAvailableTags}
            tagCounts={tagCounts}
            totalCount={accounts.length}
            onManageTags={onManageTags}
          />

          <div className="relative">
            <div
              className="flex h-9 max-w-[310px] items-center overflow-hidden rounded-md border"
              style={{ backgroundColor: chipContainer, borderColor: chipBorder }}
            >
              <StudioTooltip text={sortTooltip}>
                <button
                  type="button"
                  onClick={() => setSortMenuOpen(true)}
                  className="flex h-full cursor-pointer items-center gap-1.5 pl-2.5 pr-1.5"
                >
                  {sortMode === 'CLAUDE_AVAILABILITY' ? (
                    <span
                      className="h-3.5 w-3.5 shrink-0 rounded-full"
                      style={{ backgroundColor: 'var(--studio-brand-claude, #C2410C)' }}
                    />
                  ) : sortMode === 'EMAIL_ASC' ? (
                    <Mail size={16} style={{ color: chipIcon }} />
                  ) : (
                    <SortIcon size={16} style={{ color: chipIcon }} />
                  )}
                  <span
                    className="truncate text-[12px]"
                    style={{ color: chipContent, fontWeight: hasPreference ? 700 : 500 }}
                  >
                    {sortLabel}
                  </span>
                  <ChevronDownIcon size={12} style={{ color: chipIcon }} />
                </button>
              </StudioTooltip>

              <span
                className="h-4 w-px shrink-0"
                style={{
                  backgroundColor: `color-mix(in srgb, ${chipBorder} 65%, transparent)`,
                }}
              />

              <StudioTooltip text={reverseTooltip}>
                <button
                  type="button"
                  onClick={() => onDirectionChange(oppositeDirection(direction))}
                  className="flex h-full w-7 cursor-pointer items-center justify-center"
                >
                  {direction === 'ASC' ? (
                    <ArrowUpwardIcon size={14} style={{ color: chipIcon }} />
                  ) : (
                    <ArrowDownwardIcon size={14} style={{ color: chipIcon }} />
                  )}
                </button>
              </StudioTooltip>
            </div>

            <StudioDropdownMenu
              open={sortMenuOpen}
              onClose={() => setSortMenuOpen(false)}
              minWidth={260}
              maxHeight={600}
            >
              <AccountsSortMenuContent
                sortMode={sortMode}
                onSortModeChange={onSortModeChange}
                direction={direction}
                onDirectionChange={onDirectionChange}
                modelTab={modelTab}
              />
            </StudioDropdownMenu>
          </div>
        </div>

        {/* 右侧：添加账号 + 辅助图标组 */}
        <div className="flex shrink-0 items-center gap-2">
          <StudioTooltip text={t('accountsAddAccountTooltip')}>
            <StudioButton
              size="md"
              icon={<AddIcon size={16} />}
              onClick={onAddAccountClick}
            >
              {t('accountsAddAccount')}
            </StudioButton>
          </StudioTooltip>

          <div
            className="flex h-9 items-center gap-0.5 rounded-lg border px-1"
            style={{
              backgroundColor:
                'color-mix(in srgb, var(--md-sys-color-surface-variant, #F1F5F9) 40%, transparent)',
              borderColor:
                'color-mix(in srgb, var(--md-sys-color-outline-variant, #CBD5E1) 50%, transparent)',
            }}
          >
            {/* 1. 刷新全量配额 */}
            <StudioIconButton
              variant="text"
              size={36}
              disabled={isRefreshingQuotas}
              onClick={onRefreshAllQuotas}
              tooltip={t('accountsRefreshAllTooltip')}
              icon={
                <RefreshIcon
                  size={18}
                  className={isRefreshingQuotas ? 'animate-spin' : undefined}
                  style={{
                    color: isRefreshingQuotas
                      ? 'var(--md-sys-color-primary, #0284C7)'
                      : 'var(--studio-icon-base, #334155)',
                  }}
                />
              }
            />

            {/* 2. 配额自动刷新设置 */}
            <StudioIconButton
              variant="text"
              size={36}
              onClick={onOpenQuotaRefreshConfigDialog}
              tooltip={autoRefreshTooltip}
              icon={
                <TimerIcon
                  size={18}
                  style={{
                    color: isAutoRefreshActive
                      ? 'var(--md-sys-color-primary, #0284C7)'
                      : 'var(--studio-icon-base, #334155)',
                  }}
                />
              }
            />

            {/* 3. 视图模式切换：常规卡片 vs 精简模式 */}
            <StudioIconButton
              variant="text"
              size={36}
              onClick={onToggleCompactMode}
              tooltip={isCompactMode ? t('accountsViewModeNormalTooltip') : t('accountsViewModeCompactTooltip')}
              icon={
                isCompactMode ? (
                  <Rows3 size={18} style={{ color: 'var(--md-sys-color-primary, #0284C7)' }} />
                ) : (
                  <LayoutGrid size={18} style={{ color: 'var(--studio-icon-base, #334155)' }} />
                )
              }
            />

            {/* 4. 隐私脱敏开关 */}
            <StudioIconButton
              variant="text"
              size={36}
              onClick={onTogglePrivacyMode}
              tooltip={isPrivacyMode ? t('accountsPrivacyShowTooltip') : t('accountsPrivacyHideTooltip')}
              icon={
                isPrivacyMode ? (
                  <EyeOffIcon size={18} style={{ color: 'var(--md-sys-color-primary, #0284C7)' }} />
                ) : (
                  <EyeIcon size={18} style={{ color: 'var(--studio-icon-base, #334155)' }} />
                )
              }
            />

            {/* Claude 权限筛查后台运行指示器 */}
            {isClaudeScreeningRunning && (
              <StudioIconButton
                variant="text"
                size={36}
                onClick={() => onOpenClaudeScreening?.()}
                tooltip={t('accountsClaudeScreeningRunningTooltip', {
                  finished: claudeScreeningFinishedCount,
                  total: claudeScreeningTotalCount,
                })}
                className="border border-orange-500/30 bg-orange-500/10 text-orange-600 dark:text-orange-400"
                icon={<RefreshIcon size={16} className="animate-spin" />}
              />
            )}

            {/* 4. 更多操作 */}
            <div className="relative">
              <StudioIconButton
                variant="text"
                size={36}
                onClick={() => setMoreMenuOpen(true)}
                tooltip={
                  isWakeRunning
                    ? t('accountsWakeStatusRunning', {
                        current: wakeFinishedCount,
                        total: wakeTotalCount,
                      })
                    : t('accountsMoreActionsTooltip')
                }
                icon={
                  isWakeRunning ? (
                    <RefreshIcon size={16} className="animate-spin" style={{ color: 'var(--md-sys-color-primary, #0284C7)' }} />
                  ) : (
                    <MoreVertIcon
                      size={18}
                      style={{ color: 'var(--studio-icon-base, #334155)' }}
                    />
                  )
                }
              />

              <StudioDropdownMenu
                open={moreMenuOpen}
                onClose={() => setMoreMenuOpen(false)}
                align="right"
                minWidth={240}
              >
                <StudioDropdownMenuItem
                  text={t('accountsWakeTitle')}
                  leadingIcon={<Zap size={16} style={{ color: 'var(--md-sys-color-primary, #0284C7)' }} />}
                  trailingText={
                    isWakeRunning ? `${wakeFinishedCount}/${wakeTotalCount}` : null
                  }
                  onClick={() => {
                    setMoreMenuOpen(false);
                    onOpenWakeDialog();
                  }}
                />

                <StudioMenuDivider />
                <StudioMenuSectionLabel text={t('accountsExportSectionHeader')} />

                <StudioDropdownMenuItem
                  text={t('accountsExportCopyToClipboard')}
                  disabled={validAccountCount === 0}
                  trailingText={validAccountCount > 0 ? t('accountsExportCountBadge', { count: validAccountCount }) : null}
                  leadingIcon={<Copy size={16} />}
                  onClick={() => {
                    setMoreMenuOpen(false);
                    onCopyAllAccounts();
                  }}
                />

                <StudioDropdownMenuItem
                  text={t('accountsExportSaveJson')}
                  disabled={validAccountCount === 0}
                  leadingIcon={<FolderOpen size={16} />}
                  onClick={() => {
                    setMoreMenuOpen(false);
                    onExportAccountsToFile();
                  }}
                />

                <StudioMenuDivider />

                <StudioDropdownMenuItem
                  text={t('accountsTagManage') || '管理标签库'}
                  leadingIcon={<Tags size={16} />}
                  onClick={() => {
                    setMoreMenuOpen(false);
                    onManageTags();
                  }}
                />

                {onCleanInvalidAccounts && (
                  <StudioDropdownMenuItem
                    text="清理失效与过期账号"
                    isDestructive
                    leadingIcon={<Trash2 size={16} />}
                    onClick={() => {
                      setMoreMenuOpen(false);
                      onCleanInvalidAccounts();
                    }}
                  />
                )}
              </StudioDropdownMenu>
            </div>
          </div>
        </div>
      </div>

      {/* 第二行：调度池看板 (1:1 嵌合在一体化卡片内部，通过极细分割线过渡) */}
      {poolRelayContent && (
        <>
          <div
            className="h-px w-full"
            style={{
              backgroundColor: isDark
                ? 'rgba(255, 255, 255, 0.08)'
                : 'color-mix(in srgb, var(--md-sys-color-outline-variant, #CBD5E1) 50%, transparent)',
            }}
          />
          <div className="w-full">
            {poolRelayContent}
          </div>
        </>
      )}
    </StudioGlassSurface>
  );
};
