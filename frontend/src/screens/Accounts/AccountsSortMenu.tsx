import React from 'react';
import { ArrowUp, ArrowDown } from 'lucide-react';
import { useTranslation } from '../../i18n';
import { StudioMenuSectionLabel, StudioMenuDivider, StudioDropdownMenuItem } from '../../components/StudioMenu';
import { StudioSegmented } from '../../components/StudioSegmented';
import {
  AccountsSortDirection,
  AccountsSortMode,
  SORT_MODE_DEFAULT_DIRECTION,
  directionLabel,
  sortTabAwareFieldLabel,
  type AccountModelTab,
} from './types';

/**
 * 排序菜单内容（1:1 对齐 CMP `screens/AccountsSortMenu.kt::AccountsSortMenuContent`）
 *
 * 三个分组：智能调度 / 配额余量与重置 / 账号属性，末尾为排序方向分段切换。
 */
export interface AccountsSortMenuProps {
  sortMode: AccountsSortMode;
  onSortModeChange: (mode: AccountsSortMode) => void;
  direction: AccountsSortDirection;
  onDirectionChange: (direction: AccountsSortDirection) => void;
  modelTab: AccountModelTab;
}

export const AccountsSortMenuContent: React.FC<AccountsSortMenuProps> = ({
  sortMode,
  onSortModeChange,
  direction,
  onDirectionChange,
  modelTab,
}) => {
  const { t, s } = useTranslation();

  const smartModes: AccountsSortMode[] =
    modelTab === 'CLAUDE'
      ? ['CLAUDE_PRIORITY', 'CLAUDE_AVAILABILITY']
      : ['DEFAULT'];

  const quotaModes: AccountsSortMode[] = [
    'GEMINI_FIVE_HOUR_QUOTA_DESC',
    'GEMINI_WEEKLY_QUOTA_DESC',
    'GEMINI_FIVE_HOUR_RESET_ASC',
    'GEMINI_WEEKLY_RESET_ASC',
  ];

  const basicModes: AccountsSortMode[] = ['EMAIL_ASC'];

  const renderMode = (mode: AccountsSortMode) => (
    <StudioDropdownMenuItem
      key={mode}
      text={sortTabAwareFieldLabel(mode, s as unknown as Record<string, string>)}
      isSelected={sortMode === mode}
      showCheckSlot
      onClick={() => onSortModeChange(mode)}
    />
  );

  return (
    <div className="flex flex-col py-0.5">
      {/* 1. 智能调度 */}
      <StudioMenuSectionLabel text={t('accountsSortSectionSmart')} />
      {smartModes.map(renderMode)}

      <StudioMenuDivider className="my-0.5" />

      {/* 2. 配额余量与重置 */}
      <StudioMenuSectionLabel text={t('accountsSortSectionQuota')} />
      {quotaModes.map(renderMode)}

      <StudioMenuDivider className="my-0.5" />

      {/* 3. 账号属性 */}
      <StudioMenuSectionLabel text={t('accountsSortSectionBasic')} />
      {basicModes.map(renderMode)}

      <StudioMenuDivider className="my-0.5" />

      {/* 4. 排序方向 */}
      <StudioMenuSectionLabel text={t('accountsDirectionSection')} />
      <div className="px-2 pt-0.5" title={sortMode === 'DEFAULT' || sortMode === 'CLAUDE_PRIORITY' ? t('accountsRoutingDirectionHint') : undefined}>
        <StudioSegmented<AccountsSortDirection>
          size="xs"
          equalWidth
          value={direction}
          onChange={onDirectionChange}
          options={[
            {
              value: 'ASC',
              label: directionLabel('ASC', s as unknown as Record<string, string>),
              icon: <ArrowUp size={13} />,
            },
            {
              value: 'DESC',
              label: directionLabel('DESC', s as unknown as Record<string, string>),
              icon: <ArrowDown size={13} />,
            },
          ]}
        />
      </div>
    </div>
  );
};

/** 排序模式默认方向（供顶栏快速反转判断使用） */
export { SORT_MODE_DEFAULT_DIRECTION };
