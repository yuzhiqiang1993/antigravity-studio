import React, { useEffect } from 'react';
import { AlertTriangle, Braces, Check, Copy, Router, ShieldCheck, Terminal } from 'lucide-react';
import type { ActivityLog, ActivityPayload } from '../../types';
import { StudioDialogScaffold } from '../ui/StudioDialogScaffold';
import { StudioButton } from '../ui/StudioButton';
import { StatusBadge } from '../ui/StatusBadge';
import { useCopyFeedback } from '../../hooks/useCopyFeedback';
import { extractToolCalls } from '../../domain/activity/endpointClassifier';
import { extractActionTarget } from './ActivityStreamRow';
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
  label: (key: string, fallback: string) => string;
};

function DialogActions({
  log, payload, onClose, onOpenNetworkSettings, isDebugMode, copiedField, handleCopy, label,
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
            ? label('commonCopied', '已复制')
            : label('activityDetailCopySanitizedDiag', '复制脱敏诊断')}
        </StudioButton>
        {isDebugMode && (
          <>
            <StudioButton
              size="sm"
              variant="outlined"
              icon={copiedField === 'curl' ? <Check size={14} /> : <Terminal size={14} />}
              onClick={() => handleCopy(buildCurlCommand(log, payload), 'curl')}
            >
              {copiedField === 'curl'
                ? label('commonCopied', '已复制')
                : label('activityDetailCopyCurl', '复制 cURL')}
            </StudioButton>
            <StudioButton
              size="sm"
              variant="outlined"
              icon={copiedField === 'json-doc' ? <Check size={14} /> : <Copy size={14} />}
              onClick={() => handleCopy(buildActivityExportDoc(log, payload), 'json-doc')}
            >
              {copiedField === 'json-doc'
                ? label('commonCopied', '已复制')
                : label('activityDetailCopyJson', '复制完整 JSON')}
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
              ? label('commonCopied', '已复制')
              : label('activityDetailCopyError', '复制错误信息')}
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
            {label('activityDetailOpenNetworkSettings', '打开网络设置')}
          </StudioButton>
        )}
      </div>
      <StudioButton size="sm" variant="primary" onClick={onClose}>
        {label('commonClose', '关闭')}
      </StudioButton>
    </>
  );
}

function useDetailCopyFeedback(logId: string | undefined, label: DialogActionsProps['label']) {
  const { copiedKey: copiedField, triggerCopy, clear } = useCopyFeedback(1500);
  useEffect(() => { clear(); }, [logId, clear]);

  const handleCopy = (text: string, field: string) => {
    if (logId) void triggerCopy(field, text, label('commonCopied', '已复制到剪贴板'));
  };
  return { handleCopy, copiedField };
}

export const ActivityDetailDialog: React.FC<ActivityDetailDialogProps> = ({
  log,
  payload,
  loadingPayload,
  isPrivacyMode,
  onClose,
  onOpenNetworkSettings,
}) => {
  const { detailVm, en, s, label, isDebugMode } = useActivityDetailModel(log);
  const { handleCopy, copiedField } = useDetailCopyFeedback(log?.id, label);

  if (!log || !detailVm) return null;

  const { statusMeta, phaseLabel, purposeMeta, routeMeta, tokenMetrics } = detailVm;
  const { isPending, statusVariant, statusText } = statusMeta;

  return (
    <StudioDialogScaffold
      maxWidth={760}
      maxHeight="min(760px, 88vh)"
      zIndex={9100}
      onDismiss={onClose}
      contentClassName="space-y-4 pb-2"
      actionsClassName="justify-between"
      title={
        <div className="flex min-w-0 flex-col gap-1">
          <div className="flex min-w-0 items-center gap-2">
            <h2 className="truncate text-base font-bold leading-tight" style={{ color: TEXT_PRIMARY }}>
              {label('activityDetailTitle', '调用详情')}
            </h2>
            <StatusBadge variant={statusVariant} label={statusText} showDot={isPending} ping={isPending} size="sm" />
            {phaseLabel && <StatusBadge variant="neutral" label={phaseLabel} size="sm" />}
          </div>
          <span className="truncate font-mono text-[10px]" style={{ color: TEXT_TERTIARY }}>
            {log.id}
          </span>
        </div>
      }
      actions={
        <DialogActions
          log={log}
          payload={payload}
          onClose={onClose}
          onOpenNetworkSettings={onOpenNetworkSettings}
          isDebugMode={isDebugMode}
          copiedField={copiedField}
          handleCopy={handleCopy}
          label={label}
        />
      }
    >
      <ActivityPurposeSection
        purposeMeta={purposeMeta}
        phaseLabel={phaseLabel}
        isPrivacyMode={isPrivacyMode}
        en={en}
        s={s}
        label={label}
        copiedField={copiedField}
        onCopy={handleCopy}
      />

      <ToolProgressBlock
        toolCalls={extractToolCalls(log.extra_metadata_json)}
        toolCallName={log.tool_call_name}
        actionTarget={extractActionTarget(log)}
        isPrivacyMode={isPrivacyMode}
        onCopy={handleCopy}
        copiedField={copiedField}
      />

      <ActivityTimingSection {...detailVm} log={log} isPending={isPending} label={label} />

      <ActivityRouteSection
        log={log}
        purposeMeta={purposeMeta}
        routeMeta={routeMeta}
        isDebugMode={isDebugMode}
        isPrivacyMode={isPrivacyMode}
        en={en}
        label={label}
      />

      <ActivityTokenSection
        log={log}
        tokenMetrics={tokenMetrics}
        label={label}
      />

      <ActivityCostSection
        tokenMetrics={tokenMetrics}
        label={label}
      />

      <ActivityErrorSection
        log={log}
        statusMeta={statusMeta}
        label={label}
        onClose={onClose}
        onOpenNetworkSettings={onOpenNetworkSettings}
      />

      <ActivityDebugSection
        isDebugMode={isDebugMode}
        loadingPayload={loadingPayload}
        payload={payload}
        copiedField={copiedField}
        onCopy={handleCopy}
        s={s}
      />
    </StudioDialogScaffold>
  );
};
