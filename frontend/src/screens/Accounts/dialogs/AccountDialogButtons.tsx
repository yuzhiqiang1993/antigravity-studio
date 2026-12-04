import type { ReactNode } from 'react';

/** 账号弹窗里的次要描边按钮，高度、边框和字色保持一致。 */
export function AccountDialogOutlineButton({
  onClick,
  children,
  className,
}: {
  onClick: () => void;
  children: ReactNode;
  className?: string;
}) {
  return (
    <button
      type="button"
      onClick={onClick}
      className={`h-8 cursor-pointer rounded-md border px-3 text-[12px] font-medium transition-colors hover:bg-black/5 dark:hover:bg-white/10${className ? ` ${className}` : ''}`}
      style={{
        borderColor: 'color-mix(in srgb, var(--md-sys-color-outline-variant, #CBD5E1) 65%, transparent)',
        color: 'var(--md-sys-color-on-surface, #0F172A)',
      }}
    >
      {children}
    </button>
  );
}

/** 账号弹窗里的主按钮。禁用时去掉点击缩放并降低透明度。 */
export function AccountDialogPrimaryButton({
  onClick,
  children,
  className,
  disabled = false,
}: {
  onClick: () => void | Promise<void>;
  children: ReactNode;
  className?: string;
  disabled?: boolean;
}) {
  return (
    <button
      type="button"
      disabled={disabled}
      onClick={onClick}
      className={`h-8 rounded-md px-3.5 text-[12px] font-semibold transition-all ${disabled ? 'cursor-not-allowed opacity-50' : 'cursor-pointer active:scale-[0.98]'}${className ? ` ${className}` : ''}`}
      style={{
        backgroundColor: 'var(--md-sys-color-primary, #0284C7)',
        color: 'var(--md-sys-color-on-primary, #FFFFFF)',
      }}
    >
      {children}
    </button>
  );
}
