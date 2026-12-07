import React, { useCallback, useEffect, useState } from 'react';
import { ArrowRight, Bot, Copy, GitBranch, Loader2, RefreshCw } from 'lucide-react';
import { readableModelName } from '../../../domain/model/modelDisplayName';
import { useConfigStore } from '../../../stores/useConfigStore';
import { StudioApi } from '../../../ipc/bindings';
import type { SessionSubagentNode, SessionSubagentTree } from '../../../types/ipc';
import { useCopyFeedback } from '../../../hooks/useCopyFeedback';
import { useTranslation } from '../../../i18n';
import { readErrorMessage } from '../../../utils/errorMessage';
import { StatusBadge } from '../../../components/ui/StatusBadge';
import { formatDuration, formatTokensCompact } from '../../../utils/format';

export interface SessionSubagentTreePanelProps {
  sessionId: string;
  activeSubagentCount?: number;
  onCopySubagentId?: (id: string) => void;
}

function formatUsd(usd?: number): string {
  if (!usd || usd <= 0) return '$0.00';
  if (usd < 0.001) return `$${usd.toFixed(4)}`;
  return `$${usd.toFixed(3)}`;
}

/** 展开于主会话行底部的子代理谱系树与父子开销拆解面板。 */
export const SessionSubagentTreePanel: React.FC<SessionSubagentTreePanelProps> = ({
  sessionId,
  activeSubagentCount = 0,
  onCopySubagentId,
}) => {
  const { t } = useTranslation();
  const [tree, setTree] = useState<SessionSubagentTree | null>(null);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<string | null>(null);

  const loadTree = useCallback(async () => {
    setLoading(true);
    setError(null);
    try {
      const result = await StudioApi.getSessionSubagents(sessionId);
      setTree(result);
    } catch (err: unknown) {
      setError(readErrorMessage(err) || t('sessionsSubagentTreeLoadFailed'));
    } finally {
      setLoading(false);
    }
  }, [sessionId, t]);

  useEffect(() => {
    let cancelled = false;
    setLoading(true);
    setError(null);
    void StudioApi.getSessionSubagents(sessionId)
      .then((result) => {
        if (!cancelled) setTree(result);
      })
      .catch((err: unknown) => {
        if (!cancelled) setError(readErrorMessage(err) || t('sessionsSubagentTreeLoadFailed'));
      })
      .finally(() => {
        if (!cancelled) setLoading(false);
      });
    return () => {
      cancelled = true;
    };
  }, [sessionId, activeSubagentCount, t]);

  return (
    <div
      onClick={(e) => e.stopPropagation()}
      className="border-t border-[color-mix(in_srgb,var(--md-sys-color-outline-variant)_45%,transparent)] bg-[color-mix(in_srgb,var(--md-sys-color-surface-container)_48%,var(--md-sys-color-surface))] px-4 py-3 text-xs select-text"
    >
      {loading && !tree ? (
        <div className="flex items-center gap-2 py-2 text-[var(--studio-text-secondary)]">
          <Loader2 size={13} className="animate-spin text-[var(--md-sys-color-primary)]" />
          <span>{t('sessionsSubagentTreeLoading')}</span>
        </div>
      ) : error && !tree ? (
        <div className="flex items-center justify-between gap-2 py-1 text-[var(--md-sys-color-error)]">
          <span>{error}</span>
          <button
            type="button"
            onClick={() => void loadTree()}
            className="cursor-pointer rounded border border-current px-2 py-0.5 text-[11px] hover:opacity-80"
          >
            {t('commonRetry')}
          </button>
        </div>
      ) : !tree || (tree.nodes.length === 0 && tree.subagent_calls === 0) ? (
        <div className="py-1 text-[var(--studio-text-muted)]">{t('sessionsSubagentTreeEmpty')}</div>
      ) : (
        <div className="flex flex-col gap-2.5">
          <SubagentBreakdownHeader tree={tree} refreshing={loading} onRefresh={() => void loadTree()} />
          <div className="flex flex-col gap-1.5">
            {tree.nodes.map((node) => (
              <SubagentTreeNodeRow key={node.id} node={node} onCopyId={onCopySubagentId} />
            ))}
          </div>
        </div>
      )}
    </div>
  );
};

interface SubagentBreakdownHeaderProps {
  tree: SessionSubagentTree;
  refreshing: boolean;
  onRefresh: () => void;
}

const SubagentBreakdownHeader: React.FC<SubagentBreakdownHeaderProps> = ({ tree, refreshing, onRefresh }) => {
  const { t } = useTranslation();
  const callsUnit = t('sessionsSubagentCallsUnit');
  const totalTok = Math.max(tree.combined_total_tokens, 0);
  const mainRatio = totalTok > 0 ? Math.min(100, Math.round((tree.main_total_tokens / totalTok) * 100)) : 0;
  const subRatio = totalTok > 0 ? 100 - mainRatio : 0;

  return (
    <div className="flex flex-col gap-1.5 rounded-lg border border-[color-mix(in_srgb,var(--md-sys-color-outline-variant)_45%,transparent)] bg-[var(--md-sys-color-surface)] px-3 py-2">
      <div className="flex flex-wrap items-center justify-between gap-x-4 gap-y-1 text-[11px]">
        <div className="flex flex-wrap items-center gap-3">
          <span className="inline-flex items-center gap-1.5 font-medium text-[var(--md-sys-color-on-surface)]">
            <span className="h-2 w-2 rounded-full bg-[var(--md-sys-color-primary)]" />
            {t('sessionsSubagentMainLabel')}：
            <span className="font-mono tabular-nums">
              {tree.main_calls} {callsUnit} · {formatTokensCompact(tree.main_total_tokens)} · {formatUsd(tree.main_cost_usd)}
            </span>
          </span>
          <span className="inline-flex items-center gap-1.5 font-medium text-[var(--md-sys-color-on-surface)]">
            <span className="h-2 w-2 rounded-full bg-[var(--studio-status-success)]" />
            {t('sessionsSubagentChildrenLabel')}：
            <span className="font-mono tabular-nums">
              {tree.subagent_calls} {callsUnit} · {formatTokensCompact(tree.subagent_total_tokens)} · {formatUsd(tree.subagent_cost_usd)}
            </span>
          </span>
        </div>

        <div className="flex items-center gap-2">
          <span className="font-mono text-[11px] font-semibold tabular-nums text-[var(--md-sys-color-on-surface-variant)]">
            {t('sessionsSubagentCombinedLabel')} {formatTokensCompact(tree.combined_total_tokens)} · {formatUsd(tree.combined_cost_usd)}
          </span>
          <button
            type="button"
            onClick={onRefresh}
            title={t('commonReload')}
            className="cursor-pointer rounded p-1 text-[var(--studio-icon-muted)] transition-colors hover:bg-[color-mix(in_srgb,var(--md-sys-color-surface-variant)_60%,transparent)] hover:text-[var(--md-sys-color-on-surface)]"
          >
            <RefreshCw size={12} className={refreshing ? 'animate-spin' : ''} />
          </button>
        </div>
      </div>

      {totalTok > 0 && (
        <div className="flex h-1.5 w-full overflow-hidden rounded-full bg-[color-mix(in_srgb,var(--md-sys-color-surface-variant)_75%,transparent)]">
          <div className="h-full bg-[var(--md-sys-color-primary)] transition-all" style={{ width: `${mainRatio}%` }} />
          <div className="h-full bg-[var(--studio-status-success)] transition-all" style={{ width: `${subRatio}%` }} />
        </div>
      )}
    </div>
  );
};

const SubagentTreeNodeRow: React.FC<{ node: SessionSubagentNode; onCopyId?: (id: string) => void }> = ({
  node,
  onCopyId,
}) => {
  const { t } = useTranslation();
  const { copiedKey, markCopied, triggerCopy } = useCopyFeedback<'id'>(1200);
  const copied = copiedKey === 'id';
  const indentPx = Math.max(0, Math.min(node.depth - 1, 5)) * 16;
  const title = node.role?.trim() || node.type_name?.trim() || node.id.slice(0, 8);
  const config = useConfigStore((state) => state.config);
  const actualModel = readableModelName(node.model_id || '', node.display_model || '', config);
  const requestedModel = readableModelName(node.requested_model_id || '', '', config);
  const isRewritten = Boolean(node.policy_match && requestedModel && actualModel
    && node.requested_model_id !== node.model_id && requestedModel !== actualModel);
  const statusBadge = resolveSubagentStatusBadge(node.status, node.action_label, t);

  const handleCopy = () => {
    if (onCopyId) {
      onCopyId(node.id);
      markCopied('id');
    } else {
      void triggerCopy('id', node.id);
    }
  };

  return (
    <div
      style={{ marginLeft: `${indentPx}px` }}
      className="flex flex-col gap-1 rounded-lg border border-[color-mix(in_srgb,var(--md-sys-color-outline-variant)_42%,transparent)] bg-[var(--md-sys-color-surface)] px-3 py-2"
    >
      <div className="flex flex-wrap items-center justify-between gap-2">
        <div className="flex min-w-0 flex-wrap items-center gap-1.5">
          {node.depth > 1 ? (
            <GitBranch size={12} className="shrink-0 text-[var(--studio-icon-muted)]" />
          ) : (
            <Bot size={12} className="shrink-0 text-[var(--md-sys-color-primary)]" />
          )}
          <span className="truncate font-semibold text-[var(--md-sys-color-on-surface)]">{title}</span>
          {node.type_name && node.type_name !== title && (
            <span className="rounded bg-[color-mix(in_srgb,var(--md-sys-color-surface-variant)_65%,transparent)] px-1.5 py-0.5 font-mono text-[10px] text-[var(--md-sys-color-on-surface-variant)]">
              {node.type_name}
            </span>
          )}
          {node.role_bucket && (
            <span className="rounded bg-[color-mix(in_srgb,var(--md-sys-color-primary)_10%,transparent)] px-1.5 py-0.5 font-mono text-[10px] text-[var(--studio-text-accent)]">
              role:{node.role_bucket}
            </span>
          )}
          <StatusBadge variant={statusBadge.variant} label={statusBadge.label} ping={node.status === 'streaming'} size="sm" />
          <button
            type="button"
            onClick={handleCopy}
            title={node.id}
            className="inline-flex cursor-pointer items-center gap-1 rounded px-1 py-0.5 font-mono text-[10px] text-[var(--studio-text-muted)] transition-colors hover:bg-[color-mix(in_srgb,var(--md-sys-color-surface-variant)_60%,transparent)] hover:text-[var(--md-sys-color-on-surface)]"
          >
            <Copy size={10} />
            {copied ? 'OK' : node.id.slice(0, 8)}
          </button>
        </div>

        <div className="flex flex-wrap items-center gap-2 font-mono text-[11px] tabular-nums text-[var(--md-sys-color-on-surface-variant)]">
          <span>{node.call_count} {t('sessionsSubagentCallsUnit')}</span>
          <span>·</span>
          <span>{formatTokensCompact(node.total_tokens)} tok</span>
          {node.estimated_cost_usd > 0 && (
            <>
              <span>·</span>
              <span>{formatUsd(node.estimated_cost_usd)}</span>
            </>
          )}
          {Boolean(node.duration_ms && node.duration_ms > 0) && (
            <>
              <span>·</span>
              <span>{formatDuration(node.duration_ms)}</span>
            </>
          )}
        </div>
      </div>

      {(actualModel || node.policy_match || node.task) && (
        <div className="flex flex-wrap items-center justify-between gap-2 text-[11px] text-[var(--studio-text-secondary)]">
          <div className="min-w-0 flex-1 truncate">{node.task || ''}</div>
          {(actualModel || node.policy_match) && (
            <div className="flex shrink-0 items-center gap-1.5 font-mono text-[10.5px]">
              {isRewritten ? (
                <span className="inline-flex items-center gap-1 text-[var(--studio-text-accent)]">
                  <span className="line-through opacity-65">{requestedModel}</span>
                  <ArrowRight size={10} />
                  <span className="font-semibold">{actualModel}</span>
                </span>
              ) : actualModel ? (
                <span>{actualModel}</span>
              ) : null}
              {node.policy_match && (
                <span className="rounded border border-[color-mix(in_srgb,var(--md-sys-color-outline-variant)_60%,transparent)] px-1.5 py-0.5 text-[10px] text-[var(--md-sys-color-on-surface-variant)]">
                  {node.policy_match}
                </span>
              )}
            </div>
          )}
        </div>
      )}
    </div>
  );
};

function resolveSubagentStatusBadge(
  status: string,
  actionLabel: string | undefined,
  t: ReturnType<typeof useTranslation>['t'],
): { variant: 'active' | 'warning' | 'error' | 'neutral'; label: string } {
  switch (status) {
    case 'streaming':
      return { variant: 'active', label: actionLabel?.trim() || t('sessionsSubagentStatusStreaming') };
    case 'waiting':
      return { variant: 'warning', label: t('sessionsSubagentStatusWaiting') };
    case 'error':
      return { variant: 'error', label: t('sessionsSubagentStatusError') };
    case 'killed':
      return { variant: 'neutral', label: t('sessionsSubagentStatusKilled') };
    default:
      return { variant: 'neutral', label: t('sessionsSubagentStatusDone') };
  }
}
