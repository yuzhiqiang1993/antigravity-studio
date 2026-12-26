import React, { useEffect } from 'react';
import { AlertTriangle, Braces, Check, Copy, Router, ShieldCheck, Terminal } from 'lucide-react';
import type { I18nDictionary } from '../../i18n';
import type { ActivityLog, ActivityPayload } from '../../types';
import { StudioDialogScaffold } from '../ui/StudioDialogScaffold';
import { StudioButton } from '../ui/StudioButton';
import { StatusBadge } from '../ui/StatusBadge';
import { COPY_FEEDBACK_MS, useCopyFeedback } from '../../hooks/useCopyFeedback';
import { buildSanitizedActivityDiagnostics } from '../../domain/activity/sanitizedDiagnostics';
import {
  buildActivityExportDoc,
  buildCurlCommand,
  exportActivityDetailJson,
  TEXT_PRIMARY,
  TEXT_TERTIARY,
} from '../../domain/activity/activityDetailHelpers';
import { ActivityCostSection, ActivityTokenSection } from './ActivityUsageSections';
import { ActivityDebugSection } from './ActivityPayloadSections';
import { ActivityErrorSection } from './ActivityErrorSection';
import { ActivityPurposeSection } from './ActivityPurposeSection';
import { ActivityRouteSection } from './ActivityRouteSection';
import { ActivityTimingSection } from './ActivityTimingSection';
import { ToolProgressBlock } from './ActivityToolProgress';
import { useActivityDetailModel } from './useActivityDetailModel';

interface ActivityDetailDialogProps {
  log: ActivityLog | null;
  payload: ActivityPayload | null;
  loadingPayload: boolean;
  isPrivacyMode: boolean;
  onClose: () => void;
  onOpenNetworkSettings?: () => void;
}

type DialogActionsProps = Pick<ActivityDetailDialogProps, 'payload' | 'onClose' | 'onOpenNetworkSettings'> & {
  log: ActivityLog;
  isDebugMode: boolean;
  copiedField: string | null;
  handleCopy: (text: string, field: string) => void;
  language: string;
  s: I18nDictionary;
};

function DialogActions({
  log, payload, onClose, onOpenNetworkSettings, isDebugMode, copiedField, handleCopy, language, s,
}: DialogActionsProps) {
  return (
    <>
      <div className="flex flex-wrap items-center gap-2">
        <StudioButton
          size="sm"
          variant="outlined"
          icon={copiedField === 'sanitized-diag' ? <Check size={14} /> : <ShieldCheck size={14} />}
          onClick={() => handleCopy(buildSanitizedActivityDiagnostics(log), 'sanitized-diag')}
        >
          {copiedField === 'sanitized-diag'
            ? s.commonCopied
            : s.activityDetailCopySanitizedDiag}
        </StudioButton>
        {isDebugMode && (
          <>
            <StudioButton
              size="sm"
              variant="outlined"
              icon={copiedField === 'curl' ? <Check size={14} /> : <Terminal size={14} />}
              onClick={() => handleCopy(buildCurlCommand(log, payload, language), 'curl')}
            >
              {copiedField === 'curl'
                ? s.commonCopied
                : s.activityDetailCopyCurl}
            </StudioButton>
            <StudioButton
              size="sm"
              variant="outlined"
              icon={copiedField === 'json-doc' ? <Check size={14} /> : <Copy size={14} />}
              onClick={() => handleCopy(buildActivityExportDoc(log, payload), 'json-doc')}
            >
              {copiedField === 'json-doc'
                ? s.commonCopied
                : s.activityDetailCopyJson}
            </StudioButton>
            <StudioButton
              size="sm"
              variant="outlined"
              icon={<Braces size={14} />}
              onClick={() => exportActivityDetailJson(log, payload)}
            >
              JSON
            </StudioButton>
          </>
        )}
        {log.error_message && (
          <StudioButton
            size="sm"
            variant="outlined"
            icon={<AlertTriangle size={14} />}
            onClick={() => handleCopy(log.error_message!, 'error-msg')}
          >
            {copiedField === 'error-msg'
              ? s.commonCopied
              : s.activityDetailCopyError}
          </StudioButton>
        )}
        {log.error_source === 'UPSTREAM_TRANSPORT' && onOpenNetworkSettings && (
          <StudioButton
            size="sm"
            variant="outlined"
            icon={<Router size={14} />}
            onClick={() => {
              onClose();
              onOpenNetworkSettings();
            }}
          >
            {s.activityDetailOpenNetworkSettings}
          </StudioButton>
        )}
      </div>
      <StudioButton size="sm" variant="primary" onClick={onClose}>
        {s.commonClose}
      </StudioButton>
    </>
  );
}

function useDetailCopyFeedback(logId: string | undefined, copiedMessage: string) {
  const { copiedKey: copiedField, triggerCopy, clear } = useCopyFeedback(COPY_FEEDBACK_MS.activity);
  useEffect(() => { clear(); }, [logId, clear]);

  const handleCopy = (text: string, field: string) => {
    if (logId) void triggerCopy(field, text, copiedMessage);
  };
  return { handleCopy, copiedField };
}

function ActivityDetailTitle({ log, s, statusMeta, phaseLabel }: Pick<DialogActionsProps, 'log' | 's'> &
  Pick<NonNullable<ReturnType<typeof useActivityDetailModel>['detailVm']>, 'statusMeta' | 'phaseLabel'>
) {
  const { isPending, statusVariant, statusText } = statusMeta;
  return (
    <div className="flex min-w-0 flex-col gap-1">
      <div className="flex min-w-0 items-center gap-2">
        <h2 className="truncate text-base font-bold leading-tight" style={{ color: TEXT_PRIMARY }}>
          {s.activityDetailTitle}
        </h2>
        <StatusBadge variant={statusVariant} label={statusText} showDot={isPending} ping={isPending} size="sm" />
        {phaseLabel && <StatusBadge variant="neutral" label={phaseLabel} size="sm" />}
      </div>
      <span className="truncate font-mono text-[10px]" style={{ color: TEXT_TERTIARY }}>
        {log.id}
      </span>
    </div>
  );
}

export const ActivityDetailDialog: React.FC<ActivityDetailDialogProps> = ({
  log,
  payload,
  loadingPayload,
  isPrivacyMode,
  onClose,
  onOpenNetworkSettings,
}) => {
  const { detailVm, language, s, isDebugMode } = useActivityDetailModel(log);
  const { handleCopy, copiedField } = useDetailCopyFeedback(log?.id, s.commonCopied);
  const copyProps = { onCopy: handleCopy, copiedField };
  const localeProps = { language, s };

  if (!log || !detailVm) return null;

  const { statusMeta, phaseLabel, purposeMeta, routeMeta, tokenMetrics } = detailVm;
  const canInspectPayload = isDebugMode && purposeMeta.compression !== 'prompt_prediction';

  return (
    <StudioDialogScaffold
      maxWidth={760}
      maxHeight="min(760px, 88vh)"
      zIndex={9100}
      onDismiss={onClose}
      contentClassName="space-y-4 pb-2"
      actionsClassName="justify-between"
      title={<ActivityDetailTitle log={log} s={s} statusMeta={statusMeta} phaseLabel={phaseLabel} />}
      actions={
        <DialogActions
          log={log}
          payload={payload}
          onClose={onClose}
          onOpenNetworkSettings={onOpenNetworkSettings}
          isDebugMode={canInspectPayload}
          copiedField={copiedField}
          handleCopy={handleCopy}
          {...localeProps}
        />
      }
    >
      <ActivityErrorSection
        log={log}
        statusMeta={statusMeta}
        s={s}
        onClose={onClose}
        onOpenNetworkSettings={onOpenNetworkSettings}
        {...copyProps}
      />

      <ActivityPurposeSection
        purposeMeta={purposeMeta}
        phaseLabel={phaseLabel}
        isPrivacyMode={isPrivacyMode}
        {...localeProps}
        {...copyProps}
      />

      <ToolProgressBlock
        {...localeProps}
        toolCalls={detailVm.toolCalls}
        toolCallName={log.tool_call_name}
        actionTarget={detailVm.actionTarget}
        isPrivacyMode={isPrivacyMode}
        {...copyProps}
      />

      <ActivityTimingSection {...detailVm} log={log} isPending={statusMeta.isPending} s={s} />

      <ActivityRouteSection
        log={log}
        purposeMeta={purposeMeta}
        routeMeta={routeMeta}
        byok={detailVm.byok}
        isDebugMode={isDebugMode}
        isPrivacyMode={isPrivacyMode}
        {...localeProps}
      />

      <ActivityTokenSection
        log={log}
        tokenMetrics={tokenMetrics}
        s={s}
      />

      <ActivityCostSection
        tokenMetrics={tokenMetrics}
        s={s}
      />

      <ActivityDebugSection
        isDebugMode={canInspectPayload}
        loadingPayload={loadingPayload}
        payload={payload}
        {...copyProps}
        s={s}
      />
    </StudioDialogScaffold>
  );
};
