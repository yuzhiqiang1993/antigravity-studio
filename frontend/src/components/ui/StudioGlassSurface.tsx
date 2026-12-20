import React from 'react';
import { twMerge } from 'tailwind-merge';

export const StudioGlassSurface: React.FC<React.HTMLAttributes<HTMLDivElement>> = ({ className, ...props }) => (
  <div
    className={twMerge(
      'studio-glass-surface relative transition-all duration-200 border rounded-2xl select-none',
      'bg-[var(--md-sys-color-surface-container)] border-[var(--md-sys-color-outline-variant)] text-[var(--md-sys-color-on-surface)] shadow-xs',
      className,
    )}
    {...props}
  />
);
