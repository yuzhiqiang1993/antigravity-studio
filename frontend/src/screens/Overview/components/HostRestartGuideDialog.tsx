import React from 'react';
import { Loader2, RefreshCw, Sparkles } from 'lucide-react';
import { useTranslation } from '../../../i18n';
import type { HostKey } from '../../../domain/topology/types';
import { StudioDialogScaffold } from '../../../components/StudioDialogScaffold';
import { StudioInlineAlert } from '../../../components/StudioInlineAlert';
import { StudioButton } from '../../../components/StudioButton';

export interface HostRestartGuideDialogProps {
  hostKey: HostKey;
  hostName: string;
  isRestarting: boolean;
  onRestartNow: () => void;
  onDismiss: () => void;
}

/**
 * 接入已运行但未经过本地网关的新版宿主时，引导用户通过 Studio 一键重启生效。
 */
export const HostRestartGuideDialog: React.FC<HostRestartGuideDialogProps> = ({
  hostKey,
  hostName,
  isRestarting,
  onRestartNow,
  onDismiss,
}) => {
  const { s, t } = useTranslation();

  return (
    <StudioDialogScaffold
      title={t('hostRestartGuideTitle', { hostName })}
      onDismiss={() => {
        if (!isRestarting) onDismiss();
      }}
      maxWidth={460}
      icon={
        <RefreshCw
          size={18}
          style={{ color: 'var(--studio-status-warning, #D97706)' }}
        />
      }
      actions={
        <div className="flex w-full items-center justify-end gap-2">
          <StudioButton
            variant="outlined"
            size="md"
            disabled={isRestarting}
            onClick={onDismiss}
          >
            {s.hostRestartGuideLaterBtn}
          </StudioButton>
          <StudioButton
            variant="primary"
            size="md"
            disabled={isRestarting}
            onClick={onRestartNow}
            icon={isRestarting ? <Loader2 size={14} className="animate-spin" /> : <RefreshCw size={14} />}
          >
            {isRestarting
              ? s.hostRestartGuideRestartingBtn
              : t('hostRestartGuideNowBtn', { hostName })}
          </StudioButton>
        </div>
      }
    >
      <div className="space-y-3">
        <StudioInlineAlert variant="warning" title={s.hostRestartGuideHeadline}>
          <div>{t('hostRestartGuideDetail', { hostName })}</div>
        </StudioInlineAlert>

        <div className="flex items-start gap-2 rounded-xl border border-[var(--studio-badge-active-border)] bg-[var(--studio-badge-active-bg)] px-3 py-2.5 text-xs leading-relaxed text-[var(--studio-text-primary)]">
          <Sparkles size={14} className="mt-0.5 shrink-0 text-[var(--studio-text-accent)]" />
          <span>{s.hostRestartGuideHotHint}</span>
        </div>

        <div className="space-y-1 text-xs leading-relaxed text-[var(--studio-text-secondary)]">
          {hostKey === 'app' && <p>{s.hostRestartGuideAppTip}</p>}
          <p className="text-[var(--studio-text-muted)]">{s.hostRestartGuideNote}</p>
        </div>
      </div>
    </StudioDialogScaffold>
  );
};
