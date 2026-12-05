import React, { useState } from 'react';
import { ChevronDown, SlidersHorizontal } from 'lucide-react';
import {
  StudioDropdownMenu,
  StudioDropdownMenuItem,
  StudioMenuDivider,
  StudioMenuSectionLabel,
} from '../ui/StudioMenu';
import type { ActivityListDensity, ActivityListMode } from '../../domain/activity/activityCluster';

import type { I18nDictionary } from '../../i18n';

export interface ActivityViewMenuButtonProps {
  density: ActivityListDensity;
  onDensityChange: (density: ActivityListDensity) => void;
  listMode: ActivityListMode;
  onListModeChange: (mode: ActivityListMode) => void;
  en?: boolean;
  align?: 'left' | 'right';
  s: Pick<I18nDictionary,
      'activityViewLabel' | 'activityViewDensityLabel' | 'activityViewModeLabel' |
      'activityDensityCompact' | 'activityDensityDetailed' | 'activityModeCluster' | 'activityModeTimeline'>;
}

/**
 * 调用记录列表视图设置按钮（方案 3 统一下拉面板）：
 * 收纳低频调整的「展示密度（精简 / 完整）」与「列表组织（按会话 / 时间流水）」，
 * 支持连续点选、点击外部与 Esc 自动收起。
 */
export const ActivityViewMenuButton: React.FC<ActivityViewMenuButtonProps> = ({
  density,
  onDensityChange,
  listMode,
  onListModeChange,
  en = false,
  align = 'left',
  s,
}) => {
  const [open, setOpen] = useState(false);

  const viewLabel = s.activityViewLabel || (en ? 'View' : '视图');
  const densityLabel =
    density === 'compact'
      ? (s.activityDensityCompact || (en ? 'Compact' : '精简'))
      : (s.activityDensityDetailed || (en ? 'Detailed' : '完整'));
  const modeLabel =
    listMode === 'cluster'
      ? (s.activityModeCluster || (en ? 'Sessions' : '按会话'))
      : (s.activityModeTimeline || (en ? 'Timeline' : '时间流水'));

  return (
    <div className="relative inline-flex shrink-0">
      <button
        type="button"
        aria-haspopup="menu"
        aria-expanded={open}
        onClick={() => setOpen((prev) => !prev)}
        className={`flex h-8 items-center gap-1.5 rounded-xl border px-2.5 text-xs transition-colors cursor-pointer whitespace-nowrap ${
          open
            ? 'border-[color-mix(in_srgb,var(--md-sys-color-primary)_48%,transparent)] bg-[color-mix(in_srgb,var(--md-sys-color-primary)_8%,var(--md-sys-color-surface))] text-[var(--studio-text-accent)]'
            : 'border-[var(--md-sys-color-outline-variant)] bg-[var(--md-sys-color-surface)] text-[var(--studio-text-secondary)] hover:text-[var(--studio-text-primary)] hover:bg-[var(--md-sys-color-surface-variant)]/55'
        }`}
      >
        <SlidersHorizontal size={13} className="shrink-0" />
        <span>
          {viewLabel}
          {en ? ': ' : '：'}
          <strong className="font-semibold text-[var(--studio-text-primary)]">
            {densityLabel} · {modeLabel}
          </strong>
        </span>
        <ChevronDown
          size={12}
          className={`shrink-0 opacity-70 transition-transform duration-150 ${open ? 'rotate-180' : ''}`}
        />
      </button>

      <StudioDropdownMenu
        open={open}
        onClose={() => setOpen(false)}
        align={align}
        minWidth={208}
      >
        <StudioMenuSectionLabel
          text={s.activityViewDensityLabel || (en ? 'Density' : '展示密度')}
        />
        <StudioDropdownMenuItem
          text={s.activityDensityCompact || (en ? 'Compact' : '精简')}
          isSelected={density === 'compact'}
          showCheckSlot
          onClick={() => onDensityChange('compact')}
        />
        <StudioDropdownMenuItem
          text={s.activityDensityDetailed || (en ? 'Detailed' : '完整')}
          isSelected={density === 'detailed'}
          showCheckSlot
          onClick={() => onDensityChange('detailed')}
        />
        <StudioMenuDivider />
        <StudioMenuSectionLabel
          text={s.activityViewModeLabel || (en ? 'Layout' : '列表组织')}
        />
        <StudioDropdownMenuItem
          text={s.activityModeCluster || (en ? 'Sessions' : '按会话')}
          isSelected={listMode === 'cluster'}
          showCheckSlot
          onClick={() => onListModeChange('cluster')}
        />
        <StudioDropdownMenuItem
          text={s.activityModeTimeline || (en ? 'Timeline' : '时间流水')}
          isSelected={listMode === 'timeline'}
          showCheckSlot
          onClick={() => onListModeChange('timeline')}
        />
      </StudioDropdownMenu>
    </div>
  );
};
