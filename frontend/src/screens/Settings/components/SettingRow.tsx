import React from 'react';
import { clsx } from 'clsx';
import { twMerge } from 'tailwind-merge';

export interface SettingRowProps {
  /** 行首图标（1:1 对齐 CMP `icon: ImageVector`，默认 primary 着色，18px）。 */
  icon: React.ReactNode;
  /** 主标题（CMP `title`）。 */
  title: React.ReactNode;
  /** 副标题说明（CMP `description`）。 */
  description?: React.ReactNode;
  /** 右侧控件区（CMP `content: @Composable () -> Unit`）。 */
  children?: React.ReactNode;
  /** 控件区下方错误文案（CMP `portError` 等内联报错槽位）。 */
  error?: React.ReactNode;
  /** 图标着色覆盖，默认 `--md-sys-color-primary`。 */
  iconColor?: string;
  className?: string;
}

/**
 * 设置行（1:1 对齐 CMP `screens/settings/SettingRow.kt`）。
 *
 * 布局契约：
 * - 外层 `Row`：`SpaceBetween` 主轴 + 垂直居中，占满宽度；
 * - 左侧信息块：`weight(1f, fill=false)` + `widthIn(min = 220.dp)`，
 *   图标与文案间距 `AppTokens.Spacing.md`（16px）；
 * - 文案两行间距 2px：标题 `titleSmall`，说明 `bodySmall` + `onSurfaceVariant`；
 * - 中间 16px 间隔，右侧渲染控件。
 */
export const SettingRow: React.FC<SettingRowProps> = ({
  icon,
  title,
  description,
  children,
  error,
  iconColor,
  className,
}) => (
  <div className={twMerge(clsx('w-full', className))}>
    <div className="flex w-full items-center justify-between gap-4">
      <div className="flex min-w-[220px] flex-1 items-center gap-4">
        <span
          className="shrink-0"
          style={{ color: iconColor ?? 'var(--md-sys-color-primary, #0284C7)' }}
        >
          {icon}
        </span>
        <div className="flex flex-col gap-0.5">
          <span className="text-[13px] font-semibold leading-tight text-[var(--md-sys-color-on-surface)]">
            {title}
          </span>
          {description !== undefined && description !== null && description !== '' && (
            <span className="text-[11px] leading-snug text-[var(--md-sys-color-on-surface-variant)]">
              {description}
            </span>
          )}
        </div>
      </div>
      {children !== undefined && (
        <div className="flex shrink-0 items-center justify-end">{children}</div>
      )}
    </div>
    {error !== undefined && error !== null && error !== '' && (
      <p className="mt-1 pl-[34px] text-[11px] leading-snug text-[var(--md-sys-color-error)]">
        {error}
      </p>
    )}
  </div>
);

export interface SettingsCardTitleProps {
  icon: React.ReactNode;
  title: React.ReactNode;
}

/**
 * 卡片标题（1:1 对齐 CMP `screens/settings/SettingRow.kt::SettingsCardTitle`）。
 *
 * 图标 18px primary 着色 + 标题 `titleMedium`，间距 `AppTokens.Spacing.sm`（8px）。
 */
export const SettingsCardTitle: React.FC<SettingsCardTitleProps> = ({ icon, title }) => (
  <div className="flex items-center gap-2">
    <span className="shrink-0" style={{ color: 'var(--md-sys-color-primary, #0284C7)' }}>
      {icon}
    </span>
    <span className="text-sm font-semibold text-[var(--md-sys-color-on-surface)]">{title}</span>
  </div>
);

export interface SettingsCardProps {
  title: React.ReactNode;
  icon: React.ReactNode;
  children: React.ReactNode;
  /** 标题栏右侧附加内容（CMP 各 Section 中 header 行内动作）。 */
  trailing?: React.ReactNode;
  className?: string;
}

/**
 * 设置卡片容器（1:1 对齐 CMP `StudioCard` + 各 Section 的统一内边距）。
 *
 * 内边距：横向 `AppTokens.Spacing.card`（20px）、纵向 `Spacing.md`（16px）；
 * 标题下方 2px + 1px 分隔线（`outlineVariant` 70% 透明度）。
 */
export const SettingsCard: React.FC<SettingsCardProps> = ({
  title,
  icon,
  children,
  trailing,
  className,
}) => (
  <section
    className={twMerge(
      clsx(
        'w-full rounded-2xl border border-[var(--md-sys-color-outline-variant)]',
        'bg-[var(--md-sys-color-surface)] shadow-xs',
        className
      )
    )}
  >
    <div className="flex flex-col gap-1 px-5 py-4">
      <div className="flex items-center justify-between gap-3">
        <SettingsCardTitle icon={icon} title={title} />
        {trailing}
      </div>
      <div className="h-0.5" />
      <div
        className="h-px w-full"
        style={{ backgroundColor: 'color-mix(in srgb, var(--md-sys-color-outline-variant) 70%, transparent)' }}
      />
      <div className="flex flex-col gap-1 pt-1">{children}</div>
    </div>
  </section>
);

/** 卡片内分隔线（CMP `HorizontalDivider(color = outlineVariant.copy(alpha = 0.7f))`）。 */
export const SettingsDivider: React.FC<{ className?: string }> = ({ className }) => (
  <div
    className={twMerge(clsx('my-1 h-px w-full', className))}
    style={{ backgroundColor: 'color-mix(in srgb, var(--md-sys-color-outline-variant) 70%, transparent)' }}
  />
);
