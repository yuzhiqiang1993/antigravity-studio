import React, { useState } from 'react';
import { Check, Copy, Terminal } from 'lucide-react';
import { useTranslation } from '../../i18n';
import { maskActivityTextEmails } from './displayPrivacy';
import { type ActivityToolCall } from './endpointClassifier';
import { resolveToolActionSpec } from '../../utils/actionLabels.ts';
import {
  MAX_SAFE_RENDER_CHARS,
  parseHeaderEntries,
  tryPrettyJson,
  SURFACE_CARD,
  SURFACE_SUNKEN,
  OUTLINE,
  TEXT_PRIMARY,
  TEXT_SECONDARY,
  TEXT_TERTIARY,
} from './activityDetailHelpers';

/** CMP `DetailSectionCard`：标题 + 分隔线 + 内容。 */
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

/** CMP `DetailItemRow`：左标签右值，值可等宽/着色。 */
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

/** CMP `TokenMetricBadge`：小标签 + 数值。 */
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

/** 请求/响应报文块：JSON 美化切换 + 超长截断保护（1:1 对齐 CMP ActivityDetailPayloadBlocks）。 */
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

/** 结构化工具调用卡片（1:1 对齐 CMP ActivityToolProgress）。 */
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
