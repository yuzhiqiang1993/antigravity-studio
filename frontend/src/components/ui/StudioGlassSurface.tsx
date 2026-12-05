import React from 'react';
import { clsx } from 'clsx';
import { twMerge } from 'tailwind-merge';

export interface StudioGlassSurfaceProps extends React.HTMLAttributes<HTMLDivElement> {
  variant?: 'container' | 'card' | 'subplate' | 'flat';
  hoverable?: boolean;
  glow?: boolean;
}

export const StudioGlassSurface: React.FC<StudioGlassSurfaceProps> = ({
  children,
  className,
  variant = 'card',
  hoverable = false,
  glow = false,
  ...props
}) => {
  const baseClasses =
    'relative transition-all duration-200 border rounded-2xl select-none';

  const variantClasses = {
    card: 'bg-[var(--md-sys-color-surface-container)] border-[var(--md-sys-color-outline-variant)] text-[var(--md-sys-color-on-surface)] shadow-xs',
    container: 'bg-[var(--md-sys-color-surface-container-low)] border-[var(--md-sys-color-outline-variant)] text-[var(--md-sys-color-on-surface)]',
    subplate: 'bg-[var(--md-sys-color-surface-container-high)] border-[var(--md-sys-color-outline-variant)] text-[var(--md-sys-color-on-surface)]',
    flat: 'bg-[var(--md-sys-color-surface)] border-transparent text-[var(--md-sys-color-on-surface)]',
  }[variant];

  const hoverClasses = hoverable
    ? 'hover:-translate-y-0.5 hover:shadow-md hover:border-[var(--md-sys-color-primary)] cursor-pointer'
    : '';

  const glowClasses = glow
    ? 'shadow-[0_0_15px_-3px_var(--md-sys-color-primary)] border-[var(--md-sys-color-primary)]'
    : '';

  return (
    <div
      className={twMerge(clsx(baseClasses, variantClasses, hoverClasses, glowClasses, className))}
      {...props}
    >
      {children}
    </div>
  );
};
