import React from 'react';
import { clsx } from 'clsx';
import { twMerge } from 'tailwind-merge';

const HAIRLINE_COLOR = 'color-mix(in srgb, var(--md-sys-color-outline-variant) 55%, transparent)';
const PANEL_BORDER_COLOR = 'color-mix(in srgb, var(--md-sys-color-outline-variant) 75%, transparent)';

interface SettingsPanelProps {
  /** 分区标题。 */
  title: React.ReactNode;
  /** 可选简短副标题（位于标题右侧或下方，不占用左侧空间）。 */
  subtitle?: React.ReactNode;
  /** 标题左侧图标。 */
  icon?: React.ReactNode;
  /** 标题栏右侧附属内容（如实时预览胶囊、模式分段器或操作按钮）。 */
  trailing?: React.ReactNode;
  children: React.ReactNode;
  className?: string;
  bodyClassName?: string;
}

/**
 * 全宽设置面板：无左侧空栏，标题栏承载分区标识与快捷控件，内部自由编排流式对称网格。
 */
export const SettingsPanel: React.FC<SettingsPanelProps> = ({
  title,
  subtitle,
  icon,
  trailing,
  children,
  className,
  bodyClassName,
}) => (
  <section
    className={twMerge(
      clsx(
        'flex w-full flex-col overflow-hidden rounded-2xl border bg-[var(--md-sys-color-surface)]',
        className,
      ),
    )}
    style={{ borderColor: PANEL_BORDER_COLOR }}
  >
    <header
      className="flex flex-wrap items-center justify-between gap-x-4 gap-y-2 border-b px-5 py-3.5"
      style={{ borderColor: HAIRLINE_COLOR }}
    >
      <div className="flex min-w-0 flex-wrap items-center gap-x-2.5 gap-y-0.5">
        {icon && (
          <span
            className="flex h-6 w-6 shrink-0 items-center justify-center rounded-lg"
            style={{
              backgroundColor: 'color-mix(in srgb, var(--md-sys-color-primary) 10%, transparent)',
              color: 'var(--md-sys-color-primary)',
            }}
          >
            {icon}
          </span>
        )}
        <h2 className="text-[14px] font-semibold tracking-tight text-[var(--studio-text-primary)]">
          {title}
        </h2>
        {subtitle !== undefined && subtitle !== null && subtitle !== '' && (
          <span className="text-[12px] text-[var(--md-sys-color-on-surface-variant)]">
            {subtitle}
          </span>
        )}
      </div>
      {trailing && <div className="ml-auto flex max-w-full shrink-0 items-center">{trailing}</div>}
    </header>
    <div className={twMerge(clsx('flex flex-1 flex-col p-5', bodyClassName))}>{children}</div>
  </section>
);

interface SettingTileProps {
  icon?: React.ReactNode;
  title: React.ReactNode;
  description?: React.ReactNode;
  children?: React.ReactNode;
  /** inline：左右排布（适合 2 列宽格）；stacked：顶行标题+控件、底行整宽说明（适合 4 列流式格）。 */
  layout?: 'inline' | 'stacked';
  /** 开启或强调态时的轻底色高亮。 */
  active?: boolean;
  /** 禁用时的柔和降噪态。 */
  disabled?: boolean;
  className?: string;
}

/**
 * 等高流式网格单元格：无生硬外框，以微底色在全宽面板内划分清晰槽位。
 */
export const SettingTile: React.FC<SettingTileProps> = ({
  icon,
  title,
  description,
  children,
  layout = 'inline',
  active = false,
  disabled = false,
  className,
}) => {
  const surfaceStyle = {
    backgroundColor: active
      ? 'color-mix(in srgb, var(--md-sys-color-primary-container) 30%, var(--md-sys-color-surface))'
      : 'color-mix(in srgb, var(--md-sys-color-surface-variant) 42%, var(--md-sys-color-surface))',
    borderColor: active
      ? 'color-mix(in srgb, var(--md-sys-color-primary) 34%, transparent)'
      : 'transparent',
  };
  const iconColor = active ? 'var(--md-sys-color-primary)' : 'var(--md-sys-color-on-surface-variant)';

  if (layout === 'stacked') {
    return (
      <div
        className={twMerge(
          clsx(
            'flex h-full min-w-0 flex-col justify-between gap-2 rounded-xl border px-3.5 py-3',
            'transition-[background-color,border-color,opacity] duration-200 ease-[cubic-bezier(0.22,1,0.36,1)]',
            disabled && 'opacity-50 pointer-events-none',
            className,
          ),
        )}
        style={surfaceStyle}
      >
        <div className="flex items-center justify-between gap-2.5">
          <div className="flex min-w-0 items-center gap-2">
            {icon && (
              <span className="shrink-0" style={{ color: iconColor }}>
                {icon}
              </span>
            )}
            <span className="truncate text-[13px] font-medium leading-snug text-[var(--studio-text-primary)]">
              {title}
            </span>
          </div>
          {children !== undefined && <div className="shrink-0">{children}</div>}
        </div>
        {description !== undefined && description !== null && description !== '' && (
          <p className="text-[12px] leading-snug text-[var(--md-sys-color-on-surface-variant)]">
            {description}
          </p>
        )}
      </div>
    );
  }

  return (
    <div
      className={twMerge(
        clsx(
          'flex h-full min-w-0 items-center justify-between gap-3.5 rounded-xl border px-4 py-3',
          'transition-[background-color,border-color,opacity] duration-200 ease-[cubic-bezier(0.22,1,0.36,1)]',
          disabled && 'opacity-50 pointer-events-none',
          className,
        ),
      )}
      style={surfaceStyle}
    >
      <div className="flex min-w-0 flex-1 items-start gap-3">
        {icon && (
          <span className="mt-0.5 shrink-0" style={{ color: iconColor }}>
            {icon}
          </span>
        )}
        <div className="flex min-w-0 flex-col gap-0.5">
          <span className="text-[13px] font-medium leading-snug text-[var(--studio-text-primary)]">
            {title}
          </span>
          {description !== undefined && description !== null && description !== '' && (
            <span className="text-[12px] leading-snug text-[var(--md-sys-color-on-surface-variant)]">
              {description}
            </span>
          )}
        </div>
      </div>
      {children !== undefined && <div className="shrink-0">{children}</div>}
    </div>
  );
};

interface SettingRowProps {
  /** 行首图标。 */
  icon?: React.ReactNode;
  /** 主标题。 */
  title: React.ReactNode;
  /** 副标题说明。 */
  description?: React.ReactNode;
  /** 右侧控件区。 */
  children?: React.ReactNode;
  /** 控件区下方错误文案。 */
  error?: React.ReactNode;
  /** 图标着色覆盖，默认 `--md-sys-color-primary`。 */
  iconColor?: string;
  className?: string;
}

/**
 * 标准水平设置行：用于全宽面板内的单行配置项，窄屏时右侧控件靠右折行。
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
    <div className="flex w-full flex-wrap items-center justify-between gap-x-4 gap-y-2.5">
      <div className="flex min-w-[200px] flex-1 items-center gap-3">
        {icon && (
          <span
            className="shrink-0"
            style={{ color: iconColor ?? 'var(--md-sys-color-primary)' }}
          >
            {icon}
          </span>
        )}
        <div className="flex min-w-0 flex-col gap-0.5">
          <span className="text-[13px] font-medium leading-snug text-[var(--studio-text-primary)]">
            {title}
          </span>
          {description !== undefined && description !== null && description !== '' && (
            <span className="text-[12px] leading-snug text-[var(--md-sys-color-on-surface-variant)]">
              {description}
            </span>
          )}
        </div>
      </div>
      {children !== undefined && (
        <div className="ml-auto flex max-w-full shrink-0 flex-wrap items-center justify-end gap-1.5">
          {children}
        </div>
      )}
    </div>
    {error !== undefined && error !== null && error !== '' && (
      <p className="mt-1.5 pl-[30px] text-[12px] leading-snug text-[var(--md-sys-color-error)]">
        {error}
      </p>
    )}
  </div>
);

interface SettingsCardProps {
  title: React.ReactNode;
  icon: React.ReactNode;
  children: React.ReactNode;
  /** 标题栏右侧附加内容。 */
  trailing?: React.ReactNode;
  className?: string;
}

/**
 * 独立设置卡片容器（与 SettingsPanel 同源样式，供网络体检、节点测速等工具卡片复用）。
 */
export const SettingsCard: React.FC<SettingsCardProps> = ({
  title,
  icon,
  children,
  trailing,
  className,
}) => (
  <SettingsPanel title={title} icon={icon} trailing={trailing} className={className} bodyClassName="gap-1 p-5 pt-4">
    {children}
  </SettingsPanel>
);

/** 面板内分隔线。 */
export const SettingsDivider: React.FC<{ className?: string }> = ({ className }) => (
  <div
    className={twMerge(clsx('my-1 h-px w-full', className))}
    style={{ backgroundColor: HAIRLINE_COLOR }}
  />
);
