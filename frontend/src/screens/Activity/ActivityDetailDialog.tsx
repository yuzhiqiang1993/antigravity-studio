import React, { useEffect, useState, useRef } from 'react';
import {
  AlertTriangle,
  Braces,
  Check,
  Copy,
  FileCode,
  Router,
  Terminal,
} from 'lucide-react';
import type { ActivityLog, ActivityPayload } from '../../types';
import { formatDateTime, formatDuration } from '../../utils/format';
import { accountPoolStrategyLabel } from '../../utils/accountPoolStrategy';
import { copyTextToClipboard } from '../../utils/clipboard';
import { StudioDialogScaffold } from '../../components/StudioDialogScaffold';
import { StudioButton } from '../../components/StudioButton';
import { StatusBadge, type StatusBadgeVariant } from '../../components/StatusBadge';
import { useModelStore } from '../../stores/useModelStore';
import { useSessionStore } from '../../stores/useSessionStore';
import { identityDisplayName, parseModelIdentity } from '../Overview/types';
import { displayActivityEmail, maskActivityTextEmails } from './displayPrivacy';
import { activityContextTokens, activityCost, activityGenerationTps, activityThroughputTps, activityTotalTokens, activityTokenLabel, activityCompressionMetrics, parseActivityPurposeDetail } from './activityRow';
import { formatCompactTokens, resolveModelContextProfile } from '../../utils/modelContextWindow';
import { ContextUsageCardBody } from '../../components/ContextUsageIndicator';
import { parseContextBreakdownFromMetadata, resolveContextUsage } from '../../utils/contextBreakdown';
import { useTranslation } from '../../i18n';
import {
  classifyAgentAction,
  extractToolCalls,
  parseCompressionState,
  resolveEndpointPhaseLabel,
} from './endpointClassifier';
import { extractActionTarget } from './ActivityStreamRow';
import {
  ERROR_SOURCE_LABELS,
  ERROR_SOURCE_KEYS,
  buildCurlCommand,
  tryPrettyJson,
  SURFACE_CARD,
  SURFACE_SUNKEN,
  OUTLINE,
  TEXT_PRIMARY,
  TEXT_SECONDARY,
  TEXT_TERTIARY,
  formatTokens,
} from './activityDetailHelpers';
import {
  SectionCard,
  DetailRow,
  MetricTile,
  PayloadBodyBlock,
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

/** 超长报文渲染保护阈值（1:1 对齐 CMP ActivityDetailPayloadBlocks 的 MAX_SAFE_RENDER_CHARS）。 */
export const ActivityDetailDialog: React.FC<ActivityDetailDialogProps> = ({
  log,
  payload,
  loadingPayload,
  isPrivacyMode,
  onClose,
  onOpenNetworkSettings,
}) => {
  const [copiedField, setCopiedField] = useState<string | null>(null);
  const copyTimerRef = useRef<number | null>(null);
  const { s, language } = useTranslation();
  // 调试明细（Headers / 报文）只在开发者模式下展示；关闭时连空态一起隐藏。
  const isDebugMode = useModelStore((state) => Boolean(state.config?.developer_mode));
  const appConfig = useModelStore((state) => state.config);
  const officialCatalog = useModelStore((state) => state.officialCatalog);
  const storeSessions = useSessionStore((state) => state.sessions);
  const en = language === 'en-US';
  const dict: Record<string, string> = s;
  const label = (key: string, fallback: string) => dict[key] || fallback;

  // 切换日志时清空复制态，避免沿用上一条的“已复制”，并清理卸载时的定时器
  useEffect(() => {
    if (copyTimerRef.current !== null) {
      window.clearTimeout(copyTimerRef.current);
      copyTimerRef.current = null;
    }
    setCopiedField(null);
    return () => {
      if (copyTimerRef.current !== null) {
        window.clearTimeout(copyTimerRef.current);
        copyTimerRef.current = null;
      }
    };
  }, [log?.id]);

  const handleCopy = (text: string, field: string) => {
    void copyTextToClipboard(text, label('commonCopied', '已复制到剪贴板')).then((ok) => {
      if (!ok) return;
      setCopiedField(field);
      if (copyTimerRef.current !== null) {
        window.clearTimeout(copyTimerRef.current);
      }
      copyTimerRef.current = window.setTimeout(() => {
        copyTimerRef.current = null;
        setCopiedField((current) => (current === field ? null : current));
      }, 1500);
    });
  };

  if (!log) return null;

  const statusCode = log.status_code ?? 0;
  const hasError = Boolean(log.error_message || log.error_source) || statusCode >= 400;
  const isCancelled = log.error_source === 'REQUEST_CANCELLED';
  const isPending = statusCode === 0 && !hasError;
  const isBodyError = statusCode < 400 && hasError;
  const statusVariant: StatusBadgeVariant = isPending
    ? 'info'
    : isCancelled
      ? 'neutral'
      : isBodyError || statusCode >= 500
        ? 'error'
        : statusCode < 300
          ? 'success'
          : 'warning';
  const statusText = isPending
    ? label('activityPending', '请求中')
    : isCancelled
      ? label('activityRequestCancelled', '请求已取消')
      : isBodyError
        ? `${s.activityStatusFailed}${statusCode > 0 ? ` (${statusCode})` : ''}`
        : String(statusCode);

  // ===== 错误区块数据（1:1 对齐 CMP ActivityDetailDialog 错误卡）=====
  const errorMessage =
    log.error_message ||
    (statusCode >= 400 ? `${label('activityDetailStatusPrefix', '上游返回状态码')} ${statusCode}` : '');
  const displayEmail = (email?: string | null) =>
    displayActivityEmail(email, isPrivacyMode, label('activityDetailOfficialAccount', '官方直连'));

  // ===== 成本 / Token =====
  const cost = activityCost(log, en);
  const displayTotalTokens = activityTotalTokens(log);
  const displayContextTokens = activityContextTokens(log);
  const identity = parseModelIdentity(log.model_identity_json);
  const contextProfile = resolveModelContextProfile(
    [
      identity?.variant_id,
      identity?.provider_model_id,
      identity?.runtime_model_id,
      identity?.catalog_model_id,
      identity?.upstream_model_id,
      identity?.response_model_id,
      identity?.requested_model_id,
      identity?.display_name,
      log.model_id,
    ],
    appConfig,
    officialCatalog,
  );
  const savedBreakdown = parseContextBreakdownFromMetadata(log.extra_metadata_json);
  const resolvedContextUsage =
    displayContextTokens != null && displayContextTokens > 0
      ? resolveContextUsage(displayContextTokens, contextProfile, savedBreakdown)
      : null;
  const modelContextWindow =
    resolvedContextUsage?.contextLimit && resolvedContextUsage.contextLimit > 0
      ? resolvedContextUsage.contextLimit
      : contextProfile.workingLimit;
  const contextUsagePercent =
    displayContextTokens != null && modelContextWindow != null && modelContextWindow > 0
      ? (displayContextTokens / modelContextWindow) * 100
      : null;
  const hasTokenInfo =
    displayTotalTokens != null ||
    log.input_tokens != null ||
    log.output_tokens != null ||
    log.cache_read_tokens != null ||
    log.cache_write_tokens != null ||
    log.reasoning_tokens != null ||
    log.unattributed_tokens != null;
  let savingsUsd: number | null = null;
  if (log.extra_metadata_json) {
    try {
      const extra = JSON.parse(log.extra_metadata_json);
      if (typeof extra?.savings_usd === 'number') savingsUsd = extra.savings_usd;
    } catch {
      /* 元数据非 JSON 时忽略 */
    }
  }

  // 缓存命中率：分母含缓存写入（1:1 对齐 CMP calculateCacheHitRate）
  const inputTokens = log.input_tokens;
  const cacheRead = log.cache_read_tokens;
  const cacheWrite = log.cache_write_tokens;
  const cacheDenom =
    inputTokens != null && inputTokens >= 0 && cacheRead != null && cacheRead >= 0 && (cacheWrite ?? 0) >= 0
      ? inputTokens + cacheRead + (cacheWrite ?? 0)
      : 0;
  const cacheHitRate = cacheDenom > 0 ? ((cacheRead ?? 0) / cacheDenom) * 100 : null;

  // ===== 时延分解：不单独断言 Prefill，CMP 明确无法区分排队/预填充/思考 =====
  const durationMs = log.duration_ms ?? 0;
  const firstTokenMs = log.first_token_ms != null ? Number(log.first_token_ms) : null;
  const firstTextMs = log.first_text_ms != null && log.first_text_ms > 0 ? log.first_text_ms : null;
  const generationMs = log.generation_duration_ms != null ? Number(log.generation_duration_ms) : null;
  const generationTps = activityGenerationTps(log);
  const throughputTps = activityThroughputTps(log);

  const speedReasonKeys: Record<string, string> = {
    single_chunk: 'activitySpeedReasonSingleChunk',
    buffered_burst: 'activitySpeedReasonBufferedBurst',
    non_streaming: 'activitySpeedReasonNonStreaming',
    zero_time_span: 'activitySpeedReasonZeroTimeSpan',
    zero_duration: 'activitySpeedReasonZeroDuration',
    missing_observation: 'activitySpeedReasonMissingObservation',
    insufficient_tokens: 'activitySpeedReasonInsufficientTokens',
    unsupported_content: 'activitySpeedReasonUnsupportedContent',
  };
  const speedReasonText = log.speed_unmeasurable_reason
    ? label(
        speedReasonKeys[log.speed_unmeasurable_reason] ?? 'activitySpeedReasonUnknown',
        log.speed_unmeasurable_reason,
      )
    : '';

  const segments: { label: string; ms: number; color: string }[] = [];
  if (durationMs > 0) {
    if (
      firstTokenMs != null &&
      firstTokenMs > 0 &&
      generationMs != null &&
      generationMs > 0 &&
      firstTokenMs + generationMs <= durationMs
    ) {
      const rest = durationMs - firstTokenMs - generationMs;
      segments.push({
        label: label('activityTimingWait', '首批内容前'),
        ms: firstTokenMs,
        color: 'var(--md-sys-color-tertiary, #0284C7)',
      });
      segments.push({
        label: label('activityTimingDelivery', '内容交付'),
        ms: generationMs,
        color: 'var(--md-sys-color-primary, #4F46E5)',
      });
      if (rest > 0) {
        segments.push({
          label: label('activityTimingFinish', '收尾'),
          ms: rest,
          color: 'var(--md-sys-color-secondary, #64748B)',
        });
      }
    } else if (firstTokenMs != null && firstTokenMs > 0 && firstTokenMs < durationMs) {
      segments.push({
        label: label('activityTimingWait', '首批内容前'),
        ms: firstTokenMs,
        color: 'var(--md-sys-color-tertiary, #0284C7)',
      });
      segments.push({
        label: label('activityTimingDelivery', '内容交付'),
        ms: durationMs - firstTokenMs,
        color: 'var(--md-sys-color-primary, #4F46E5)',
      });
    } else {
      segments.push({
        label: en ? 'End to end' : '端到端',
        ms: durationMs,
        color: 'var(--md-sys-color-tertiary, #0284C7)',
      });
    }
  }

  // ===== 路由与上下文归因（1:1 对齐 CMP ActivityDetailDialog 路由区块）=====
  const targetModel = identityDisplayName(identity).trim() || (log.model_id || '').trim();
  const requestedModel =
    typeof identity?.requested_model_id === 'string' ? identity.requested_model_id.trim() : '';
  const responseModel =
    typeof identity?.response_model_id === 'string' ? identity.response_model_id.trim() : '';

  const purpose = parseActivityPurposeDetail(log);
  const sessionLookupId = (log.session_id || purpose?.parentSessionId || '').trim();
  const sessionTitle =
    log.session_title?.trim() ||
    (sessionLookupId ? storeSessions.find((item) => item.id === sessionLookupId)?.title?.trim() : '') ||
    '';
  const compressionMetrics = activityCompressionMetrics(log, en);
  const phaseLabel = resolveEndpointPhaseLabel(log, en);
  const compression = parseCompressionState(log.compression_state);
  const compressionKeys: Record<string, string> = {
    agent_monitoring: purpose?.isSecondReview
      ? 'activityContextAgentReviewDesc'
      : 'activityContextAgentMonitoringDesc',
    compression_task: 'activityContextCompressionTaskDesc',
    compressed: 'activityContextCompressedDesc',
    title_generation: 'activityContextTitleGenDesc',
    chapter_title: 'activityContextChapterTitleDesc',
    terminal_classifier: 'activityContextTerminalClassifierDesc',
    web_search: 'activityContextWebSearchDesc',
    none: 'activityContextNormal',
  };
  const fallbackCompressionText =
    compression === 'agent_monitoring'
      ? (purpose?.isSecondReview ? '工具安全复审 (二级校验)' : '工具安全审查 (后台护栏)')
      : compression === 'chapter_title'
        ? '对话章节标题生成'
        : '完整上下文';
  const compressionText =
    label(compressionKeys[compression] ?? 'activityContextNormal', fallbackCompressionText) +
    ((compression === 'compressed' || compression === 'compression_task') && log.checkpoint_index != null
      ? ` [#${log.checkpoint_index}]`
      : '');

  const purposeTriggerReason = (() => {
    if (compression === 'agent_monitoring') {
      const base = purpose?.pendingTool
        ? (en
            ? `Triggered before calling ${purpose.pendingTool}`
            : `主代理准备调用 ${purpose.pendingTool} 前自动触发护栏评估`)
        : (en ? 'Background tool safety evaluation' : '后台安全护栏自动触发');
      return purpose?.stepNumber != null
        ? `${base} · ${en ? `Step #${purpose.stepNumber}` : `步 #${purpose.stepNumber}`}`
        : base;
    }
    if (compression === 'title_generation') {
      return en ? 'Automatic naming after first conversation turn' : '新会话首轮完成后自动生成标题';
    }
    if (compression === 'chapter_title') {
      return en ? 'Automatic chapter naming for trajectory segment' : '对话阶段片段自动提取章节标题';
    }
    if (compression === 'compression_task') {
      return en ? 'Checkpointer context summarization task' : '对话达到阈值时触发 Checkpointer 上下文压缩';
    }
    if (compression === 'web_search') {
      return en ? 'Background search engine query for assistant' : '辅助主代理执行的后台搜索引擎检索';
    }
    if (compression === 'terminal_classifier') {
      return en ? 'Detect whether terminal command awaits stdin' : '检测终端命令是否在等待交互输入';
    }
    return '';
  })();

  const inspectTargetText = purpose?.pendingTool
    ? purpose.pendingTarget
      ? `${purpose.pendingTool} (${purpose.pendingTarget})`
      : purpose.pendingTool
    : purpose?.pendingTarget || purpose?.stepTitle || '';

  const verdictText = (() => {
    if (compression === 'agent_monitoring' && purpose?.severity != null) {
      const outcome = purpose.severity <= 3 ? (en ? 'Passed' : '通过') : (en ? 'Needs review' : '需确认');
      const parts = [
        outcome,
        `${en ? 'Risk' : '风险'} ${purpose.severity}/10`,
        purpose.confidence != null ? `${en ? 'Confidence' : '置信度'} ${purpose.confidence}/10` : '',
      ].filter(Boolean);
      return parts.join(' · ');
    }
    if (compression === 'terminal_classifier' && purpose?.verdict) {
      return purpose.verdict;
    }
    return '';
  })();

  const showPurposeSection =
    compression === 'agent_monitoring' ||
    compression === 'chapter_title' ||
    compression === 'title_generation' ||
    compression === 'web_search' ||
    compression === 'terminal_classifier' ||
    compression === 'compression_task' ||
    Boolean(compressionMetrics) ||
    Boolean(purpose?.subagentTask) ||
    Boolean(purpose?.pendingTarget);

  const actionKeys: Record<string, string> = {
    code_search: 'activityEndpointCodeSearch',
    file_read: 'activityEndpointFileRead',
    code_edit: 'activityEndpointCodeEdit',
    command_exec: 'activityEndpointCommandExec',
    web_search: 'activityEndpointWebSearchTool',
    subagent: 'activityEndpointSubagent',
    chat_response: 'activityEndpointChatResponse',
  };
  const actionType = classifyAgentAction(log.tool_call_name);
  const toolName = (log.tool_call_name || '').trim();
  const actionText =
    actionType === 'custom_tool'
      ? label('activityEndpointCustomTool', '工具: $name').replace('$name', toolName)
      : `${label(actionKeys[actionType] ?? 'activityEndpointChatResponse', '会话回复')} (${toolName})`;

  const rawStrategy = (log.routing_strategy || '').trim().toUpperCase();
  const strategy =
    rawStrategy === 'SWRR' ? 'ROUND_ROBIN' : rawStrategy || (log.is_relayed ? 'FAILOVER_RELAY' : '');
  const isDifferentAccount =
    !!log.routed_account_email &&
    !!log.host_account_email &&
    log.routed_account_email !== log.host_account_email;
  const routeStatusKey =
    strategy === 'RESET_FIRST'
      ? isDifferentAccount
        ? 'activityDetailStatusExpiring'
        : 'activityDetailStatusDirect'
      : strategy === 'FAILOVER_RELAY'
        ? isDifferentAccount
          ? 'activityDetailStatusRelayed'
          : 'activityDetailStatusDirect'
        : strategy === 'ROUND_ROBIN'
          ? 'activityDetailStatusRoundRobin'
          : strategy === 'STICKY_SESSION'
            ? 'activityDetailStatusSticky'
            : strategy === 'MODEL_DISPATCH'
              ? 'activityDetailStatusModelDispatch'
              : 'activityDetailStatusDirect';
  // BYOK 没有账号池调度时，不把“主号稳定响应”这种账号池语义套到服务商转发上。
  const showRouteStatus = Boolean(strategy) || log.is_official_passthrough;
  const accountEmail = log.routed_account_email || log.host_account_email;

  const decisionReasonText = (() => {
    if (!log.extra_metadata_json) return '';
    try {
      const reason = JSON.parse(log.extra_metadata_json)?.decision_reason;
      return typeof reason === 'string' ? reason.trim() : '';
    } catch {
      return '';
    }
  })();

  const renderHeaderBlock = (title: string, raw?: string | null) => {
    if (!raw || raw.trim() === '') return null;
    const entries: [string, string][] = (() => {
      try {
        return Object.entries(JSON.parse(raw) as Record<string, unknown>).map(([k, v]) => [
          k,
          typeof v === 'string' ? v : JSON.stringify(v),
        ]);
      } catch {
        return [];
      }
    })();

    return (
      <div>
        <div className="mb-1 flex items-center justify-between gap-2">
          <div className="text-[11px] font-medium" style={{ color: TEXT_SECONDARY }}>
            {title}
          </div>
          <button
            onClick={() => handleCopy(tryPrettyJson(raw), `hdr-${title}`)}
            className="flex cursor-pointer items-center gap-1 text-[10px]"
            style={{ color: TEXT_TERTIARY }}
            title="复制该段内容"
          >
            {copiedField === `hdr-${title}` ? <Check className="h-3 w-3" /> : <Copy className="h-3 w-3" />}
            <span>{copiedField === `hdr-${title}` ? '已复制' : '复制'}</span>
          </button>
        </div>
        {entries.length > 0 ? (
          <div
            className="max-h-44 select-text divide-y overflow-y-auto rounded-xl border"
            style={{ backgroundColor: SURFACE_SUNKEN, borderColor: OUTLINE }}
          >
            {entries.map(([k, v]) => (
              <div key={k} className="flex gap-2 px-3 py-1.5 font-mono text-[11px]">
                <span className="shrink-0" style={{ color: 'var(--md-sys-color-primary)' }}>
                  {k}:
                </span>
                <span className="break-all" style={{ color: TEXT_SECONDARY }}>
                  {v}
                </span>
              </div>
            ))}
          </div>
        ) : (
          <pre
            className="max-h-44 select-text overflow-y-auto whitespace-pre-wrap break-all rounded-xl border p-3 font-mono text-[11px]"
            style={{ backgroundColor: SURFACE_SUNKEN, borderColor: OUTLINE, color: TEXT_SECONDARY }}
          >
            {raw}
          </pre>
        )}
      </div>
    );
  };

  const buildExportDoc = () =>
    JSON.stringify({ log, payload, exported_at: new Date().toISOString() }, null, 2);

  const handleExportJson = () => {
    const blob = new Blob([buildExportDoc()], { type: 'application/json' });
    const url = URL.createObjectURL(blob);
    const a = document.createElement('a');
    a.href = url;
    a.download = `activity-${log.id}.json`;
    a.click();
    URL.revokeObjectURL(url);
  };

  const errorTone = isCancelled
    ? 'var(--md-sys-color-on-surface-variant, #475569)'
    : 'var(--md-sys-color-error, #B91C1C)';
  const errorSurface = isCancelled
    ? 'color-mix(in srgb, var(--md-sys-color-surface-variant, #E2E8F0) 55%, transparent)'
    : 'color-mix(in srgb, var(--md-sys-color-error-container, #FEE2E2) 45%, transparent)';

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
                  onClick={() => handleCopy(buildExportDoc(), 'json-doc')}
                >
                  {copiedField === 'json-doc'
                    ? label('commonCopied', '已复制')
                    : label('activityDetailCopyJson', '复制完整 JSON')}
                </StudioButton>
                <StudioButton size="sm" variant="outlined" icon={<Braces size={14} />} onClick={handleExportJson}>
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
      {/* 0. 调用用途与结果（后台护栏、标题生成、后台检索与上下文压缩均直接可见） */}
      {showPurposeSection && (
        <SectionCard title={label('activityDetailPurposeSection', '调用用途与结果')}>
          <DetailRow
            name={label('activityDetailPurposeType', '调用用途')}
            value={compression !== 'none' ? compressionText : phaseLabel}
          />
          {purposeTriggerReason && (
            <DetailRow
              name={label('activityDetailTriggerReason', '触发原因')}
              value={maskActivityTextEmails(purposeTriggerReason, isPrivacyMode)}
            />
          )}
          {compressionMetrics && (
            <>
              {compressionMetrics.beforeTokens != null && (
                <DetailRow
                  name={label('activityDetailCompressionBefore', '压缩前上下文')}
                  value={
                    <span>
                      {compressionMetrics.beforeTokens.toLocaleString()} tokens ({activityTokenLabel(compressionMetrics.beforeTokens)})
                      {compressionMetrics.isEstimatedBefore && (
                        <span className="ml-1.5 text-[10.5px] opacity-70">({en ? 'Estimated' : '参考上轮估算'})</span>
                      )}
                    </span>
                  }
                  mono
                />
              )}
              <DetailRow
                name={label('activityDetailCompressionAfter', '压缩后上下文')}
                value={
                  compressionMetrics.afterTokens != null ? (
                    `${compressionMetrics.afterTokens.toLocaleString()} tokens (${activityTokenLabel(compressionMetrics.afterTokens)})`
                  ) : (
                    <span className="text-amber-600 dark:text-amber-400">
                      {label('activityDetailCompressionAwaiting', '等待下轮续接请求确认...')}
                    </span>
                  )
                }
                mono
              />
              {compressionMetrics.savedTokens != null && compressionMetrics.savedTokens > 0 && (
                <DetailRow
                  name={label('activityDetailCompressionReleased', '释放 / 压缩率')}
                  value={`${compressionMetrics.savedTokens.toLocaleString()} tokens (${activityTokenLabel(compressionMetrics.savedTokens)})${compressionMetrics.reductionPercent != null ? ` · -${compressionMetrics.reductionPercent}%` : ''}`}
                  tone="var(--md-sys-color-primary, #059669)"
                  mono
                />
              )}
              {compressionMetrics.summaryTokens != null && compressionMetrics.summaryTokens > 0 && (
                <DetailRow
                  name={label('activityDetailCompressionSummaryOut', '生成摘要输出')}
                  value={`${compressionMetrics.summaryTokens.toLocaleString()} tokens`}
                  mono
                />
              )}
              {purpose?.compressionTaskLogId && (
                <DetailRow
                  name={label('activityDetailCompressionLinkedTask', '关联压缩任务')}
                  value={purpose.compressionTaskLogId}
                  mono
                />
              )}
            </>
          )}
          {inspectTargetText && (
            <div className="space-y-1.5 pt-0.5">
              <div className="flex items-center justify-between text-xs">
                <span style={{ color: TEXT_TERTIARY }}>{label('activityDetailInspectTarget', '处理对象')}</span>
                {purpose?.pendingTool && (
                  <span
                    className="rounded border px-1.5 py-0.5 font-mono text-[11px] font-semibold"
                    style={{
                      backgroundColor: 'color-mix(in srgb, var(--md-sys-color-surface-variant, #E2E8F0) 60%, transparent)',
                      borderColor: OUTLINE,
                      color: TEXT_SECONDARY,
                    }}
                  >
                    {purpose.pendingTool}
                  </span>
                )}
              </div>
              {purpose?.pendingTarget ? (
                <div className="relative">
                  <pre
                    className="select-text whitespace-pre-wrap break-all rounded-md border p-2.5 pr-14 font-mono text-[11px]"
                    style={{
                      backgroundColor: SURFACE_SUNKEN,
                      borderColor: OUTLINE,
                      color: 'var(--md-sys-color-on-surface, #0F172A)',
                    }}
                  >
                    {maskActivityTextEmails(purpose.pendingTarget, isPrivacyMode)}
                  </pre>
                  <button
                    type="button"
                    onClick={() => handleCopy(maskActivityTextEmails(purpose.pendingTarget!, isPrivacyMode), 'inspect-target')}
                    className="absolute right-2 top-2 flex cursor-pointer items-center gap-1 rounded border px-1.5 py-0.5 font-mono text-[10px]"
                    style={{ backgroundColor: SURFACE_CARD, borderColor: OUTLINE, color: TEXT_TERTIARY }}
                    title={en ? 'Copy' : '复制'}
                  >
                    {copiedField === 'inspect-target' ? <Check className="h-3 w-3" /> : <Copy className="h-3 w-3" />}
                    <span>{copiedField === 'inspect-target' ? label('commonCopied', '已复制') : en ? 'Copy' : '复制'}</span>
                  </button>
                </div>
              ) : (
                <div
                  className="rounded-md border p-2 font-mono text-xs select-text break-all font-semibold text-right"
                  style={{ backgroundColor: SURFACE_SUNKEN, borderColor: OUTLINE, color: TEXT_PRIMARY }}
                >
                  {maskActivityTextEmails(inspectTargetText, isPrivacyMode)}
                </div>
              )}
            </div>
          )}
          {verdictText && (
            <DetailRow
              name={label('activityDetailVerdict', '判定结果')}
              value={verdictText}
            />
          )}
          {purpose?.reason && (
            <DetailRow
              name={label('activityDetailReasonDesc', '判定说明')}
              value={maskActivityTextEmails(purpose.reason, isPrivacyMode)}
            />
          )}
          {purpose?.generatedTitle && (
            <DetailRow
              name={label('activityDetailGeneratedTitle', '生成结果')}
              value={maskActivityTextEmails(purpose.generatedTitle, isPrivacyMode)}
            />
          )}
          {purpose?.searchQuery && (
            <DetailRow
              name={label('activityDetailSearchQuery', '检索词')}
              value={maskActivityTextEmails(purpose.searchQuery, isPrivacyMode)}
            />
          )}
          {purpose?.subagentTask && (
            <DetailRow
              name={label('activityDetailSubagentTask', '子代理任务')}
              value={maskActivityTextEmails(purpose.subagentTask, isPrivacyMode)}
            />
          )}
          {purpose?.parentSessionId && (
            <DetailRow
              name={label('activityDetailParentSession', '关联父会话')}
              value={purpose.parentSessionId}
              mono
            />
          )}
        </SectionCard>
      )}

      {/* 1. 工具执行（CMP ActivityToolProgress 位于详情首位） */}
      <ToolProgressBlock
        toolCalls={extractToolCalls(log.extra_metadata_json)}
        toolCallName={log.tool_call_name}
        actionTarget={extractActionTarget(log)}
        isPrivacyMode={isPrivacyMode}
        onCopy={handleCopy}
        copiedField={copiedField}
      />

      {/* 2. 时延与吞吐 */}
      <SectionCard title={label('activityDetailTimingTitle', '时延与吞吐细分')}>
        <div className="grid grid-cols-2 gap-2">
          <MetricTile
            label={label('activityDetailDuration', '端到端总延迟')}
            value={isPending ? label('activityProcessing', '处理中...') : formatDuration(log.duration_ms)}
            tone="var(--md-sys-color-tertiary, #0284C7)"
          />
          <MetricTile
            label={label('activityDetailFirstToken', '首字生成延迟 (TTFT)')}
            value={firstTokenMs != null ? formatDuration(firstTokenMs) : '—'}
            tone="var(--md-sys-color-primary, #4F46E5)"
          />
          <MetricTile
            label={label('activityDetailGenerationDuration', '生成吐字耗时')}
            value={generationMs != null ? formatDuration(generationMs) : '—'}
            tone="var(--md-sys-color-secondary, #64748B)"
          />
          <MetricTile
            label={label('activityDetailTps', '生成速率 (TPS)')}
            value={
              isPending
                ? label('activityProcessing', '处理中...')
                : generationTps != null
                  ? `${generationTps.toFixed(1)} tok/s`
                  : speedReasonText
                    ? `-- (${speedReasonText})`
                    : '--'
            }
            tone="var(--md-sys-color-primary, #059669)"
          />
          <MetricTile
            label={label('activityDetailThroughput', '端到端吞吐')}
            value={
              isPending
                ? label('activityProcessing', '处理中...')
                : throughputTps != null
                  ? `${throughputTps.toFixed(1)} tok/s`
                  : '--'
            }
          />
        </div>

        {firstTextMs != null && (
          <DetailRow
            name={label('activityFirstTextLabel', '首文本')}
            value={formatDuration(firstTextMs)}
            mono
          />
        )}
        <p className="text-[10px] leading-relaxed" style={{ color: TEXT_TERTIARY }}>
          {label(
            'activityFirstTextExplanation',
            '从请求开始到首个内容或文字成功写出的耗时 (TTFT)。',
          )}
        </p>

        {segments.length > 0 && (
          <div className="space-y-1.5 pt-1">
            <div className="flex h-2.5 overflow-hidden rounded-full" style={{ backgroundColor: SURFACE_SUNKEN }}>
              {segments.map((seg) => (
                <div
                  key={seg.label}
                  style={{ width: `${Math.max(2, (seg.ms / durationMs) * 100)}%`, backgroundColor: seg.color }}
                  title={`${seg.label}: ${seg.ms}ms`}
                />
              ))}
            </div>
            <div className="flex flex-wrap gap-x-3 gap-y-0.5 text-[10px]" style={{ color: TEXT_TERTIARY }}>
              {segments.map((seg) => (
                <span key={seg.label} className="flex items-center gap-1">
                  <span className="h-2 w-2 rounded-sm" style={{ backgroundColor: seg.color }} />
                  {seg.label} · {seg.ms}ms
                </span>
              ))}
            </div>
            <p className="text-[10px] leading-relaxed" style={{ color: TEXT_TERTIARY }}>
              {label(
                'activityTimingExplanation',
                '按代理实际交付时间划分，内容可能包含思考、正文和工具调用；目前无法单独区分排队、预填充与思考耗时。',
              )}
            </p>
          </div>
        )}

        {(log.stall_count ?? 0) > 0 && (
          <div
            className="flex items-start gap-2 rounded-lg border p-2.5 text-xs"
            style={{
              backgroundColor: 'color-mix(in srgb, var(--md-sys-color-tertiary-container, #FEF3C7) 55%, transparent)',
              borderColor: 'color-mix(in srgb, var(--md-sys-color-tertiary, #B45309) 35%, transparent)',
              color: 'var(--md-sys-color-on-tertiary-container, #78350F)',
            }}
          >
            <AlertTriangle className="mt-0.5 h-4 w-4 shrink-0" />
            <div className="space-y-0.5">
              <div className="font-semibold">
                {label('activityDetailStallDetected', '观测到流式传输卡顿 $count 次').replace(
                  '$count',
                  String(log.stall_count),
                )}
              </div>
              <div className="text-[11px] opacity-80">
                {label('activityDetailStallDetail', '卡顿累计时长 $duration · 最大单分片等待间隔 $gap')
                  .replace('$duration', formatDuration(log.stall_duration_ms ?? 0))
                  .replace('$gap', `${log.max_chunk_gap_ms ?? 0}ms`)}
              </div>
            </div>
          </div>
        )}
      </SectionCard>

      {/* 3. 路由与调用信息 */}
      <SectionCard title={label('activityDetailRouteSection', '路由与调用信息')}>
        <DetailRow name={label('activityDetailMethod', '请求方法')} value={(log.method || '').toUpperCase()} mono />
        <DetailRow name={label('activityDetailPath', '完整请求路径')} value={log.path} mono />
        <DetailRow name={label('activityDetailTimestamp', '请求发起时间')} value={formatDateTime(log.timestamp)} />
        <DetailRow name={label('activityDetailContextStateLabel', '上下文状态')} value={compressionText} />
        {toolName && <DetailRow name={label('activityDetailToolCall', '智能体操作')} value={actionText} />}
        {log.retry_count > 0 && (
          <DetailRow
            name={label('activityRetryCount', '重试次数')}
            value={label('activityRetryBadge', '重试 $count 次').replace('$count', String(log.retry_count))}
          />
        )}
        <DetailRow
          name={label('activityDetailClientSource', '请求客户端')}
          value={log.client_source || label('activityDetailUnknownHost', '未知客户端')}
        />
        {sessionTitle && (
          <DetailRow
            name={en ? 'Session Title' : '所属会话'}
            value={sessionTitle}
          />
        )}
        {log.session_id && (
          <DetailRow
            name={label('activityDetailStickySession', '粘性会话')}
            value={<span title={log.session_id}>{log.session_id}</span>}
            mono
          />
        )}
        {purpose?.stepNumber != null && (
          <DetailRow
            name={en ? 'Session Step' : '会话步骤'}
            value={en ? `Step #${purpose.stepNumber}` : `第 ${purpose.stepNumber} 步`}
          />
        )}
        {strategy && (
          <DetailRow
            name={label('activityDetailStrategy', '调度策略')}
            value={accountPoolStrategyLabel(strategy, undefined, en ? 'en-US' : 'zh-CN')}
          />
        )}
        {showRouteStatus && (
          <DetailRow
            name={label('activityDetailRouteStatus', '路由状态')}
            value={label(routeStatusKey, routeStatusKey)}
            tone="var(--md-sys-color-primary, #0284C7)"
          />
        )}
        {isDifferentAccount && log.host_account_email && (
          <DetailRow
            name={label('activityDetailHostAccount', '客户端当前账号')}
            value={displayEmail(log.host_account_email)}
          />
        )}
        {(accountEmail || log.is_official_passthrough) && (
          <DetailRow
            name={label('activityDetailRoutedAccount', '出口账号')}
            value={accountEmail ? displayEmail(accountEmail) : label('activityDetailOfficialAccount', '官方直连')}
          />
        )}
        {log.routed_account_id && (
          <DetailRow name={label('activityDetailRoutedAccountId', '账号 ID')} value={log.routed_account_id} mono />
        )}
        {decisionReasonText && (
          <DetailRow name={label('activityDetailDecisionReason', '选号决策')} value={decisionReasonText} />
        )}
        <DetailRow
          name={label('activityDetailRouteMode', '路由模式')}
          value={
            log.is_official_passthrough
              ? label('activityDetailPassthroughMode', '官方直连透传')
              : label('activityDetailForwardMode', '三方服务商转发 (BYOK)')
          }
        />
        {targetModel && <DetailRow name={label('activityDetailTargetModel', '目标匹配模型')} value={targetModel} mono />}
        {requestedModel && requestedModel !== targetModel && (
          <DetailRow name={label('activityDetailRequestedModel', '原始请求模型')} value={requestedModel} mono />
        )}
        {responseModel && (
          <DetailRow name={label('activityDetailResponseModel', '上游响应模型')} value={responseModel} mono />
        )}
        {!log.is_official_passthrough && log.provider_name && (
          <DetailRow name={label('activityDetailProvider', '接入服务商')} value={log.provider_name} />
        )}
      </SectionCard>

      {/* 4. Token 消耗明细 */}
      {hasTokenInfo && (
        <SectionCard title={label('activityDetailTokenSection', 'Token 消耗明细')}>
          <div className="grid grid-cols-3 gap-2">
            {displayContextTokens != null && (
              <MetricTile
                label={label('activityDetailContextTokens', '上下文 (Ctx)')}
                value={
                  contextUsagePercent != null && modelContextWindow != null && modelContextWindow > 0
                    ? `${formatTokens(displayContextTokens)} (${contextUsagePercent.toFixed(1)}% / ${formatCompactTokens(modelContextWindow)})`
                    : formatTokens(displayContextTokens)
                }
                emphasis
              />
            )}
            <MetricTile label={label('activityDetailPromptTokens', '输入 (Prompt)')} value={formatTokens(log.input_tokens)} />
            <MetricTile
              label={label('activityDetailCompletionTokens', '输出 (Completion)')}
              value={formatTokens(log.output_tokens)}
            />
              <MetricTile label={label('activityDetailTotalTokens', '总计 (Total)')} value={formatTokens(displayTotalTokens)} emphasis={displayContextTokens == null} />
          </div>
          {resolvedContextUsage && (
            <div className="mt-2 pt-3 border-t border-slate-200/70 dark:border-slate-800/70">
              <ContextUsageCardBody usage={resolvedContextUsage} embedded />
            </div>
          )}
          {(log.reasoning_tokens != null ||
            log.cache_read_tokens != null ||
            log.cache_write_tokens != null ||
            log.unattributed_tokens != null ||
            cacheHitRate != null) && (
            <div className="grid grid-cols-3 gap-2">
              <MetricTile
                label={label('activityDetailReasoningTokens', '推理 (Thinking)')}
                value={formatTokens(log.reasoning_tokens)}
              />
              <MetricTile
                label={label('activityDetailCacheReadTokens', '缓存读取 (Read)')}
                value={formatTokens(log.cache_read_tokens)}
              />
              {log.cache_write_tokens != null && (
                <MetricTile label={label('activityCacheWriteLabel', '缓存写入')} value={formatTokens(log.cache_write_tokens)} />
              )}
              {log.unattributed_tokens != null && (
                <MetricTile
                  label={label('activityDetailUnattributedTokens', '未归因')}
                  value={formatTokens(log.unattributed_tokens)}
                />
              )}
              {cacheHitRate != null && (
                <MetricTile
                  label={label('activityDetailCacheHitRate', '缓存命中率')}
                  value={`${cacheHitRate.toFixed(1)}%`}
                  tone="var(--md-sys-color-primary, #0284C7)"
                />
              )}
            </div>
          )}
        </SectionCard>
      )}

      {/* 5. 估算费用 */}
      {cost && (
        <SectionCard title={label('activityCostLabel', '估算费用')}>
          <div className="grid grid-cols-3 gap-2">
            <MetricTile
              label={label('activityCostLabel', '估算费用')}
              value={cost.label}
              tone="var(--md-sys-color-tertiary, #B45309)"
            />
            {savingsUsd != null && savingsUsd > 0 && (
              <MetricTile
                label={label('activityDetailSavings', '缓存节省')}
                value={savingsUsd < 0.001 ? '<$0.001' : `≈$${savingsUsd.toFixed(3)}`}
                tone="var(--md-sys-color-primary, #059669)"
              />
            )}
            {cacheHitRate != null && (
              <MetricTile
                label={label('activityDetailCacheHitRate', '缓存命中率')}
                value={`${cacheHitRate.toFixed(1)}%`}
              />
            )}
          </div>
          <p className="text-[10px] leading-relaxed" style={{ color: TEXT_TERTIARY }}>
            {cost.tooltip}
          </p>
        </SectionCard>
      )}

      {/* 6. 错误详情 */}
      {hasError && (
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
                  <span className="ml-1.5 font-mono text-[10px] opacity-60">{log.error_source}</span>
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
      )}

      {/* 7. 调试明细（Headers + 报文，仅开发者模式可见，1:1 对齐 CMP Debug 区块） */}
      {isDebugMode && (
        <SectionCard
          title={
            <span className="flex items-center gap-1.5">
              <FileCode className="h-3.5 w-3.5" style={{ color: 'var(--md-sys-color-primary)' }} />
              {label('activityDetailDebugSection', '调试明细 (Debug)')}
            </span>
          }
        >
          {loadingPayload ? (
            <div className="py-6 text-center text-xs" style={{ color: TEXT_TERTIARY }}>
              {label('activityDetailPayloadLoading', '正在检索存储报文...')}
            </div>
          ) : (
            <>
              {payload?.request_headers_json &&
                renderHeaderBlock(label('activityDetailRequestHeaders', '请求 Headers'), payload.request_headers_json)}
              {payload?.response_headers_json &&
                renderHeaderBlock(label('activityDetailResponseHeaders', '响应 Headers'), payload.response_headers_json)}
              {payload?.request_body && (
                <PayloadBodyBlock
                  label={label('activityDetailRequestBody', '请求内容 (Request Body)')}
                  raw={payload.request_body}
                  onCopy={handleCopy}
                  copiedField={copiedField}
                />
              )}
              {payload?.response_body && (
                <PayloadBodyBlock
                  label={label('activityDetailResponseBody', '响应内容 (Response Body)')}
                  raw={payload.response_body}
                  onCopy={handleCopy}
                  copiedField={copiedField}
                />
              )}
              {!payload?.request_headers_json &&
                !payload?.response_headers_json &&
                !payload?.request_body &&
                !payload?.response_body && (
                  <div
                    className="rounded-lg border border-dashed p-4 text-center text-xs"
                    style={{ borderColor: OUTLINE, color: TEXT_TERTIARY }}
                  >
                    {label(
                      'activityDetailPayloadDisabled',
                      '该请求没有可用的持久化报文（可能已被保留期清理）',
                    )}
                  </div>
                )}
            </>
          )}
        </SectionCard>
      )}
    </StudioDialogScaffold>
  );
};

/** 空值用 `—`，其余用千分位（与 CMP `formatTokens` 的缺失语义一致）。 */
