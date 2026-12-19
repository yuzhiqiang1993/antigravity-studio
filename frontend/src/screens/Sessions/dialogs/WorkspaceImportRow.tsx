import React, { useMemo } from 'react';
import { CheckCircle2, ChevronRight, FolderPlus, FolderSync, AlertCircle } from 'lucide-react';
import { StudioCheckbox } from '../../../components/ui/StudioCheckbox';
import { StudioSelect, type StudioSelectOption } from '../../../components/ui/StudioMenu';
import { useTranslation } from '../../../i18n';
import type {
  WorkspaceImportCandidate,
  WorkspaceImportTargetCandidate,
} from '../../../types/ipc';
import { WorkspaceImportDetail } from './WorkspaceImportDetail';

export interface WorkspaceRowSelection {
  checked: boolean;
  /** 'create' 表示新建独立项目，否则为目标已有项目 ID */
  targetKey: string;
  customName?: string;
}

interface WorkspaceImportRowProps {
  item: WorkspaceImportCandidate;
  selection: WorkspaceRowSelection;
  expanded: boolean;
  hasConflict: boolean;
  disabled: boolean;
  onToggleChecked: () => void;
  onChangeTarget: (targetKey: string) => void;
  onChangeCustomName: (name: string) => void;
  onToggleExpanded: () => void;
}

function resolveChangeSummary(
  item: WorkspaceImportCandidate,
  target: WorkspaceImportTargetCandidate | undefined,
  targetKey: string,
  t: ReturnType<typeof useTranslation>['t'],
): { text: string; tone: 'ok' | 'warn' | 'muted' } {
  if (item.recommended_action === 'invalid') {
    return { text: t('sessionsImportWorkspaceInvalidChange'), tone: 'warn' };
  }
  if (targetKey === 'create' || !target) {
    return { text: t('sessionsImportWorkspaceCreateChange', { count: item.valid_folder_count }), tone: 'ok' };
  }
  if (target.exact_match) {
    return { text: t('sessionsImportWorkspaceUpToDateChange'), tone: 'muted' };
  }
  const add = target.added_folders.length;
  const remove = target.removed_folders.length;
  if (add > 0 && remove > 0) return { text: t('sessionsImportWorkspaceDiffSummary', { add, remove }), tone: 'ok' };
  if (add > 0) return { text: t('sessionsImportWorkspaceDiffAddOnly', { add }), tone: 'ok' };
  if (remove > 0) return { text: t('sessionsImportWorkspaceDiffRemoveOnly', { remove }), tone: 'warn' };
  return { text: t('sessionsImportWorkspaceDiffReorderOnly'), tone: 'ok' };
}

function buildTargetOptions(
  item: WorkspaceImportCandidate,
  customName: string,
  t: ReturnType<typeof useTranslation>['t'],
): StudioSelectOption<string>[] {
  const effectiveName = customName.trim() || item.display_name;
  const opts: StudioSelectOption<string>[] = item.candidates.map((cand, index) => {
    const desc = cand.exact_match
      ? t('sessionsImportWorkspaceOptionExactMeta')
      : cand.session_count > 0
        ? t('sessionsImportWorkspaceOptionMetaWithSessions', {
            sessions: cand.session_count,
            overlap: cand.overlap_count,
            total: item.valid_folder_count,
          })
        : t('sessionsImportWorkspaceOptionMeta', {
            overlap: cand.overlap_count,
            total: item.valid_folder_count,
          });
    return {
      value: cand.project_id,
      sectionLabel: index === 0 ? t('sessionsImportWorkspaceSectionExisting') : undefined,
      icon: cand.exact_match ? <CheckCircle2 size={13} /> : <FolderSync size={13} />,
      label: cand.project_name,
      triggerLabel: cand.exact_match
        ? t('sessionsImportWorkspaceTriggerExact', { name: cand.project_name })
        : t('sessionsImportWorkspaceTriggerUpdate', { name: cand.project_name }),
      triggerTrailing:
        !cand.exact_match && cand.session_count > 0 ? (
          <span className="ml-auto shrink-0 tabular-nums text-[11px] text-[var(--studio-text-muted)]">
            {t('sessionsImportWorkspaceSessionsShort', { count: cand.session_count })}
          </span>
        ) : (
          <span className="ml-auto" />
        ),
      description: desc,
      title: `${cand.project_name} (${desc})`,
    };
  });

  opts.push({
    value: 'create',
    dividerBefore: opts.length > 0,
    sectionLabel: opts.length > 0 ? t('sessionsImportWorkspaceSectionCreate') : undefined,
    icon: <FolderPlus size={13} />,
    label: t('sessionsImportWorkspaceOptionCreate', { name: effectiveName }),
    triggerLabel: t('sessionsImportWorkspaceTriggerCreate', { name: effectiveName }),
    triggerTrailing: <span className="ml-auto" />,
    description: t('sessionsImportWorkspaceOptionCreateMeta', { count: item.valid_folder_count }),
  });
  return opts;
}

export const WorkspaceImportRow: React.FC<WorkspaceImportRowProps> = ({
  item,
  selection,
  expanded,
  hasConflict,
  disabled,
  onToggleChecked,
  onChangeTarget,
  onChangeCustomName,
  onToggleExpanded,
}) => {
  const { t } = useTranslation();
  const isInvalid = item.recommended_action === 'invalid';
  const selectedTarget = item.candidates.find((c) => c.project_id === selection.targetKey);
  const isExact = Boolean(selectedTarget?.exact_match);
  const customName = selection.customName ?? item.display_name;
  const change = resolveChangeSummary(item, selectedTarget, selection.targetKey, t);
  const changeColor = hasConflict
    ? 'var(--studio-badge-error-fg)'
    : change.tone === 'ok'
      ? 'var(--studio-badge-success-fg)'
      : change.tone === 'warn'
        ? 'var(--studio-badge-warning-fg)'
        : 'var(--studio-text-muted)';

  return (
    <div
      className="border-b last:border-b-0 transition-[background-color,opacity] duration-150"
      style={{
        borderColor: 'color-mix(in srgb, var(--md-sys-color-outline-variant) 75%, transparent)',
        backgroundColor: hasConflict
          ? 'color-mix(in srgb, var(--studio-badge-error-bg) 55%, transparent)'
          : expanded
            ? 'color-mix(in srgb, var(--md-sys-color-surface-container) 45%, transparent)'
            : 'transparent',
      }}
    >
      <div
        role="button"
        tabIndex={0}
        onClick={onToggleExpanded}
        onKeyDown={(e) => {
          if (e.key === 'Enter' || e.key === ' ') {
            e.preventDefault();
            onToggleExpanded();
          }
        }}
        className={`grid grid-cols-[24px_minmax(170px,1fr)_minmax(275px,340px)_92px_20px] items-center gap-3 px-4 py-3 text-left transition-[background-color] duration-150 cursor-pointer hover:bg-[color-mix(in_srgb,var(--md-sys-color-on-surface)_3%,transparent)] ${
          isExact ? 'opacity-65 hover:opacity-95' : ''
        }`}
      >
        <RowLeadingStatus
          item={item}
          checked={selection.checked}
          isExact={isExact}
          isInvalid={isInvalid}
          disabled={disabled}
          onToggleChecked={onToggleChecked}
        />

        <RowWorkspaceMeta item={item} />

        <WorkspaceTarget
          item={item}
          targetKey={selection.targetKey}
          customName={customName}
          disabled={disabled}
          isInvalid={isInvalid}
          onChangeTarget={onChangeTarget}
        />

        <div className="text-right text-xs font-semibold tabular-nums whitespace-nowrap" style={{ color: changeColor }}>
          {change.text}
        </div>

        <div className="flex items-center justify-center text-[var(--studio-text-muted)]">
          <ChevronRight size={15} className={`transition-transform duration-150 ${expanded ? 'rotate-90' : ''}`} />
        </div>
      </div>

      {expanded && !isInvalid && (
        <WorkspaceImportDetail
          item={item}
          target={selectedTarget}
          targetKey={selection.targetKey}
          customName={customName}
          disabled={disabled}
          onChangeCustomName={onChangeCustomName}
        />
      )}
    </div>
  );
};

function WorkspaceTarget({ item, targetKey, customName, disabled, isInvalid, onChangeTarget }:
  Pick<WorkspaceImportRowProps, 'item' | 'disabled' | 'onChangeTarget'> & { isInvalid: boolean; targetKey: string; customName: string }
) {
  const { t } = useTranslation();
  const options = useMemo(
    () => isInvalid ? [] : buildTargetOptions(item, customName, t),
    [item, customName, t, isInvalid],
  );
  return (
    <div className="min-w-0" onClick={(e) => e.stopPropagation()}>
      {isInvalid ? (
        <span className="text-xs text-[var(--studio-text-muted)]">-</span>
      ) : (
        <StudioSelect
          value={targetKey}
          options={options}
          disabled={disabled}
          onChange={onChangeTarget}
          triggerHeight={32}
          minWidth={360}
          className="w-full"
          triggerClassName="w-full [&>span:last-of-type]:ml-auto"
        />
      )}
    </div>
  );
}

const RowLeadingStatus: React.FC<{
  item: WorkspaceImportCandidate;
  checked: boolean;
  isExact: boolean;
  isInvalid: boolean;
  disabled: boolean;
  onToggleChecked: () => void;
}> = ({ item, checked, isExact, isInvalid, disabled, onToggleChecked }) => (
  <div className="flex items-center justify-center" onClick={(e) => e.stopPropagation()}>
    {isExact ? (
      <CheckCircle2 size={16} style={{ color: 'var(--studio-badge-success-fg)' }} />
    ) : isInvalid ? (
      <AlertCircle size={16} style={{ color: 'var(--studio-badge-warning-fg)' }} />
    ) : (
      <StudioCheckbox
        checked={checked}
        disabled={disabled}
        onCheckedChange={onToggleChecked}
        aria-label={item.display_name}
      />
    )}
  </div>
);

const RowWorkspaceMeta: React.FC<{ item: WorkspaceImportCandidate }> = ({ item }) => {
  const { t } = useTranslation();
  return (
    <div className="min-w-0">
      <div className="truncate text-[13px] font-semibold text-[var(--studio-text-primary)]">
        {item.display_name}
      </div>
      <div className="mt-0.5 flex items-center gap-1.5 text-[11px] tabular-nums text-[var(--studio-text-tertiary)]">
        {item.parse_error ? (
          <span className="truncate" style={{ color: 'var(--studio-badge-error-fg)' }}>
            {item.parse_error}
          </span>
        ) : (
          <>
            <span>{t('sessionsImportWorkspaceFoldersCount', { count: item.valid_folder_count })}</span>
            {item.missing_folders.length > 0 && (
              <span style={{ color: 'var(--studio-badge-warning-fg)' }}>
                · {t('sessionsImportWorkspaceMissingCount', { count: item.missing_folders.length })}
              </span>
            )}
          </>
        )}
      </div>
    </div>
  );
};
