import React from 'react';
import { AlertTriangle, Router } from 'lucide-react';
import type { ActivityLog } from '../../types';
import { StudioButton } from '../ui/StudioButton';
import { ERROR_SOURCE_KEYS, ERROR_SOURCE_LABELS, tryPrettyJson } from '../../domain/activity/activityDetailHelpers';
import { SectionCard, DetailRow } from './ActivityDetailPrimitives';
import { type resolveActivityStatusMeta } from '../../domain/activity/activityDetailHelpers';

/** 6. 错误详情板块 */
export const ActivityErrorSection: React.FC<{
  log: ActivityLog;
  statusMeta: ReturnType<typeof resolveActivityStatusMeta>;
  label: (key: string, fallback: string) => string;
  onClose: () => void;
  onOpenNetworkSettings?: () => void;
}> = ({ log, statusMeta, label, onClose, onOpenNetworkSettings }) => {
  const { hasError, isCancelled, errorMessage, errorTone, errorSurface } = statusMeta;
  if (!hasError) return null;

  return (
    <SectionCard
      title={
        <span className="flex items-center gap-1.5" style={{ color: errorTone }}>
          <AlertTriangle className="h-3.5 w-3.5" />
          {isCancelled
            ? label('activityRequestCancelled', '请求已取消')
            : label('activityDetailErrorSection', '错误详情')}
        </span>
      }
      tone={errorTone}
    >
      {log.error_source && (
        <DetailRow
          name={label('activityDetailErrorSource', '错误来源')}
          value={
            <span>
              {label(ERROR_SOURCE_KEYS[log.error_source] ?? '', ERROR_SOURCE_LABELS[log.error_source] ?? log.error_source)}
              <span className="ml-1.5 font-mono text-[10px] text-[var(--studio-text-muted)]">{log.error_source}</span>
            </span>
          }
          tone={errorTone}
        />
      )}
      {log.error_source === 'UPSTREAM_TRANSPORT' && onOpenNetworkSettings && (
        <StudioButton
          size="xs"
          variant="outlined"
          icon={<Router size={12} />}
          onClick={() => {
            onClose();
            onOpenNetworkSettings();
          }}
        >
          {label('activityDetailOpenNetworkSettings', '打开网络设置')}
        </StudioButton>
      )}
      <pre
        className="max-h-48 select-text overflow-y-auto whitespace-pre-wrap break-all rounded-lg border p-3 font-mono text-[11px]"
        style={{ backgroundColor: errorSurface, borderColor: `color-mix(in srgb, ${errorTone} 35%, transparent)`, color: errorTone }}
      >
        {tryPrettyJson(errorMessage)}
      </pre>
    </SectionCard>
  );
};
