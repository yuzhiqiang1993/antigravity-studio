import React from 'react';
import { Folder, GitBranch, Minus, AlertTriangle } from 'lucide-react';
import { useTranslation } from '../../../i18n';
import type {
  WorkspaceImportCandidate,
  WorkspaceImportFolder,
  WorkspaceImportTargetCandidate,
} from '../../../types/ipc';

interface WorkspaceImportDetailProps {
  item: WorkspaceImportCandidate;
  target: WorkspaceImportTargetCandidate | undefined;
  targetKey: string;
  customName: string;
  disabled: boolean;
  onChangeCustomName: (name: string) => void;
}

function splitFolderDisplay(fullPath: string): { leaf: string; parent: string } {
  const normalized = fullPath.replace(/\\/g, '/').replace(/\/+$/, '');
  const parts = normalized.split('/').filter(Boolean);
  const leaf = parts[parts.length - 1] || fullPath;
  const parent = parts.length > 1 ? parts[parts.length - 2] : '';
  return { leaf, parent };
}

export const WorkspaceImportDetail: React.FC<WorkspaceImportDetailProps> = ({
  item,
  target,
  targetKey,
  customName,
  disabled,
  onChangeCustomName,
}) => {
  const { t } = useTranslation();
  const isCreate = targetKey === 'create' || !target;
  const addedSet = new Set(isCreate ? [] : target.added_folders);
  const validFolders = item.folders.filter((f) => f.exists);

  return (
    <div
      className="border-t px-4 py-3 pl-11"
      style={{
        borderColor: 'color-mix(in srgb, var(--md-sys-color-outline-variant) 60%, transparent)',
        backgroundColor: 'color-mix(in srgb, var(--md-sys-color-surface-container) 72%, transparent)',
      }}
    >
      {isCreate && (
        <div className="mb-3 flex items-center gap-3">
          <label
            className="shrink-0 text-xs font-medium text-[var(--studio-text-secondary)]"
            htmlFor={`ws-name-${item.workspace_file}`}
          >
            {t('sessionsImportWorkspaceDetailRenameLabel')}
          </label>
          <input
            id={`ws-name-${item.workspace_file}`}
            type="text"
            value={customName}
            disabled={disabled}
            placeholder={t('sessionsImportWorkspaceDetailRenamePlaceholder')}
            onChange={(e) => onChangeCustomName(e.target.value)}
            className="h-7 w-64 max-w-full rounded-lg border px-2.5 text-xs outline-none transition-[border-color] duration-150 focus:border-[var(--md-sys-color-primary)]"
            style={{
              backgroundColor: 'var(--md-sys-color-surface)',
              borderColor: 'var(--md-sys-color-outline-variant)',
              color: 'var(--studio-text-primary)',
            }}
          />
        </div>
      )}

      <div className="mb-2 text-[12px] text-[var(--studio-text-tertiary)]">
        {t('sessionsImportWorkspaceDetailOrderHint')}
      </div>

      <div className="grid grid-cols-1 gap-x-4 gap-y-1.5 sm:grid-cols-2">
        {validFolders.map((folder, index) => (
          <DetailFolderItem
            key={folder.path}
            folder={folder}
            index={index}
            isAdded={!isCreate && addedSet.has(folder.path)}
          />
        ))}
      </div>

      {!isCreate && target.removed_folders.length > 0 && (
        <DetailAlertList
          icon={<Minus size={12} />}
          color="var(--studio-badge-warning-fg)"
          title={t('sessionsImportWorkspaceDetailRemovedTitle', { count: target.removed_folders.length })}
          paths={target.removed_folders}
        />
      )}

      {item.missing_folders.length > 0 && (
        <DetailAlertList
          icon={<AlertTriangle size={12} />}
          color="var(--studio-badge-warning-fg)"
          title={t('sessionsImportWorkspaceDetailMissingTitle', { count: item.missing_folders.length })}
          paths={item.missing_folders}
        />
      )}
    </div>
  );
};

interface DetailFolderItemProps {
  folder: WorkspaceImportFolder;
  index: number;
  isAdded: boolean;
}

const DetailFolderItem: React.FC<DetailFolderItemProps> = ({ folder, index, isAdded }) => {
  const { t } = useTranslation();
  const { leaf, parent } = splitFolderDisplay(folder.path);
  return (
    <div
      title={folder.path}
      className="flex min-w-0 items-center gap-2 rounded-lg px-2 py-1 text-xs"
      style={{
        backgroundColor: isAdded
          ? 'color-mix(in srgb, var(--studio-badge-success-bg) 75%, transparent)'
          : 'transparent',
      }}
    >
      <span className="w-4 shrink-0 text-right tabular-nums text-[11px] text-[var(--studio-text-muted)]">
        {index + 1}
      </span>
      {folder.is_git_repo ? (
        <GitBranch
          size={13}
          className="shrink-0"
          style={{ color: isAdded ? 'var(--studio-badge-success-fg)' : 'var(--studio-text-accent)' }}
        />
      ) : (
        <Folder
          size={13}
          className="shrink-0"
          style={{ color: isAdded ? 'var(--studio-badge-success-fg)' : 'var(--studio-text-muted)' }}
        />
      )}
      <span
        className="truncate font-medium"
        style={{ color: isAdded ? 'var(--studio-badge-success-fg)' : 'var(--studio-text-primary)' }}
      >
        {leaf}
      </span>
      {parent && <span className="truncate text-[11px] text-[var(--studio-text-muted)]">{parent}</span>}
      {index === 0 && (
        <span className="ml-auto shrink-0 text-[11px] font-medium text-[var(--studio-text-accent)]">
          {t('sessionsImportWorkspaceDetailPrimaryTag')}
        </span>
      )}
      {index > 0 && isAdded && (
        <span className="ml-auto shrink-0 text-[11px] font-medium" style={{ color: 'var(--studio-badge-success-fg)' }}>
          + {t('sessionsImportWorkspaceDetailAddedTag')}
        </span>
      )}
    </div>
  );
};

interface DetailAlertListProps {
  icon: React.ReactNode;
  color: string;
  title: string;
  paths: string[];
}

const DetailAlertList: React.FC<DetailAlertListProps> = ({ icon, color, title, paths }) => (
  <div className="mt-2.5 border-t pt-2" style={{ borderColor: 'color-mix(in srgb, var(--md-sys-color-outline-variant) 55%, transparent)' }}>
    <div className="mb-1 flex items-center gap-1.5 text-[11px] font-medium" style={{ color }}>
      {icon}
      <span>{title}</span>
    </div>
    <div className="flex flex-wrap gap-x-3 gap-y-1 pl-4 text-[11px] text-[var(--studio-text-tertiary)]">
      {paths.map((p) => {
        const { leaf, parent } = splitFolderDisplay(p);
        return (
          <span key={p} title={p} className="truncate">
            {parent ? `${parent}/${leaf}` : leaf}
          </span>
        );
      })}
    </div>
  </div>
);
