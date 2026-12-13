import React, { useRef, useState } from 'react';
import refresh from 'react-useanimations/lib/refresh';
import clock from 'react-useanimations/lib/clock';
import visibility from 'react-useanimations/lib/visibility';
import userPlus from 'react-useanimations/lib/userPlus';
import {
  Mail,
  SlidersHorizontal,
  UserPlus,
} from 'lucide-react';
import {
  RefreshIcon,
  TimerIcon,
  EyeIcon,
  EyeOffIcon, SortIcon,
  ChevronDownIcon,
  ArrowDownwardIcon,
  ArrowUpwardIcon
} from '../../../components/icons/StudioIcons';
import type { AccountInfo } from '../../../types';
import { StudioTooltip } from '../../../components/ui/StudioTooltip';
import { StudioIconButton } from '../../../components/ui/StudioIconButton';
import { StudioGlassSurface } from '../../../components/ui/StudioGlassSurface';
import { StudioDropdownMenu } from '../../../components/ui/StudioMenu';
import { AccountTagSearchField } from './AccountTagSearchField';
import { AccountsSortMenuContent } from './AccountsSortMenu';
import { AccountCardViewPopover } from './AccountCardViewPopover';
import {
  isAccountCardViewModified,
  type AccountCardViewConfig,
} from '../../../domain/quota/cardViewConfig';
import { formatQuotaInterval } from '../../../domain/quota/refreshInterval';
import { useTranslation, type TranslationContext } from '../../../i18n';
import {
  AccountsSortDirection,
  AccountsSortMode,

  directionLabel,
  hasDisplayPreference,
  oppositeDirection,
  sortTabAwareChipLabel,
  type AccountModelTab,
} from '../../../domain/quota/types';
import { renderMoreTrigger, renderMoreMenu } from './AccountMoreMenu';

/** 排序提示文案 */
function buildSortHint(
  sortMode: AccountsSortMode,
  direction: AccountsSortDirection,
  modelTab: AccountModelTab,
  t: TranslationContext['t']
): string {
  const isDesc = direction === 'DESC';
  switch (sortMode) {
    case 'DEFAULT':
      return t('accountsDefaultSortHint', { descending: String(isDesc) });
    case 'CLAUDE_PRIORITY':
      return t('accountsSortByClaudePriorityTooltip', { descending: String(isDesc) });
    case 'GEMINI_FIVE_HOUR_QUOTA_DESC':
    case 'GEMINI_WEEKLY_QUOTA_DESC':
      return modelTab === 'CLAUDE'
        ? t('accountsClaudeFieldSortHint', { descending: String(isDesc), isQuota: 'true' })
        : t('accountsGeminiFieldSortHint', { descending: String(isDesc), isQuota: 'true' });
    case 'GEMINI_FIVE_HOUR_RESET_ASC':
    case 'GEMINI_WEEKLY_RESET_ASC':
      return modelTab === 'CLAUDE'
        ? t('accountsClaudeFieldSortHint', { descending: String(isDesc), isQuota: 'false' })
        : t('accountsGeminiFieldSortHint', { descending: String(isDesc), isQuota: 'false' });
    case 'CLAUDE_AVAILABILITY':
      return t('accountsSortByClaudeAvailabilityTooltip', { descending: String(isDesc) });
    case 'EMAIL_ASC':
      return t('accountsSortByEmailAscTooltip');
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
  cardViewConfig: AccountCardViewConfig;
  onUpdateCardViewConfig: (patch: Partial<AccountCardViewConfig>) => void;
  onResetCardViewConfig: () => void;
  isDebugMode: boolean;
  accounts: AccountInfo[];
  allAvailableTags: string[];
  tagCounts: Record<string, number>;
  selectedTag: string | null;
  onSelectTag: (tag: string | null) => void;
  onManageTags: () => void;
  onOpenQuickLinks?: () => void;
  onOpenWakeDialog: () => void;
  isWakeRunning: boolean;
  wakeFinishedCount: number;
  wakeTotalCount: number;
  onOpenClaudeScreening?: () => void;
  isClaudeScreeningRunning?: boolean;
  claudeScreeningFinishedCount?: number;
  claudeScreeningTotalCount?: number;
  exportAccountCount: number;
  onCopyAllAccounts: () => void;
  onExportAccountsToFile: () => void;
  onCleanInvalidAccounts?: () => void;
  poolRelayContent?: React.ReactNode;
  isDark: boolean;
}

/**
 * 账号页顶栏
 *
 * 第一行：搜索 + 标签筛选 + 排序胶囊（左） / 添加账号 + 辅助图标组（右）
 * 第二行：调度池看板（通过极细分割线过渡）
 */
export const AccountsTopBar: React.FC<AccountsTopBarProps> = (props) => {
  const { isDark, poolRelayContent } = props;

  const toolbarState = useToolbarState(props);

  return (
    <div ref={toolbarState.toolbarRef} className="@container w-full">
      <StudioGlassSurface
        className="w-full overflow-visible rounded-2xl border shadow-xs"
        style={{
          borderColor: isDark
            ? 'rgba(255, 255, 255, 0.1)'
            : 'color-mix(in srgb, var(--md-sys-color-outline-variant) 65%, transparent)',
        }}
      >
        {/* 第一行：检索工具栏 */}
        <div className="flex w-full items-center justify-between gap-2.5 px-4 py-2.5">
          {/* 左侧：搜索 + 排序胶囊 */}
          {renderAccountSearch(props, toolbarState)}

          {/* 右侧：操作图标组 */}
          <div className="flex shrink-0 items-center">
            <div
              className="flex h-9 items-center gap-0.5 rounded-lg border px-1"
              style={{
                backgroundColor:
                  'color-mix(in srgb, var(--md-sys-color-surface-variant) 40%, transparent)',
                borderColor:
                  'color-mix(in srgb, var(--md-sys-color-outline-variant) 50%, transparent)',
              }}
            >
              {renderRefreshTools(props, toolbarState)}
              <span
                aria-hidden="true"
                className="mx-0.5 h-3.5 w-px shrink-0"
                style={{ backgroundColor: 'color-mix(in srgb, var(--md-sys-color-outline-variant) 52%, transparent)' }}
              />
              {renderVisibilityTools(props, toolbarState)}
              <span
                aria-hidden="true"
                className="mx-0.5 h-3.5 w-px shrink-0"
                style={{ backgroundColor: 'color-mix(in srgb, var(--md-sys-color-outline-variant) 52%, transparent)' }}
              />

              {/* 5. 更多操作 */}
              <div className="relative">
                {renderMoreTrigger(props, toolbarState)}

                {renderMoreMenu(props, toolbarState)}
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
                  : 'color-mix(in srgb, var(--md-sys-color-outline-variant) 50%, transparent)',
              }}
            />
            <div className="w-full">
              {poolRelayContent}
            </div>
          </>
        )}
      </StudioGlassSurface>
    </div>
  );
};

export function useToolbarState(
  { exportAccountCount, sortMode, direction, modelTab, quotaAutoRefreshEnabled,
    quotaActiveIntervalSeconds, quotaBackgroundIntervalSeconds }: AccountsTopBarProps
) {
  const { t, s } = useTranslation();
  const [sortMenuOpen, setSortMenuOpen] = useState(false);
  const [moreMenuOpen, setMoreMenuOpen] = useState(false);
  const [cardViewOpen, setCardViewOpen] = useState(false);
  const cardViewTriggerRef = useRef<HTMLButtonElement | null>(null);
  const toolbarRef = useRef<HTMLDivElement | null>(null);

  const validAccountCount = exportAccountCount;

  const hasPreference = hasDisplayPreference(sortMode, direction, modelTab);
  const sortLabel = sortTabAwareChipLabel(sortMode, direction, s);
  const sortHint = buildSortHint(sortMode, direction, modelTab, t);
  const sortTooltip = [sortLabel, sortHint, t('accountsDisplayOnlyHint')]
    .filter((v) => v && v.trim() !== '')
    .join('\n');

  const reverseTooltip =
    sortMode === 'DEFAULT' || sortMode === 'CLAUDE_PRIORITY'
      ? t('accountsRoutingDirectionHint')
      : `${t('accountsDirectionSection')}: ${directionLabel(direction, s)} → ${directionLabel(oppositeDirection(direction), s)}`;

  const isAutoRefreshActive =
    quotaAutoRefreshEnabled &&
    (quotaActiveIntervalSeconds > 0 || quotaBackgroundIntervalSeconds > 0);

  const autoRefreshTooltip = isAutoRefreshActive
    ? t('accountsAutoRefreshActiveTooltip', {
      activeDesc: formatQuotaInterval(quotaActiveIntervalSeconds, s),
      bgDesc: formatQuotaInterval(quotaBackgroundIntervalSeconds, s),
    })
    : t('accountsAutoRefreshDisabledTooltip');

  const chipContainer = hasPreference
    ? 'var(--md-sys-color-primary-container)'
    : 'color-mix(in srgb, var(--md-sys-color-surface-variant) 40%, transparent)';
  const chipBorder = hasPreference
    ? 'var(--md-sys-color-primary)'
    : 'color-mix(in srgb, var(--md-sys-color-outline-variant) 50%, transparent)';
  const chipContent = hasPreference
    ? 'var(--md-sys-color-on-primary-container)'
    : 'var(--md-sys-color-on-surface)';
  const chipIcon = hasPreference
    ? 'var(--md-sys-color-on-primary-container)'
    : 'var(--studio-icon-base)';
  return {
    chipContainer, chipBorder, sortTooltip, setSortMenuOpen, chipIcon, chipContent, hasPreference,
    sortLabel, reverseTooltip, sortMenuOpen, t, autoRefreshTooltip, isAutoRefreshActive,
    setMoreMenuOpen, moreMenuOpen, validAccountCount,
    cardViewOpen, setCardViewOpen, cardViewTriggerRef, toolbarRef,
  };
}

function renderAccountSearch(
  { searchQuery, onSearchQueryChange, selectedTag, onSelectTag, allAvailableTags, tagCounts, accounts,
    onManageTags, sortMode, onDirectionChange, direction, onSortModeChange, modelTab }: AccountsTopBarProps,
  { chipContainer, chipBorder, sortTooltip, setSortMenuOpen, chipIcon, chipContent, hasPreference,
    sortLabel, reverseTooltip, sortMenuOpen }: ReturnType<typeof useToolbarState>
) {
  return (
    <div className="flex min-w-0 flex-1 items-center gap-2">
      <AccountTagSearchField
        searchQuery={searchQuery}
        onSearchQueryChange={onSearchQueryChange}
        selectedTag={selectedTag}
        onSelectTag={onSelectTag}
        allAvailableTags={allAvailableTags}
        tagCounts={tagCounts}
        totalCount={accounts.length}
        onManageTags={onManageTags}
        height={36}
        className="flex-1"
      />

      <div className="relative">
        <div
          className="flex h-9 max-w-[340px] items-center overflow-hidden rounded-md border"
          style={{ backgroundColor: chipContainer, borderColor: chipBorder }}
        >
          <StudioTooltip text={sortTooltip} className="h-full">
            <button
              type="button"
              onClick={() => setSortMenuOpen(true)}
              className="flex h-full cursor-pointer items-center gap-1.5 pl-2.5 pr-2 transition-colors hover:bg-[color-mix(in_srgb,var(--md-sys-color-on-surface)_6%,transparent)]"
            >
              {sortMode === 'CLAUDE_AVAILABILITY' ? (
                <span
                  className="h-3.5 w-3.5 shrink-0 rounded-full"
                  style={{ backgroundColor: 'var(--studio-brand-claude)' }}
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
              backgroundColor: `color-mix(in srgb, ${chipBorder} 55%, transparent)`,
            }}
          />

          <StudioTooltip text={reverseTooltip} className="h-full">
            <button
              type="button"
              onClick={() => onDirectionChange(oppositeDirection(direction))}
              className="flex h-full w-8 cursor-pointer items-center justify-center transition-colors hover:bg-[color-mix(in_srgb,var(--md-sys-color-on-surface)_6%,transparent)]"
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
  );
}

function renderRefreshTools(
  { onAddAccountClick, isRefreshingQuotas, onRefreshAllQuotas, onOpenQuotaRefreshConfigDialog }: AccountsTopBarProps,
  { t, autoRefreshTooltip, isAutoRefreshActive }: ReturnType<typeof useToolbarState>
) {
  return (
    <>
      {/* 1. 添加账号 */}
      <StudioIconButton
        variant="text"
        size={36}
        onClick={onAddAccountClick}
        tooltip={t('accountsAddAccountTooltip')}
        animation={userPlus}
        interaction="hover"
        strokeColor="var(--md-sys-color-primary)"
        icon={
          <UserPlus
            size={18}
            style={{ color: 'var(--md-sys-color-primary)' }}
          />
        }
      />

      {/* 2. 刷新全量配额 */}
      <StudioIconButton
        variant="text"
        size={36}
        disabled={isRefreshingQuotas}
        onClick={onRefreshAllQuotas}
        tooltip={t('accountsRefreshAllTooltip')}
        animation={refresh}
        playing={isRefreshingQuotas}
        strokeColor={
          isRefreshingQuotas
            ? 'var(--md-sys-color-primary)'
            : 'var(--studio-icon-base)'
        }
        icon={
          <RefreshIcon
            size={18}
            className={isRefreshingQuotas ? 'animate-spin' : undefined}
            style={{
              color: isRefreshingQuotas
                ? 'var(--md-sys-color-primary)'
                : 'var(--studio-icon-base)',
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
        animation={clock}
        strokeColor={
          isAutoRefreshActive
            ? 'var(--md-sys-color-primary)'
            : 'var(--studio-icon-base)'
        }
        icon={
          <TimerIcon
            size={18}
            style={{
              color: isAutoRefreshActive
                ? 'var(--md-sys-color-primary)'
                : 'var(--studio-icon-base)',
            }}
          />
        }
      />
    </>
  );
}

function renderVisibilityTools(
  {
    cardViewConfig, onUpdateCardViewConfig, onResetCardViewConfig, isDebugMode, isDark,
    onTogglePrivacyMode, isPrivacyMode,
    isClaudeScreeningRunning = false, onOpenClaudeScreening, claudeScreeningFinishedCount = 0,
    claudeScreeningTotalCount = 0,
  }: AccountsTopBarProps,
  { t, cardViewOpen, setCardViewOpen, cardViewTriggerRef, toolbarRef }: ReturnType<typeof useToolbarState>,
) {
  const isCustomized = isAccountCardViewModified(cardViewConfig, isDebugMode);
  const highlightTrigger = cardViewOpen || isCustomized;
  return (
    <>
      {/* 3. 灵活配置卡片显示入口（@container 窄宽自动收折为纯图标+蓝点） */}
      <StudioTooltip text={cardViewOpen ? '' : t('accountsCardViewTooltip')}>
        <button
          ref={cardViewTriggerRef}
          type="button"
          aria-label={t('accountsCardViewTooltip')}
          aria-haspopup="dialog"
          aria-expanded={cardViewOpen}
          onClick={() => setCardViewOpen((prev) => !prev)}
          className="relative flex h-7 w-7.5 cursor-pointer items-center justify-center gap-1 rounded-[7px] border px-0 text-[12px] transition-[background-color,border-color,color,transform] duration-150 active:scale-[0.97] @[820px]:w-auto @[820px]:px-2"
          style={{
            backgroundColor: highlightTrigger
              ? 'color-mix(in srgb, var(--md-sys-color-primary-container) 88%, transparent)'
              : 'transparent',
            borderColor: highlightTrigger
              ? 'color-mix(in srgb, var(--md-sys-color-primary) 38%, transparent)'
              : 'transparent',
            color: highlightTrigger
              ? 'var(--md-sys-color-on-primary-container)'
              : 'var(--studio-icon-base)',
            fontWeight: highlightTrigger ? 600 : 500,
          }}
        >
          <SlidersHorizontal size={15} className="shrink-0" />
          <span className="hidden whitespace-nowrap @[820px]:inline">{t('accountsCardViewButton')}</span>
          {isCustomized && (
            <span
              aria-hidden="true"
              className="absolute right-0.5 top-0.5 h-[5px] w-[5px] shrink-0 rounded-full @[820px]:static"
              style={{ backgroundColor: 'var(--studio-text-accent)' }}
            />
          )}
          <ChevronDownIcon size={11} className="hidden shrink-0 @[820px]:inline" />
        </button>
      </StudioTooltip>

      <AccountCardViewPopover
        open={cardViewOpen}
        onClose={() => setCardViewOpen(false)}
        triggerRef={cardViewTriggerRef}
        toolbarRef={toolbarRef}
        config={cardViewConfig}
        isDebugMode={isDebugMode}
        isDark={isDark}
        onUpdateConfig={onUpdateCardViewConfig}
        onResetConfig={onResetCardViewConfig}
      />

      {/* 4. 隐私脱敏开关 */}
      <StudioIconButton
        variant="text"
        size={32}
        onClick={onTogglePrivacyMode}
        tooltip={isPrivacyMode ? t('accountsPrivacyShowTooltip') : t('accountsPrivacyHideTooltip')}
        animation={visibility}
        interaction="click-toggle"
        active={isPrivacyMode}
        strokeColor={
          isPrivacyMode
            ? 'var(--md-sys-color-primary)'
            : 'var(--studio-icon-base)'
        }
        icon={
          isPrivacyMode ? (
            <EyeOffIcon size={17} style={{ color: 'var(--md-sys-color-primary)' }} />
          ) : (
            <EyeIcon size={17} style={{ color: 'var(--studio-icon-base)' }} />
          )
        }
      />

      {/* Claude 权限筛查后台运行指示器 */}
      {isClaudeScreeningRunning && (
        <StudioIconButton
          variant="text"
          size={32}
          onClick={() => onOpenClaudeScreening?.()}
          tooltip={t('accountsClaudeScreeningRunningTooltip', {
            finished: claudeScreeningFinishedCount,
            total: claudeScreeningTotalCount,
          })}
          className="border studio-badge-active"
          animation={refresh}
          playing={true}
          strokeColor="var(--studio-badge-active-fg)"
          icon={<RefreshIcon size={16} className="animate-spin" style={{ color: 'var(--studio-badge-active-fg)' }} />}
        />
      )}
    </>
  );
}
