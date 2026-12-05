import React from 'react';
import { AlertCircle, AlertTriangle, CheckCircle2, Info } from 'lucide-react';
import { clsx } from 'clsx';
import { twMerge } from 'tailwind-merge';

export type StudioInlineAlertVariant = 'error' | 'warning' | 'info' | 'success';

export interface StudioInlineAlertProps {
  variant?: StudioInlineAlertVariant;
  title?: React.ReactNode;
  children: React.ReactNode;
  action?: React.ReactNode;
  compact?: boolean;
  className?: string;
}

const VARIANT_META: Record<
  StudioInlineAlertVariant,
  {
    icon: React.ComponentType<{ size?: number; className?: string }>;
    bg: string;
    border: string;
    fg: string;
    role: 'alert' | 'status';
  }
> = {
  error: {
    icon: AlertCircle,
    bg: 'var(--studio-badge-error-bg, #FEF2F2)',
    border: 'color-mix(in srgb, var(--studio-badge-error-fg, #B91C1C) 28%, transparent)',
    fg: 'var(--studio-badge-error-fg, #B91C1C)',
    role: 'alert',
  },
  warning: {
    icon: AlertTriangle,
    bg: 'var(--studio-badge-warning-bg, #FFFBEB)',
    border: 'color-mix(in srgb, var(--studio-badge-warning-fg, #B45309) 28%, transparent)',
    fg: 'var(--studio-badge-warning-fg, #B45309)',
    role: 'alert',
  },
  info: {
    icon: Info,
    bg: 'var(--studio-badge-info-bg, #EFF6FF)',
    border: 'color-mix(in srgb, var(--studio-badge-info-fg, #1D4ED8) 26%, transparent)',
    fg: 'var(--studio-badge-info-fg, #1D4ED8)',
    role: 'status',
  },
  success: {
    icon: CheckCircle2,
    bg: 'var(--studio-badge-success-bg, #ECFDF5)',
    border: 'color-mix(in srgb, var(--studio-badge-success-fg, #047857) 26%, transparent)',
    fg: 'var(--studio-badge-success-fg, #047857)',
    role: 'status',
  },
};

/**
 * 统一内联告警 / 状态提示卡片，替代各弹窗内手写的红/黄/蓝提示容器。
 */
export const StudioInlineAlert: React.FC<StudioInlineAlertProps> = ({
  variant = 'info',
  title,
  children,
  action,
  compact = false,
  className,
}) => {
  const meta = VARIANT_META[variant];
  const Icon = meta.icon;

  return (
    <div
      role={meta.role}
      className={twMerge(
        clsx(
          'flex items-start gap-2 rounded-xl border',
          compact ? 'px-2.5 py-2 text-[11px]' : 'px-3 py-2.5 text-xs',
          className,
        ),
      )}
      style={{
        backgroundColor: meta.bg,
        borderColor: meta.border,
        color: meta.fg,
      }}
    >
      <Icon size={compact ? 14 : 15} className="mt-0.5 shrink-0" />
      <div className="min-w-0 flex-1 leading-relaxed">
        {title && <div className="font-semibold">{title}</div>}
        <div>{children}</div>
      </div>
      {action && <div className="shrink-0">{action}</div>}
    </div>
  );
};
