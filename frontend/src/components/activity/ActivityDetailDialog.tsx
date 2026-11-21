import React, { useEffect, useMemo } from 'react';
import {
  AlertTriangle,
  Braces,
  Check,
  Copy,
  Router,
  Terminal,
} from 'lucide-react';
import type { ActivityLog, ActivityPayload } from '../../types';
import { copyTextToClipboard } from '../../utils/clipboard';
import { StudioDialogScaffold } from '../StudioDialogScaffold';
import { StudioButton } from '../StudioButton';
import { StatusBadge } from '../StatusBadge';
import { useModelStore } from '../../stores/useModelStore';
import { useSessionStore } from '../../stores/useSessionStore';
import { activityGenerationTps, activityThroughputTps } from '../../domain/activity/activityRow';
import { useTranslation } from '../../i18n';
import { useCopyFeedback } from '../../hooks/useCopyFeedback';
import { extractToolCalls, resolveEndpointPhaseLabel } from '../../domain/activity/endpointClassifier';
import { extractActionTarget } from './ActivityStreamRow';
import {
  buildActivityExportDoc,
  buildActivityTimingSegments,
  buildCurlCommand,
  exportActivityDetailJson,
  parseActivityExtraMetadata,
  resolveActivityPurposeMeta,
  resolveActivityRouteMeta,
  resolveActivityStatusMeta,
  resolveActivityTokenMetrics,
  resolveSpeedReasonText,
  TEXT_PRIMARY,
  TEXT_TERTIARY,
} from '../../domain/activity/activityDetailHelpers';
import {
  ActivityCostSection,
  ActivityDebugSection,
  ActivityErrorSection,
  ActivityPurposeSection,
  ActivityRouteSection,
  ActivityTimingSection,
  ActivityTokenSection,
  ToolProgressBlock,
} from './ActivityDetailSections';

interface ActivityDetailDialogProps {
  log: ActivityLog | null;
  payload: ActivityPayload | null;
  loadingPayload: boolean;
  isPrivacyMode: boolean;
  onClose: () => void;
  onOpenNetworkSettings?: () => void;
}

export const ActivityDetailDialog: React.FC<ActivityDetailDialogProps> = ({
  log,
  payload,
  loadingPayload,
  isPrivacyMode,
  onClose,
  onOpenNetworkSettings,
}) => {
  const { copiedKey: copiedField, triggerCopy, clear } = useCopyFeedback(1500);
  const { s, language } = useTranslation();
  const isDebugMode = useModelStore((state) => Boolean(state.config?.developer_mode));
  const appConfig = useModelStore((state) => state.config);
  const officialCatalog = useModelStore((state) => state.officialCatalog);
  const storeSessions = useSessionStore((state) => state.sessions);
  const en = language === 'en-US';
  const dict: Record<string, string> = s;
  const label = (key: string, fallback: string) => dict[key] || fallback;

  useEffect(() => {
    clear();
  }, [log?.id, clear]);

  const handleCopy = (text: string, field: string) => {
    void copyTextToClipboard(text, label('commonCopied', '已复制到剪贴板')).then((ok) => {
      if (ok) void triggerCopy(field, text);
    });
  };

  const detailVm = useMemo(() => {
    if (!log) return null;
    const statusMeta = resolveActivityStatusMeta(log, label, s.activityStatusFailed);
    const extraMetadata = parseActivityExtraMetadata(log.extra_metadata_json);
    const tokenMetrics = resolveActivityTokenMetrics(
      log,
      appConfig,
      officialCatalog,
      en,
      extraMetadata,
    );
    const durationMs = log.duration_ms ?? 0;
    const firstTokenMs = log.first_token_ms != null ? Number(log.first_token_ms) : null;
    const firstTextMs = log.first_text_ms != null && log.first_text_ms > 0 ? log.first_text_ms : null;
    const generationMs = log.generation_duration_ms != null ? Number(log.generation_duration_ms) : null;
    const generationTps = activityGenerationTps(log);
    const throughputTps = activityThroughputTps(log);
    const speedReasonText = resolveSpeedReasonText(log.speed_unmeasurable_reason, label);
    const segments = buildActivityTimingSegments(durationMs, firstTokenMs, generationMs, en, label);
    const phaseLabel = resolveEndpointPhaseLabel(log, en);
    const purposeMeta = resolveActivityPurposeMeta(log, storeSessions, en, label);
    const routeMeta = resolveActivityRouteMeta(log, tokenMetrics.identity, extraMetadata);

    return {
      statusMeta,
      tokenMetrics,
      durationMs,
      firstTokenMs,
      firstTextMs,
      generationMs,
      generationTps,
      throughputTps,
      speedReasonText,
      segments,
      phaseLabel,
      purposeMeta,
      routeMeta,
    };
  }, [log, appConfig, officialCatalog, storeSessions, en, s]);

  if (!log || !detailVm) return null;

  const {
    statusMeta,
    tokenMetrics,
    durationMs,
    firstTokenMs,
    firstTextMs,
    generationMs,
    generationTps,
    throughputTps,
    speedReasonText,
    segments,
    phaseLabel,
    purposeMeta,
    routeMeta,
  } = detailVm;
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
              {label('activityDetailTitle', '请求调用详情')}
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
        <>
          <div className="flex flex-wrap items-center gap-2">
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

      <ActivityTimingSection
        log={log}
        isPending={isPending}
        durationMs={durationMs}
        firstTokenMs={firstTokenMs}
        firstTextMs={firstTextMs}
        generationMs={generationMs}
        generationTps={generationTps}
        throughputTps={throughputTps}
        speedReasonText={speedReasonText}
        segments={segments}
        label={label}
      />

      <ActivityRouteSection
        log={log}
        purposeMeta={purposeMeta}
        routeMeta={routeMeta}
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
        label={label}
      />
    </StudioDialogScaffold>
  );
};
