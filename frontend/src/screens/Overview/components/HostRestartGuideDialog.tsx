import React from 'react';
import { Loader2, RefreshCw } from 'lucide-react';
import { useTranslation } from '../../../i18n';
import type { HostKey } from '../../../domain/topology/types';
import { StudioDialogScaffold } from '../../../components/ui/StudioDialogScaffold';
import { StudioInlineAlert } from '../../../components/ui/StudioInlineAlert';
import { StudioButton } from '../../../components/ui/StudioButton';

export type HostRestartGuideMode =
  | 'connect_required'
  | 'connect_recommended'
  | 'disconnect_recommended';

export interface HostRestartGuideDialogProps {
  hostKey: HostKey;
  hostName: string;
  mode: HostRestartGuideMode;
  isRestarting: boolean;
  onRestartNow: () => void;
  onDismiss: () => void;
}

/**
 * 宿主切换接入或断开且进程正在运行时，引导并鼓励用户通过 Studio 重启以确保生效。
 */
export const HostRestartGuideDialog: React.FC<HostRestartGuideDialogProps> = ({
  hostKey,
  hostName,
  mode,
  isRestarting,
  onRestartNow,
  onDismiss,
}) => {
  const { s, t } = useTranslation();
  const isRequired = mode === 'connect_required';
  const isDisconnect = mode === 'disconnect_recommended';

  const dialogTitle = isRequired
    ? t('hostRestartGuideRequiredTitle', { hostName })
    : t('hostRestartGuideTitle', { hostName });

  const alertHeadline = isRequired
    ? s.hostRestartGuideHeadline
    : isDisconnect
      ? t('hostRestartGuideDisconnectHeadline', { hostName })
      : t('hostRestartGuideConnectHeadline', { hostName });

  const alertDetail = isRequired
    ? t('hostRestartGuideDetail', { hostName })
    : isDisconnect
      ? t('hostRestartGuideDisconnectDetail', { hostName })
      : t('hostRestartGuideConnectDetail', { hostName });

  return (
    <StudioDialogScaffold
      title={dialogTitle}
      onDismiss={() => {
        if (!isRestarting) onDismiss();
      }}
      maxWidth={460}
      icon={
        <RefreshCw
          size={18}
          style={{
            color: isRequired
              ? 'var(--studio-status-warning, #D97706)'
              : 'var(--studio-text-accent)',
          }}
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
        <StudioInlineAlert variant={isRequired ? 'warning' : 'info'} title={alertHeadline}>
          <div>{alertDetail}</div>
        </StudioInlineAlert>

        <div className="space-y-1 text-xs leading-relaxed text-[var(--studio-text-secondary)]">
          {hostKey === 'app' && !isDisconnect && <p>{s.hostRestartGuideAppTip}</p>}
          <p className="text-[var(--studio-text-muted)]">{s.hostRestartGuideNote}</p>
        </div>
      </div>
    </StudioDialogScaffold>
  );
};
