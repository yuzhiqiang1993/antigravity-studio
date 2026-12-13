import React from 'react';
import { AlertTriangle, Router } from 'lucide-react';
import type { I18nDictionary } from '../../i18n';
import type { ActivityLog } from '../../types';
import { StudioButton } from '../ui/StudioButton';
import { ERROR_SOURCE_KEYS, tryPrettyJson } from '../../domain/activity/activityDetailHelpers';
import { SectionCard, DetailRow } from './ActivityDetailPrimitives';
import { type resolveActivityStatusMeta } from '../../domain/activity/activityDetailHelpers';

/** 6. 错误详情板块 */
export const ActivityErrorSection: React.FC<{
  log: ActivityLog;
  statusMeta: ReturnType<typeof resolveActivityStatusMeta>;
  s: I18nDictionary;
  onClose: () => void;
  onOpenNetworkSettings?: () => void;
}> = ({ log, statusMeta, s, onClose, onOpenNetworkSettings }) => {
  const { hasError, isCancelled, errorMessage, errorTone, errorSurface } = statusMeta;
  if (!hasError) return null;
  const sourceKey = log.error_source && ERROR_SOURCE_KEYS.get(log.error_source);

  return (
    <SectionCard
      title={
        <span className="flex items-center gap-1.5" style={{ color: errorTone }}>
          <AlertTriangle className="h-3.5 w-3.5" />
          {isCancelled
            ? s.activityRequestCancelled
            : s.activityDetailErrorSection}
        </span>
      }
      tone={errorTone}
    >
      {log.error_source && (
        <DetailRow
          name={s.activityDetailErrorSource}
          value={
            <span>
              {sourceKey ? s[sourceKey] : log.error_source}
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
          {s.activityDetailOpenNetworkSettings}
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
