import React from 'react';
import { clsx } from 'clsx';
import { twMerge } from 'tailwind-merge';
import { dragRegionStyle, noDragStyle, handleTitleBarDoubleClick } from '../utils/windowControls';

export interface PageHeaderProps {
  title: React.ReactNode;
  subtitle?: React.ReactNode;
  badge?: React.ReactNode;
  actions?: React.ReactNode;
  className?: string;
}

export const PageHeader: React.FC<PageHeaderProps> = ({
  title,
  subtitle,
  badge,
  actions,
  className,
}) => {
  return (
    <div
      className={twMerge(
        clsx(
          'flex flex-col sm:flex-row sm:items-center justify-between gap-4 pb-4 select-none app-region-drag',
          className
        )
      )}
      data-app-region="drag"
      style={dragRegionStyle}
      onDoubleClick={handleTitleBarDoubleClick}
    >
      <div className="flex flex-col gap-1 min-w-0">
        <div className="flex items-center gap-3">
          <h1 className="text-2xl font-bold tracking-tight text-[var(--md-sys-color-primary)] truncate">
            {title}
          </h1>
          {badge}
        </div>
        {subtitle && (
          <p className="text-xs text-[var(--studio-text-secondary,#334155)] dark:text-[var(--studio-text-secondary,#CBD5E1)] leading-4">
            {subtitle}
          </p>
        )}
      </div>

      {actions && (
        <div
          className="flex items-center gap-2 shrink-0 app-region-no-drag"
          data-app-region="no-drag"
          style={noDragStyle}
        >
          {actions}
        </div>
      )}
    </div>
  );
};
