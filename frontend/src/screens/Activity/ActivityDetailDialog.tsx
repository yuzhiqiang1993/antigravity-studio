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
import { StatusBadge } from '../../components/StatusBadge';
import { useModelStore } from '../../stores/useModelStore';
import { useSessionStore } from '../../stores/useSessionStore';
import { displayActivityEmail, maskActivityTextEmails } from './displayPrivacy';
import { activityGenerationTps, activityThroughputTps, activityTokenLabel } from './activityRow';
import { formatCompactTokens } from '../../utils/modelContextWindow';
import { ContextUsageCardBody } from '../../components/ContextUsageIndicator';
import { useTranslation } from '../../i18n';
import { extractToolCalls, resolveEndpointPhaseLabel } from './endpointClassifier';
import { extractActionTarget } from './ActivityStreamRow';
import {
  ERROR_SOURCE_LABELS,
  ERROR_SOURCE_KEYS,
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
  PayloadHeaderBlock,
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

  const {
    hasError,
    isCancelled,
    isPending,
    statusVariant,
    statusText,
    errorMessage,
    errorTone,
    errorSurface,
  } = resolveActivityStatusMeta(log, label, s.activityStatusFailed);
  const displayEmail = (email?: string | null) =>
    displayActivityEmail(email, isPrivacyMode, label('activityDetailOfficialAccount', '官方直连'));

  // ===== 成本 / Token =====
  const extraMetadata = parseActivityExtraMetadata(log.extra_metadata_json);
  const {
    cost,
    displayTotalTokens,
    displayContextTokens,
    identity,
    resolvedContextUsage,
    modelContextWindow,
    contextUsagePercent,
    hasTokenInfo,
    savingsUsd,
    cacheHitRate,
  } = resolveActivityTokenMetrics(log, appConfig, officialCatalog, en, extraMetadata);

  // ===== 时延分解：不单独断言 Prefill，CMP 明确无法区分排队/预填充/思考 =====
  const durationMs = log.duration_ms ?? 0;
  const firstTokenMs = log.first_token_ms != null ? Number(log.first_token_ms) : null;
  const firstTextMs = log.first_text_ms != null && log.first_text_ms > 0 ? log.first_text_ms : null;
  const generationMs = log.generation_duration_ms != null ? Number(log.generation_duration_ms) : null;
  const generationTps = activityGenerationTps(log);
  const throughputTps = activityThroughputTps(log);
  const speedReasonText = resolveSpeedReasonText(log.speed_unmeasurable_reason, label);
  const segments = buildActivityTimingSegments(durationMs, firstTokenMs, generationMs, en, label);

  // ===== 路由与上下文归因（1:1 对齐 CMP ActivityDetailDialog 路由区块）=====
  const phaseLabel = resolveEndpointPhaseLabel(log, en);
  const {
    purpose,
    compressionMetrics,
    sessionTitle,
    compression,
    isStudioTitleGen,
    compressionText,
    purposeTriggerReason,
    inspectTargetText,
    verdictText,
    showPurposeSection,
    toolName,
    actionText,
  } = resolveActivityPurposeMeta(log, storeSessions, en, label);
  const {
    targetModel,
    requestedModel,
    responseModel,
    strategy,
    isDifferentAccount,
    routeStatusKey,
    showRouteStatus,
    accountEmail,
    decisionReasonText,
  } = resolveActivityRouteMeta(log, identity, extraMetadata);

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
          {compression === 'prompt_optimize' && (
            <>
              <p className="text-xs leading-relaxed" style={{ color: TEXT_SECONDARY }}>
                {s.activityPromptOptimizeResultHint}
              </p>
              {purpose?.promptOptimizeOperationId && (
                <DetailRow
                  name={s.activityPromptOptimizeOperationId}
                  value={purpose.promptOptimizeOperationId}
                  mono
                />
              )}
            </>
          )}
          {isStudioTitleGen && (
            <>
              <p className="text-xs leading-relaxed" style={{ color: TEXT_SECONDARY }}>
                {s.activitySessionTitleResultHint}
              </p>
              {purpose?.titleGenerationOperationId && (
                <DetailRow
                  name={s.activitySessionTitleOperationId}
                  value={purpose.titleGenerationOperationId}
                  mono
                />
              )}
            </>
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
                        <span className="ml-1.5 text-[10.5px] text-[var(--studio-text-muted)]">({en ? 'Estimated' : '参考上轮估算'})</span>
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
                    <span className="text-[var(--studio-text-warning)]">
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
                  tone="var(--studio-text-success, #064E3B)"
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
            tone="var(--studio-text-info, #075985)"
          />
          <MetricTile
            label={label('activityDetailFirstToken', '首字生成延迟 (TTFT)')}
            value={firstTokenMs != null ? formatDuration(firstTokenMs) : '—'}
            tone="var(--studio-text-accent, #075985)"
          />
          <MetricTile
            label={label('activityDetailGenerationDuration', '生成吐字耗时')}
            value={generationMs != null ? formatDuration(generationMs) : '—'}
            tone="var(--studio-text-secondary, #334155)"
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
            tone="var(--studio-text-accent, #075985)"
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
              backgroundColor: 'var(--studio-badge-warning-bg, #FBF0D9)',
              borderColor: 'var(--studio-badge-warning-border)',
              color: 'var(--studio-badge-warning-fg, #78350F)',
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
              <div className="text-[11px]">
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
            tone="var(--studio-text-accent, #075985)"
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
            <div className="mt-2 pt-3 border-t border-[color-mix(in_srgb,var(--md-sys-color-outline-variant)_60%,transparent)]">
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
                  tone="var(--studio-text-accent, #075985)"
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
              tone="var(--studio-text-warning, #78350F)"
            />
            {savingsUsd != null && savingsUsd > 0 && (
              <MetricTile
                label={label('activityDetailSavings', '缓存节省')}
                value={savingsUsd < 0.001 ? '<$0.001' : `≈$${savingsUsd.toFixed(3)}`}
                tone="var(--studio-text-success, #064E3B)"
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
              {payload?.request_headers_json && (
                <PayloadHeaderBlock
                  title={label('activityDetailRequestHeaders', '请求 Headers')}
                  raw={payload.request_headers_json}
                  onCopy={handleCopy}
                  copiedField={copiedField}
                />
              )}
              {payload?.response_headers_json && (
                <PayloadHeaderBlock
                  title={label('activityDetailResponseHeaders', '响应 Headers')}
                  raw={payload.response_headers_json}
                  onCopy={handleCopy}
                  copiedField={copiedField}
                />
              )}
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
