import React from 'react';
import { Check, Copy, Terminal } from 'lucide-react';
import { useTranslation } from '../../i18n';
import { maskActivityTextEmails } from '../../domain/activity/displayPrivacy';
import { type ActivityToolCall } from '../../domain/activity/endpointClassifier';
import { resolveToolActionSpec } from '../../utils/actionLabels.ts';
import { SURFACE_CARD, SURFACE_SUNKEN, OUTLINE, TEXT_PRIMARY, TEXT_SECONDARY, TEXT_TERTIARY } from '../../domain/activity/activityDetailHelpers';
import { CopyableTarget, SectionCard } from './ActivityDetailPrimitives';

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
                  <CopyableTarget
                    text={displayToolText(tool.target)}
                    prefix="$ "
                    copyTitle={en ? 'Copy command' : '复制命令'}
                    copied={copiedField === copyKey}
                    buttonLabel={copiedField === copyKey ? label('commonCopied', '已复制') : en ? 'Copy' : '复制'}
                    onCopy={(text) => onCopy(text, copyKey)}
                  />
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
