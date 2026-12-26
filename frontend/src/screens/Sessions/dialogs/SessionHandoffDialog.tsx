import { useCopyFeedback } from '../../../hooks/useCopyFeedback';
import React, { useState, useEffect, useMemo } from 'react';
import { Terminal, MonitorUp, Copy, Check, Folder } from 'lucide-react';
import { StudioDialogScaffold } from '../../../components/ui/StudioDialogScaffold';
import { StudioButton } from '../../../components/ui/StudioButton';
import { StudioSelect, type StudioSelectOption } from '../../../components/ui/StudioMenu';
import { StudioInlineAlert } from '../../../components/ui/StudioInlineAlert';
import { StudioApi } from '../../../ipc/bindings';
import { useTranslation } from '../../../i18n';
import { readErrorMessage } from '../../../utils/errorMessage';
import { sessionTitleOrFallback } from '../../../domain/session/filterAndSorter';
import type { SessionSummary } from '../../../domain/session/types';
import type { SessionHandoffProjectOption, SessionHandoffResult } from '../../../types/ipc';

interface SessionHandoffDialogProps {
  session: SessionSummary;
  onDismiss: () => void;
  onCompleted: () => Promise<void>;
}

function normalizePathKey(raw: string): string {
  return raw.replace(/\\/g, '/').replace(/\/+$/, '').toLowerCase();
}

function pickDefaultProjectID(
  projects: SessionHandoffProjectOption[],
  workspacePath: string,
): string {
  const key = normalizePathKey(workspacePath);
  if (!key) return '';
  const hit = projects.find((p) => p.folders.some((f) => normalizePathKey(f) === key));
  return hit?.project_id ?? '';
}

function buildHandoffProjectOptions(
  projects: SessionHandoffProjectOption[],
  t: ReturnType<typeof useTranslation>['t'],
): StudioSelectOption<string>[] {
  const opts: StudioSelectOption<string>[] = [
    {
      value: '',
      label: t('sessionsHandoffProjectKeepOrigin'),
      description: t('sessionsHandoffProjectKeepOriginMeta'),
    },
  ];
  for (const p of projects) {
    const desc =
      p.session_count > 0
        ? t('sessionsHandoffProjectMeta', { folders: p.folders.length, sessions: p.session_count })
        : t('sessionsHandoffProjectMetaNoSessions', { folders: p.folders.length });
    opts.push({
      value: p.project_id,
      icon: <Folder size={13} />,
      label: p.project_name,
      description: desc,
      title: p.folders.join('\n'),
    });
  }
  return opts;
}

export const SessionHandoffDialog: React.FC<SessionHandoffDialogProps> = ({
  session,
  onDismiss,
  onCompleted,
}) => {
  const { t } = useTranslation();
  const target = session.handoffTarget;
  const toApp = target === 'shared_app';

  const [projects, setProjects] = useState<SessionHandoffProjectOption[]>([]);
  const [selectedProjectID, setSelectedProjectID] = useState('');
  const [newTitle, setNewTitle] = useState(session.title || '');
  const [isSubmitting, setIsSubmitting] = useState(false);
  const [errorMsg, setErrorMsg] = useState<string | null>(null);
  const [result, setResult] = useState<SessionHandoffResult | null>(null);

  useEffect(() => {
    let active = true;
    void StudioApi.listSessionHandoffProjects()
      .then((list) => {
        if (!active) return;
        setProjects(list);
        if (toApp) {
          setSelectedProjectID(pickDefaultProjectID(list, session.workspacePath));
        }
      })
      .catch(() => {
        // 项目列表读取失败时允许沿用原目录继续接力
      });
    return () => {
      active = false;
    };
  }, [session.workspacePath, toApp]);

  const projectOptions = useMemo(() => buildHandoffProjectOptions(projects, t), [projects, t]);

  const handleSubmit = async () => {
    if (isSubmitting) return;
    setIsSubmitting(true);
    setErrorMsg(null);
    try {
      const res = await StudioApi.handoffSession({
        session_id: session.id,
        target,
        target_project_id: selectedProjectID || undefined,
        new_title: newTitle.trim() || undefined,
      });
      setResult(res);
      await onCompleted();
    } catch (err: unknown) {
      setErrorMsg(readErrorMessage(err) || t('sessionsHandoffFailed'));
    } finally {
      setIsSubmitting(false);
    }
  };

  return (
    <StudioDialogScaffold
      title={t(toApp ? 'sessionsHandoffTitleToApp' : 'sessionsHandoffTitleToCLI')}
      subtitle={t('sessionsHandoffSubtitle')}
      icon={toApp ? <MonitorUp size={19} /> : <Terminal size={19} />}
      maxWidth={540}
      onDismiss={onDismiss}
      actions={
        result ? (
          <StudioButton onClick={onDismiss}>{t('sessionsHandoffDoneClose')}</StudioButton>
        ) : (
          <div className="flex items-center gap-2">
            <StudioButton variant="outlined" onClick={onDismiss} disabled={isSubmitting}>
              {t('commonCancel')}
            </StudioButton>
            <StudioButton onClick={handleSubmit} loading={isSubmitting}>
              {isSubmitting
                ? t('sessionsHandoffSubmitting')
                : t(toApp ? 'sessionsHandoffSubmitApp' : 'sessionsHandoffSubmitCLI')}
            </StudioButton>
          </div>
        )
      }
    >
      <div className="flex flex-col gap-3.5 py-1">
        {errorMsg && <StudioInlineAlert variant="error" compact>{errorMsg}</StudioInlineAlert>}
        {result ? (
          <HandoffResultPanel result={result} />
        ) : (
          <HandoffFormBody
            session={session}
            projectOptions={projectOptions}
            selectedProjectID={selectedProjectID}
            newTitle={newTitle}
            disabled={isSubmitting}
            onChangeProject={setSelectedProjectID}
            onChangeTitle={setNewTitle}
          />
        )}
      </div>
    </StudioDialogScaffold>
  );
};

interface HandoffFormBodyProps {
  session: SessionSummary;
  projectOptions: StudioSelectOption<string>[];
  selectedProjectID: string;
  newTitle: string;
  disabled: boolean;
  onChangeProject: (projectID: string) => void;
  onChangeTitle: (title: string) => void;
}

const HandoffFormBody: React.FC<HandoffFormBodyProps> = ({
  session,
  projectOptions,
  selectedProjectID,
  newTitle,
  disabled,
  onChangeProject,
  onChangeTitle,
}) => {
  const { t } = useTranslation();
  return (
    <>
      <div
        className="rounded-xl px-3.5 py-2.5"
        style={{ backgroundColor: 'var(--md-sys-color-surface-container)' }}
      >
        <div className="text-[11px] font-medium text-[var(--studio-text-muted)]">
          {t('sessionsHandoffSourceLabel')}
        </div>
        <div className="mt-0.5 truncate text-[13px] font-semibold text-[var(--studio-text-primary)]">
          {sessionTitleOrFallback(session, t)}
        </div>
        <div className="mt-0.5 flex items-center gap-2 text-[11px] text-[var(--studio-text-tertiary)]">
          <span className="truncate font-mono">{session.id.slice(0, 8)}</span>
          {session.workspaceName && (
            <>
              <span>·</span>
              <span className="truncate">{session.workspaceName}</span>
            </>
          )}
        </div>
      </div>

      <div className="flex flex-col gap-1.5">
        <label className="text-xs font-semibold text-[var(--studio-text-secondary)]">
          {t('sessionsHandoffTargetProjectLabel')}
        </label>
        <StudioSelect
          value={selectedProjectID}
          options={projectOptions}
          disabled={disabled}
          onChange={onChangeProject}
          triggerHeight={34}
          minWidth={420}
          className="w-full"
          triggerClassName="w-full justify-between"
        />
      </div>

      <div className="flex flex-col gap-1.5">
        <label
          htmlFor="handoff-new-title"
          className="text-xs font-semibold text-[var(--studio-text-secondary)]"
        >
          {t('sessionsHandoffNewTitleLabel')}
        </label>
        <input
          id="handoff-new-title"
          type="text"
          value={newTitle}
          disabled={disabled}
          placeholder={t('sessionsHandoffNewTitlePlaceholder')}
          onChange={(e) => onChangeTitle(e.target.value)}
          className="h-[34px] w-full rounded-lg border px-3 text-xs outline-none transition-[border-color] duration-150 focus:border-[var(--md-sys-color-primary)]"
          style={{
            backgroundColor: 'var(--md-sys-color-surface)',
            borderColor: 'var(--md-sys-color-outline-variant)',
            color: 'var(--studio-text-primary)',
          }}
        />
      </div>
    </>
  );
};

// 移交命令沿用浏览器剪贴板，权限不足时保持静默。
async function copyHandoffCommand(text: string): Promise<boolean> {
  try {
    await navigator.clipboard.writeText(text);
    return true;
  } catch {
    return false;
  }
}

const HandoffResultPanel: React.FC<{ result: SessionHandoffResult }> = ({ result }) => {
  const { t } = useTranslation();
  const { copiedKey, triggerCopy } = useCopyFeedback<'command'>(undefined, copyHandoffCommand);
  const copied = copiedKey === 'command';
  const command = result.cli_command || result.new_session_id;

  const statusMessage =
    result.target === 'cli'
      ? t('sessionsHandoffSuccessCLI')
      : result.live_delivered > 0
        ? t('sessionsHandoffSuccessAppLive')
        : t('sessionsHandoffSuccessAppReload');

  return (
    <div className="flex flex-col gap-3">
      <StudioInlineAlert variant="success" compact>
        {statusMessage}
      </StudioInlineAlert>

      {result.cli_command ? (
        <div className="flex flex-col gap-1.5">
          <div className="text-xs text-[var(--studio-text-secondary)]">
            {t('sessionsHandoffCLICommandLabel')}
          </div>
          <div
            className="flex items-center justify-between gap-2 rounded-xl border px-3 py-2.5"
            style={{
              backgroundColor: 'var(--md-sys-color-surface-container)',
              borderColor: 'var(--md-sys-color-outline-variant)',
            }}
          >
            <code className="min-w-0 flex-1 truncate font-mono text-xs text-[var(--studio-text-primary)]">
              {result.cli_command}
            </code>
            <StudioButton
              variant="tonal"
              size="xs"
              icon={copied ? <Check size={12} /> : <Copy size={12} />}
              onClick={() => void triggerCopy('command', command)}
            >
              {copied ? t('sessionsHandoffCopied') : t('sessionsHandoffCopyCommand')}
            </StudioButton>
          </div>
        </div>
      ) : (
        <div
          className="flex items-center justify-between gap-3 rounded-xl px-3.5 py-2.5 text-xs"
          style={{ backgroundColor: 'var(--md-sys-color-surface-container)' }}
        >
          <span className="text-[var(--studio-text-tertiary)]">{t('sessionsHandoffNewIdLabel')}</span>
          <code className="font-mono text-[var(--studio-text-primary)]">{result.new_session_id}</code>
        </div>
      )}
    </div>
  );
};
