import React, { useState, useMemo } from 'react';
import { FolderInput, Folder, Search, Check, CornerDownRight, X } from 'lucide-react';
import { StudioDialogScaffold } from '../../../components/StudioDialogScaffold';
import { StudioButton } from '../../../components/StudioButton';
import { StudioTextField } from '../../../components/StudioTextField';
import { useTranslation } from '../../../i18n';
import type { SessionSummary } from '../types';
import { sanitizeWorkspacePath, workspaceFileName } from '../filterAndSorter';

interface MoveWorkspaceDialogProps {
  sessions: SessionSummary[];
  availableWorkspaces: string[];
  workspaceSessionCounts?: Record<string, number>;
  onDismiss: () => void;
  onConfirm: (targetWorkspace: string) => Promise<void>;
}

/**
 * 迁移会话所属工作区对话框。
 */
export const MoveWorkspaceDialog: React.FC<MoveWorkspaceDialogProps> = ({
  sessions,
  availableWorkspaces,
  workspaceSessionCounts = {},
  onDismiss,
  onConfirm,
}) => {
  const { t } = useTranslation();
  const [searchQuery, setSearchQuery] = useState('');
  const [selectedWorkspace, setSelectedWorkspace] = useState<string | null>(null);
  const [customPath, setCustomPath] = useState('');
  const [isSubmitting, setIsSubmitting] = useState(false);

  const isMultiple = sessions.length > 1;
  const currentWorkspace = sessions[0]?.workspacePath || '';

  // 候选工作区列表（排序：去重 + 排序）
  const filteredWorkspaces = useMemo(() => {
    const query = searchQuery.trim().toLowerCase();
    const list = availableWorkspaces.filter((ws) => {
      if (!ws) return false;
      if (!query) return true;
      const clean = sanitizeWorkspacePath(ws).toLowerCase();
      const fn = workspaceFileName(ws).toLowerCase();
      return clean.includes(query) || fn.includes(query);
    });
    return list;
  }, [availableWorkspaces, searchQuery]);

  const effectiveTarget = selectedWorkspace || sanitizeWorkspacePath(customPath);
  // 同目录仍可重试宿主同步：Studio 的归属显示可能已更新，但宿主缓存尚未确认。
  const isValidTarget = Boolean(effectiveTarget);

  const handleSubmit = async () => {
    if (!isValidTarget || isSubmitting) return;
    setIsSubmitting(true);
    try {
      await onConfirm(effectiveTarget);
      onDismiss();
    } finally {
      setIsSubmitting(false);
    }
  };

  return (
    <StudioDialogScaffold
      title={
        isMultiple
          ? `${t('sessionsBatchMove' as never) || '批量迁移工作区'} (${sessions.length})`
          : t('sessionsMoveWorkspace' as never) || '迁移所属工作区'
      }
      subtitle={
        isMultiple
          ? `将已选中的 ${sessions.length} 个会话迁移归档至指定的工作区工程目录`
          : `当前位于：${workspaceFileName(currentWorkspace) || currentWorkspace || '未归类工作区'}`
      }
      icon={<FolderInput size={20} />}
      maxWidth={560}
      onDismiss={onDismiss}
      actions={
        <div className="flex w-full items-center justify-end gap-2">
          <StudioButton variant="outlined" onClick={onDismiss}>
            {t('commonCancel' as never) || '取消'}
          </StudioButton>
          <StudioButton onClick={handleSubmit} disabled={!isValidTarget} loading={isSubmitting}>
            {isSubmitting ? '迁移中...' : t('commonConfirm' as never) || '确认迁移'}
          </StudioButton>
        </div>
      }
    >
      <div className="flex flex-col gap-3 py-2">
        {/* 检索 / 输入目标路径 */}
        <WorkspacePathField
          searchQuery={searchQuery}
          setSearchQuery={setSearchQuery}
          setCustomPath={setCustomPath}
          setSelectedWorkspace={setSelectedWorkspace}
          customPath={customPath}
          selectedWorkspace={selectedWorkspace}
        />

        {/* 现有工程列表 */}
        <WorkspaceChoices
          filteredWorkspaces={filteredWorkspaces}
          customPath={customPath}
          selectedWorkspace={selectedWorkspace}
          currentWorkspace={currentWorkspace}
          workspaceSessionCounts={workspaceSessionCounts}
          setSelectedWorkspace={setSelectedWorkspace}
          setCustomPath={setCustomPath}
          setSearchQuery={setSearchQuery}
          isSubmitting={isSubmitting}
        />
      </div>
    </StudioDialogScaffold>
  );
};

interface WorkspacePathFieldProps {
  searchQuery: string;
  setSearchQuery: React.Dispatch<React.SetStateAction<string>>;
  setCustomPath: React.Dispatch<React.SetStateAction<string>>;
  setSelectedWorkspace: React.Dispatch<React.SetStateAction<string | null>>;
  customPath: string;
  selectedWorkspace: string | null;
}

function WorkspacePathField({
  searchQuery,
  setSearchQuery,
  setCustomPath,
  setSelectedWorkspace,
  customPath,
  selectedWorkspace,
}: WorkspacePathFieldProps) {
  const { t } = useTranslation();

  return (
    <div className="flex flex-col gap-2">
      <div className="flex items-baseline justify-between gap-3">
        <label className="text-[11px] font-semibold tracking-wide text-[var(--studio-text-secondary,#475569)]">
          {t('sessionsSelectTargetWorkspace' as never) || '选择或输入目标工作区工程目录'}
        </label>
        <span className="shrink-0 text-[11px] text-[var(--studio-text-muted,#4B5B70)]">
          支持粘贴绝对路径
        </span>
      </div>

      <StudioTextField
        value={searchQuery}
        onValueChange={(value) => {
          setSearchQuery(value);
          setCustomPath(value);
          setSelectedWorkspace(null);
        }}
        placeholder={t('sessionsMoveWorkspaceSearchPlaceholder' as never) || '搜索工程名称，或粘贴绝对路径…'}
        leadingIcon={<Search size={14} style={{ color: 'var(--studio-text-muted, #64748B)' }} />}
        trailingIcon={
          searchQuery ? (
            <button
              type="button"
              onClick={() => {
                setSearchQuery('');
                setCustomPath('');
              }}
              className="rounded p-0.5 text-[var(--studio-text-muted,#64748B)] transition-colors hover:text-[var(--md-sys-color-primary,#0284C7)]"
              aria-label={t('commonClear' as never) || '清空'}
            >
              <X size={13} />
            </button>
          ) : undefined
        }
        height={38}
        fontSize={13}
        autoFocus
      />

      {/* 命中现有工程时不再提示自定义路径，避免和列表重复表达 */}
      {customPath && !selectedWorkspace && sanitizeWorkspacePath(customPath) && (
        <div className="flex items-center gap-1.5 rounded-lg bg-[color-mix(in_srgb,var(--md-sys-color-primary,#0284C7)_8%,transparent)] px-2.5 py-1.5 text-[11px] text-[var(--studio-text-accent)]">
          <CornerDownRight size={12} className="shrink-0" />
          <span className="shrink-0">将迁至新路径</span>
          <span className="truncate font-mono">{sanitizeWorkspacePath(customPath)}</span>
        </div>
      )}
    </div>
  );
}

interface WorkspaceChoicesProps {
  filteredWorkspaces: string[];
  customPath: string;
  selectedWorkspace: string | null;
  currentWorkspace: string;
  workspaceSessionCounts: Record<string, number>;
  setSelectedWorkspace: React.Dispatch<React.SetStateAction<string | null>>;
  setCustomPath: React.Dispatch<React.SetStateAction<string>>;
  setSearchQuery: React.Dispatch<React.SetStateAction<string>>;
  isSubmitting: boolean;
}

function WorkspaceChoices({
  filteredWorkspaces,
  customPath,
  selectedWorkspace,
  currentWorkspace,
  workspaceSessionCounts,
  setSelectedWorkspace,
  setCustomPath,
  setSearchQuery,
  isSubmitting,
}: WorkspaceChoicesProps) {
  const { t } = useTranslation();

  return (
    <div className="flex flex-col gap-1.5">
      <div className="flex items-center justify-between px-0.5">
        <span className="text-[11px] font-semibold tracking-wide text-[var(--studio-text-secondary,#475569)]">
          现有工程
        </span>
        <span className="text-[11px] tabular-nums text-[var(--studio-text-muted,#4B5B70)]">
          {filteredWorkspaces.length}
        </span>
      </div>

      <div className="max-h-[260px] overflow-y-auto rounded-xl border border-[var(--md-sys-color-outline-variant,#CBD5E1)]/60 bg-[var(--md-sys-color-surface-container-low,#F8FAFC)]/60 p-1">
        {filteredWorkspaces.length === 0 && (
          <div className="flex flex-col items-center justify-center gap-1 py-8 text-center">
            <span className="text-xs text-[var(--studio-text-muted,#4B5B70)]">
              {t('commonNoMatches' as never) || '没有匹配的现有工程'}
            </span>
            {sanitizeWorkspacePath(customPath) && (
              <span className="text-[11px] text-[var(--studio-text-accent)]">
                确认后将按新路径归类
              </span>
            )}
          </div>
        )}

        {filteredWorkspaces.map((ws) => {
          const isSelected = selectedWorkspace === ws;
          const isCurrent = ws === currentWorkspace;
          const count = workspaceSessionCounts[sanitizeWorkspacePath(ws)] ?? 0;
          return (
            <button
              key={ws}
              type="button"
              onClick={() => {
                setSelectedWorkspace(ws);
                setCustomPath('');
                setSearchQuery(workspaceFileName(ws) || ws);
              }}
              disabled={isSubmitting}
              className={`flex w-full items-center gap-2.5 rounded-lg px-2.5 py-2 text-left transition-colors ${
                isSelected
                  ? 'bg-[var(--md-sys-color-primary-container,#E0F2FE)] ring-1 ring-inset ring-[color-mix(in_srgb,var(--md-sys-color-primary,#0284C7)_25%,transparent)]'
                  : 'hover:bg-[color-mix(in_srgb,var(--md-sys-color-on-surface,#0F172A)_5%,transparent)]'
              }`}
            >
              <span
                className={`flex h-7 w-7 shrink-0 items-center justify-center rounded-md ${
                  isSelected
                    ? 'bg-[color-mix(in_srgb,var(--md-sys-color-primary,#0284C7)_14%,transparent)] text-[var(--md-sys-color-on-primary-container)]'
                    : 'bg-[var(--md-sys-color-surface-container-highest,#E2E8F0)] text-[var(--studio-text-secondary,#475569)]'
                }`}
              >
                <Folder size={13} />
              </span>

              <span className="flex min-w-0 flex-1 flex-col gap-0.5">
                <span
                  className={`truncate text-xs font-semibold ${
                    isSelected
                      ? 'text-[var(--md-sys-color-on-primary-container,#0369A1)]'
                      : 'text-[var(--studio-text-primary,#0F172A)]'
                  }`}
                >
                  {workspaceFileName(ws) || ws}
                </span>
                <span className="truncate text-[10px] text-[var(--studio-text-muted,#4B5B70)]">{ws}</span>
              </span>

              <span className="flex shrink-0 items-center gap-2">
                {isCurrent && (
                  <span className="rounded-full bg-[var(--md-sys-color-surface-container-highest,#E2E8F0)] px-1.5 py-0.5 text-[10px] font-medium text-[var(--studio-text-muted,#64748B)]">
                    当前
                  </span>
                )}
                {count > 0 && (
                  <span
                    className={`rounded-full px-2 py-0.5 text-[10px] font-medium tabular-nums ${
                      isSelected
                        ? 'bg-[color-mix(in_srgb,var(--md-sys-color-primary,#0284C7)_16%,transparent)] text-[var(--md-sys-color-on-primary-container)]'
                        : 'bg-[var(--md-sys-color-surface-container-highest,#E2E8F0)] text-[var(--studio-text-secondary,#475569)]'
                    }`}
                  >
                    {count}
                  </span>
                )}
                {isSelected && <Check size={14} className="text-[var(--md-sys-color-primary,#0284C7)]" />}
              </span>
            </button>
          );
        })}
      </div>
    </div>
  );
}
