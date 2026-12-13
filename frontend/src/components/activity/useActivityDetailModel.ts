import { useMemo } from 'react';
import type { ActivityLog } from '../../types';
import { useConfigStore } from '../../stores/useConfigStore';
import { useModelContextSources } from '../../hooks/useModelContextSources';
import { useSessionStore } from '../../stores/useSessionStore';
import { parseActivityPurposeDetail } from '../../domain/activity/activityMetadata';
import {
  activityGenerationTps,
  activityThroughputTps,
  isActivitySpeedEstimated,
} from '../../domain/activity/activityRow';
import { useTranslation } from '../../i18n';
import { extractToolCalls, resolveEndpointPhaseLabel } from '../../domain/activity/endpointClassifier';
import { extractActionTarget } from '../../domain/activity/streamRowActionTarget';
import {
  buildActivityTimingSegments,
  parseActivityExtraMetadata,
  resolveActivityPurposeMeta,
  resolveActivityRouteMeta,
  resolveActivityStatusMeta,
  resolveActivityTokenMetrics,
  resolveByokDiagnostics,
  resolveSpeedReasonText,
} from '../../domain/activity/activityDetailHelpers';

export function useActivityDetailModel(log: ActivityLog | null) {
  const { s, language } = useTranslation();
  const isDebugMode = useConfigStore((state) => Boolean(state.config?.developer_mode));
  const { modelConfig, officialCatalog } = useModelContextSources();
  const sessionLookupId = log
    ? log.session_id?.trim() || parseActivityPurposeDetail(log)?.parentSessionId?.trim() || ''
    : '';
  const sessionTitle = useSessionStore((state) => {
    if (!sessionLookupId || log?.session_title?.trim()) return '';
    return state.sessions.find((item) => item.id === sessionLookupId)?.title?.trim() ?? '';
  });
  const en = language === 'en-US';
  const dict: Record<string, string> = s;
  const label = (key: string, fallback: string) => dict[key] || fallback;
  const detailVm = useMemo(() => {
    if (!log) return null;
    const statusMeta = resolveActivityStatusMeta(log, label, s.activityStatusFailed);
    const extraMetadata = parseActivityExtraMetadata(log.extra_metadata_json);
    const tokenMetrics = resolveActivityTokenMetrics(
      log,
      modelConfig,
      officialCatalog,
      en,
      extraMetadata,
    );
    const durationMs = log.duration_ms ?? 0;
    const firstTokenMs = log.first_token_ms != null ? Number(log.first_token_ms) : null;
    const firstTextMs = log.first_text_ms != null && log.first_text_ms > 0 ? log.first_text_ms : null;
    const generationMs = log.generation_duration_ms != null ? Number(log.generation_duration_ms) : null;
    const generationTps = activityGenerationTps(log);
    const isSpeedEstimated = generationTps != null ? isActivitySpeedEstimated(log, extraMetadata) : false;
    const throughputTps = activityThroughputTps(log, extraMetadata);
    const speedReasonText = resolveSpeedReasonText(log.speed_unmeasurable_reason, label);
    const segments = buildActivityTimingSegments(durationMs, firstTokenMs, generationMs, en, label);
    const phaseLabel = resolveEndpointPhaseLabel(log, en, extraMetadata);
    const purposeMeta = resolveActivityPurposeMeta(log, sessionTitle, en, label, extraMetadata);
    const routeMeta = resolveActivityRouteMeta(log, tokenMetrics.identity, extraMetadata, modelConfig);

    return {
      statusMeta,
      tokenMetrics,
      durationMs,
      firstTokenMs,
      firstTextMs,
      generationMs,
      generationTps,
      isSpeedEstimated,
      throughputTps,
      speedReasonText,
      segments,
      phaseLabel,
      purposeMeta,
      routeMeta,
      byok: log.is_official_passthrough ? null : resolveByokDiagnostics(routeMeta.byokDiagnostics, label),
      toolCalls: extractToolCalls(extraMetadata),
      actionTarget: extractActionTarget(log, extraMetadata),
    };
  }, [log, modelConfig, officialCatalog, sessionTitle, en, s]);

  return { detailVm, en, s, label, isDebugMode };
}
