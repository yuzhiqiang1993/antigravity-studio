import React from 'react';
import {
  formatPoolCapacityPercent,
  quotaColorVar,
  type PoolWindowQuota,
} from '../domain/quota/types';
export { buildAccountQuotaDisplay } from '../domain/quota/dispatchSummary';
export { TrayDispatchRowItem } from './TrayDispatchRowItem';

export const PoolWindowValue: React.FC<{
  label: string;
  quota: PoolWindowQuota | null;
}> = ({ label, quota }) => {
  const ratioPct = quota?.overallPercentage ?? 0;
  return (
    <span className="inline-flex items-baseline gap-1 whitespace-nowrap">
      <span className="text-[11px] font-medium text-[var(--studio-text-secondary)]">
        {label}
      </span>
      <span
        className="font-mono text-[11.5px] font-bold tabular-nums"
        style={{
          color: quota != null ? quotaColorVar(ratioPct) : 'var(--studio-text-muted)',
        }}
      >
        {quota != null ? `${formatPoolCapacityPercent(quota)}%` : '--'}
      </span>
    </span>
  );
};
