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
