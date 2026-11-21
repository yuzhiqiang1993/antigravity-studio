import React, { useState } from 'react';
import { AlertTriangle, Check, Copy, FileCode, Router, Terminal } from 'lucide-react';
import type { ActivityLog, ActivityPayload } from '../../types';
import { useTranslation } from '../../i18n';
import { formatDateTime, formatDuration } from '../../utils/format';
import { accountPoolStrategyLabel } from '../../utils/accountPoolStrategy';
import { displayActivityEmail, maskActivityTextEmails } from '../../domain/activity/displayPrivacy';
import { activityTokenLabel } from '../../domain/activity/activityRow';
import { formatCompactTokens } from '../../domain/model/contextWindow';
import { ContextUsageCardBody } from '../ContextUsageIndicator';
import { StudioButton } from '../StudioButton';
import { type ActivityToolCall } from '../../domain/activity/endpointClassifier';
import { resolveToolActionSpec } from '../../utils/actionLabels.ts';
import {
  ERROR_SOURCE_KEYS,
  ERROR_SOURCE_LABELS,
  MAX_SAFE_RENDER_CHARS,
  parseHeaderEntries,
  tryPrettyJson,
  SURFACE_CARD,
  SURFACE_SUNKEN,
  OUTLINE,
  TEXT_PRIMARY,
  TEXT_SECONDARY,
  TEXT_TERTIARY,
  formatTokens,
} from '../../domain/activity/activityDetailHelpers';

/** 标题 + 分隔线 + 内容。 */
export const SectionCard: React.FC<{
  title: React.ReactNode;
  tone?: string;
  children: React.ReactNode;
}> = ({ title, tone, children }) => (
  <section
    className="rounded-xl border"
    style={{
      backgroundColor: `color-mix(in srgb, var(--md-sys-color-surface-variant, #E2E8F0) 45%, transparent)`,
      borderColor: `color-mix(in srgb, ${OUTLINE} 60%, transparent)`,
    }}
  >
    <div className="px-3.5 pt-3.5">
      <h3 className="text-xs font-bold" style={{ color: tone ?? TEXT_PRIMARY }}>
        {title}
      </h3>
      <div className="mt-2 border-t" style={{ borderColor: `color-mix(in srgb, ${OUTLINE} 50%, transparent)` }} />
    </div>
    <div className="space-y-2 px-3.5 pb-3.5 pt-2.5">{children}</div>
  </section>
);

/** 左标签右值，值可等宽/着色。 */
export const DetailRow: React.FC<{
  name: React.ReactNode;
  value: React.ReactNode;
  mono?: boolean;
  tone?: string;
}> = ({ name, value, mono, tone }) => (
  <div className="flex items-start justify-between gap-3 text-xs">
    <span className="shrink-0" style={{ color: TEXT_TERTIARY }}>
      {name}
    </span>
    <span
      className={`min-w-0 break-all text-right font-semibold ${mono ? 'font-mono select-text' : ''}`}
      style={{ color: tone ?? TEXT_PRIMARY }}
    >
      {value}
    </span>
  </div>
);

/** 小标签 + 数值。 */
export const MetricTile: React.FC<{
  label: React.ReactNode;
  value: React.ReactNode;
  tone?: string;
  emphasis?: boolean;
}> = ({ label, value, tone, emphasis }) => (
  <div
    className="rounded-lg border px-2 py-1.5"
    style={{
      backgroundColor: emphasis
        ? 'color-mix(in srgb, var(--md-sys-color-primary-container, #DBEAFE) 50%, transparent)'
        : SURFACE_CARD,
      borderColor: `color-mix(in srgb, ${OUTLINE} 50%, transparent)`,
    }}
  >
    <div className="text-[10px]" style={{ color: TEXT_TERTIARY }}>
      {label}
    </div>
    <div
      className="mt-0.5 font-mono text-sm font-bold"
      style={{ color: tone ?? (emphasis ? 'var(--md-sys-color-on-primary-container, #075985)' : TEXT_PRIMARY) }}
    >
      {value}
    </div>
  </div>
);

/** 请求/响应报文块：JSON 美化切换 + 超长截断保护。 */
export const PayloadBodyBlock: React.FC<{
  label: string;
  raw: string;
  onCopy: (text: string, field: string) => void;
  copiedField: string | null;
}> = ({ label, raw, onCopy, copiedField }) => {
  const [prettyMode, setPrettyMode] = useState(true);
  const [showFull, setShowFull] = useState(false);

  const pretty = React.useMemo(() => tryPrettyJson(raw), [raw]);
  const isJson = pretty !== raw;
  const rendered = prettyMode && isJson ? pretty : raw;
  const truncated = rendered.length > MAX_SAFE_RENDER_CHARS && !showFull;
  const display = truncated ? rendered.slice(0, MAX_SAFE_RENDER_CHARS) : rendered;
  const copyField = `body-${label}`;

  return (
    <div>
      <div className="mb-1 flex items-center justify-between gap-2">
        <div className="text-[11px] font-medium" style={{ color: TEXT_SECONDARY }}>
          {label}
        </div>
        <div className="flex items-center gap-1.5">
          {isJson && (
            <div className="flex overflow-hidden rounded-md border text-[10px]" style={{ borderColor: OUTLINE }}>
              {[true, false].map((prettyValue) => (
                <button
                  key={String(prettyValue)}
                  onClick={() => setPrettyMode(prettyValue)}
                  className="cursor-pointer px-1.5 py-0.5 transition-colors"
                  style={
                    prettyMode === prettyValue
                      ? { backgroundColor: 'var(--md-sys-color-primary)', color: 'var(--md-sys-color-on-primary)' }
                      : { backgroundColor: 'transparent', color: TEXT_TERTIARY }
                  }
                >
                  {prettyValue ? '美化' : '原始'}
                </button>
              ))}
            </div>
          )}
          <button
            onClick={() => onCopy(pretty, copyField)}
            className="flex cursor-pointer items-center gap-1 text-[10px]"
            style={{ color: TEXT_TERTIARY }}
            title="复制该段内容"
          >
            {copiedField === copyField ? <Check className="h-3 w-3" /> : <Copy className="h-3 w-3" />}
            <span>{copiedField === copyField ? '已复制' : '复制'}</span>
          </button>
        </div>
      </div>
      <pre
        className="max-h-48 select-text overflow-y-auto whitespace-pre-wrap break-all rounded-xl border p-3 font-mono text-[11px]"
        style={{ backgroundColor: SURFACE_SUNKEN, borderColor: OUTLINE, color: TEXT_SECONDARY }}
      >
        {display}
        {truncated && `\n...（已截断，共 ${rendered.length} 字符）`}
      </pre>
      {truncated && (
        <button
          onClick={() => setShowFull(true)}
          className="mt-1 cursor-pointer text-[10px]"
          style={{ color: 'var(--studio-text-accent, #075985)' }}
        >
          显示全文（{rendered.length} 字符）
        </button>
      )}
    </div>
  );
};

/** 请求/响应 Headers 展示块：键值对列表 + 原始文本回退 + 复制。 */
export const PayloadHeaderBlock: React.FC<{
  title: string;
  raw?: string | null;
  onCopy: (text: string, field: string) => void;
  copiedField: string | null;
}> = ({ title, raw, onCopy, copiedField }) => {
  if (!raw || raw.trim() === '') return null;
  const entries = parseHeaderEntries(raw);
  const copyField = `hdr-${title}`;

  return (
    <div>
      <div className="mb-1 flex items-center justify-between gap-2">
        <div className="text-[11px] font-medium" style={{ color: TEXT_SECONDARY }}>
          {title}
        </div>
        <button
          onClick={() => onCopy(tryPrettyJson(raw), copyField)}
          className="flex cursor-pointer items-center gap-1 text-[10px]"
          style={{ color: TEXT_TERTIARY }}
          title="复制该段内容"
        >
          {copiedField === copyField ? <Check className="h-3 w-3" /> : <Copy className="h-3 w-3" />}
          <span>{copiedField === copyField ? '已复制' : '复制'}</span>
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

/** 结构化工具调用卡片。 */
export const ToolProgressBlock: React.FC<{
  toolCalls: ActivityToolCall[];
  toolCallName?: string | null;
  actionTarget?: string | null;
  isPrivacyMode: boolean;
  onCopy: (text: string, field: string) => void;
  copiedField: string | null;
}> = ({ toolCalls, toolCallName, actionTarget, isPrivacyMode, onCopy, copiedField }) => {
  const { s, language } = useTranslation();
  const en = language === 'en-US';
  const dict: Record<string, string> = s;
  const label = (key: string, fallback: string) => dict[key] || fallback;
  const displayToolText = (text: string) => maskActivityTextEmails(text, isPrivacyMode);
  const items: ActivityToolCall[] =
    toolCalls.length > 0
      ? toolCalls
      : toolCallName
        ? [{ name: toolCallName, target: actionTarget ?? undefined }]
        : [];

  if (items.length === 0) return null;

  return (
    <SectionCard
      title={
        <span className="flex items-center justify-between gap-2">
          <span className="flex items-center gap-1.5">
            <Terminal className="h-3.5 w-3.5" style={{ color: 'var(--md-sys-color-primary)' }} />
            {label('activityToolProgressTitle', '工具执行')}
          </span>
          <span className="text-[11px] font-normal" style={{ color: TEXT_TERTIARY }}>
            {label('activityToolCount', '共 $count 个动作').replace('$count', String(items.length))}
          </span>
        </span>
      }
    >
      {items.map((tool, idx) => {
        const spec = resolveToolActionSpec(tool.name);
        const action = spec.category;
        const friendlyAction = en ? spec.en : spec.zh;

        const copyKey = `tool-target-${idx}`;
        const displayId = tool.id ? displayToolText(tool.id) : '';

        return (
          <div
            key={tool.id || `${tool.name}-${idx}`}
            className="space-y-2 rounded-lg border p-2.5"
            style={{ backgroundColor: SURFACE_CARD, borderColor: `color-mix(in srgb, ${OUTLINE} 70%, transparent)` }}
          >
            <div className="flex items-center justify-between gap-2">
              <div className="flex min-w-0 items-center gap-2">
                <span className="rounded border px-2 py-0.5 text-[11px] font-bold studio-badge-info">
                  {friendlyAction}
                </span>
                <span className="truncate font-mono text-xs font-medium" style={{ color: TEXT_PRIMARY }}>
                  {displayToolText(tool.name)}
                </span>
              </div>
              {tool.id && (
                <span className="shrink-0 font-mono text-[10px]" style={{ color: TEXT_TERTIARY }}>
                  ID: {displayId.length > 18 ? `${displayId.slice(0, 18)}…` : displayId}
                </span>
              )}
            </div>

            {tool.target && (
              <div>
                {action === 'command_exec' ? (
                  <div className="relative">
                    <pre
                      className="select-text whitespace-pre-wrap break-all rounded-md border p-2.5 pr-14 font-mono text-[11px]"
                      style={{
                        backgroundColor: SURFACE_SUNKEN,
                        borderColor: OUTLINE,
                        color: 'var(--md-sys-color-on-surface, #0F172A)',
                      }}
                    >
                      $ {displayToolText(tool.target)}
                    </pre>
                    <button
                      type="button"
                      onClick={() => onCopy(displayToolText(tool.target!), copyKey)}
                      className="absolute right-2 top-2 flex cursor-pointer items-center gap-1 rounded border px-1.5 py-0.5 font-mono text-[10px]"
                      style={{ backgroundColor: SURFACE_CARD, borderColor: OUTLINE, color: TEXT_TERTIARY }}
                      title={en ? 'Copy command' : '复制命令'}
                    >
                      {copiedField === copyKey ? <Check className="h-3 w-3" /> : <Copy className="h-3 w-3" />}
                      <span>{copiedField === copyKey ? label('commonCopied', '已复制') : en ? 'Copy' : '复制'}</span>
                    </button>
                  </div>
                ) : (
                  <div
                    className="flex select-text items-center justify-between gap-2 rounded-md border p-2 font-mono text-xs"
                    style={{ backgroundColor: SURFACE_SUNKEN, borderColor: OUTLINE, color: TEXT_SECONDARY }}
                  >
                    <span className="truncate">{displayToolText(tool.target)}</span>
                    <button
                      type="button"
                      onClick={() => onCopy(displayToolText(tool.target!), copyKey)}
                      className="shrink-0 cursor-pointer"
                      style={{ color: TEXT_TERTIARY }}
                      title={en ? 'Copy target' : '复制目标'}
                    >
                      {copiedField === copyKey ? <Check className="h-3 w-3" /> : <Copy className="h-3 w-3" />}
                    </button>
                  </div>
                )}
              </div>
            )}

            {tool.summary && (
              <div className="text-xs leading-relaxed" style={{ color: TEXT_SECONDARY }}>
                {displayToolText(tool.summary)}
              </div>
            )}
          </div>
        );
      })}
    </SectionCard>
  );
};

/** 0. 调用用途与结果板块 */
export const ActivityPurposeSection: React.FC<{
  purposeMeta: any;
  phaseLabel: string | null;
  isPrivacyMode: boolean;
  en: boolean;
  s: Record<string, string>;
  label: (key: string, fallback: string) => string;
  copiedField: string | null;
  onCopy: (text: string, field: string) => void;
}> = ({
  purposeMeta,
  phaseLabel,
  isPrivacyMode,
  en,
  s,
  label,
  copiedField,
  onCopy,
}) => {
  const {
    purpose,
    compressionMetrics,
    compression,
    isStudioTitleGen,
    compressionText,
    purposeTriggerReason,
    inspectTargetText,
    verdictText,
    showPurposeSection,
  } = purposeMeta;

  if (!showPurposeSection) return null;

  return (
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
                onClick={() => onCopy(maskActivityTextEmails(purpose.pendingTarget!, isPrivacyMode), 'inspect-target')}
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
  );
};

/** 2. 时延与吞吐板块 */
export const ActivityTimingSection: React.FC<{
  log: ActivityLog;
  isPending: boolean;
  durationMs: number;
  firstTokenMs: number | null;
  firstTextMs: number | null;
  generationMs: number | null;
  generationTps: number | null;
  throughputTps: number | null;
  speedReasonText: string;
  segments: Array<{ label: string; ms: number; color: string }>;
  label: (key: string, fallback: string) => string;
}> = ({
  log,
  isPending,
  durationMs,
  firstTokenMs,
  firstTextMs,
  generationMs,
  generationTps,
  throughputTps,
  speedReasonText,
  segments,
  label,
}) => (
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
);

/** 3. 路由与调用信息板块 */
export const ActivityRouteSection: React.FC<{
  log: ActivityLog;
  purposeMeta: any;
  routeMeta: any;
  isPrivacyMode: boolean;
  en: boolean;
  label: (key: string, fallback: string) => string;
}> = ({ log, purposeMeta, routeMeta, isPrivacyMode, en, label }) => {
  const { purpose, sessionTitle, compressionText, toolName, actionText } = purposeMeta;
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
  } = routeMeta;

  const displayEmail = (email?: string | null) =>
    displayActivityEmail(email, isPrivacyMode, label('activityDetailOfficialAccount', '官方直连'));

  return (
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
  );
};

/** 4. Token 消耗明细板块 */
export const ActivityTokenSection: React.FC<{
  log: ActivityLog;
  tokenMetrics: any;
  label: (key: string, fallback: string) => string;
}> = ({ log, tokenMetrics, label }) => {
  const {
    displayTotalTokens,
    displayContextTokens,
    resolvedContextUsage,
    modelContextWindow,
    contextUsagePercent,
    hasTokenInfo,
    cacheHitRate,
  } = tokenMetrics;

  if (!hasTokenInfo) return null;

  return (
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
        <MetricTile
          label={label('activityDetailTotalTokens', '总计 (Total)')}
          value={formatTokens(displayTotalTokens)}
          emphasis={displayContextTokens == null}
        />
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
  );
};

/** 5. 估算费用板块 */
export const ActivityCostSection: React.FC<{
  tokenMetrics: any;
  label: (key: string, fallback: string) => string;
}> = ({ tokenMetrics, label }) => {
  const { cost, savingsUsd, cacheHitRate } = tokenMetrics;
  if (!cost) return null;

  return (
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
  );
};

/** 6. 错误详情板块 */
export const ActivityErrorSection: React.FC<{
  log: ActivityLog;
  statusMeta: any;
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

/** 7. 调试明细板块 */
export const ActivityDebugSection: React.FC<{
  isDebugMode: boolean;
  loadingPayload: boolean;
  payload: ActivityPayload | null;
  copiedField: string | null;
  onCopy: (text: string, field: string) => void;
  label: (key: string, fallback: string) => string;
}> = ({ isDebugMode, loadingPayload, payload, copiedField, onCopy, label }) => {
  if (!isDebugMode) return null;

  return (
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
              onCopy={onCopy}
              copiedField={copiedField}
            />
          )}
          {payload?.response_headers_json && (
            <PayloadHeaderBlock
              title={label('activityDetailResponseHeaders', '响应 Headers')}
              raw={payload.response_headers_json}
              onCopy={onCopy}
              copiedField={copiedField}
            />
          )}
          {payload?.request_body && (
            <PayloadBodyBlock
              label={label('activityDetailRequestBody', '请求内容 (Request Body)')}
              raw={payload.request_body}
              onCopy={onCopy}
              copiedField={copiedField}
            />
          )}
          {payload?.response_body && (
            <PayloadBodyBlock
              label={label('activityDetailResponseBody', '响应内容 (Response Body)')}
              raw={payload.response_body}
              onCopy={onCopy}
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
  );
};
