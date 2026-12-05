import React from 'react';
import { AlertTriangle, Loader2, RefreshCw } from 'lucide-react';
import { useTranslation } from '../../../i18n';
import type { HostLaunchPreflightResult } from '../../../types/ipc';
import { StudioDialogScaffold } from '../../../components/ui/StudioDialogScaffold';
import { StudioInlineAlert } from '../../../components/ui/StudioInlineAlert';
import { StudioButton } from '../../../components/ui/StudioButton';

export interface HostLaunchPreflightDialogProps {
  hostName: string;
  result: HostLaunchPreflightResult;
  isRetrying: boolean;
  onRetryAndLaunch: () => void;
  onForceLaunch: () => void;
  onOpenNetworkSettings?: () => void;
  onOpenAccounts?: () => void;
  onDismiss: () => void;
}

function resolvePreflightDetail(
  hostName: string,
  result: HostLaunchPreflightResult,
  s: ReturnType<typeof useTranslation>['s'],
  t: ReturnType<typeof useTranslation>['t'],
) {
  switch (result.error_kind) {
    case 'location_unsupported':
      return {
        variant: 'error' as const,
        headline: s.upstreamHealthTitleLocation,
        detail: s.upstreamHealthDescLocation,
      };
    case 'proxy_intercepted':
      return {
        variant: 'error' as const,
        headline: s.upstreamHealthTitleIntercepted,
        detail: s.upstreamHealthDescIntercepted,
      };
    case 'catalog_incomplete': {
      const hasCounts = Boolean(result.expected_model_count && result.observed_model_count);
      return {
        variant: 'warning' as const,
        headline: s.upstreamHealthTitleIncomplete,
        detail: hasCounts
          ? t('upstreamHealthDescIncompleteCount', {
              observed: result.observed_model_count ?? 0,
              expected: result.expected_model_count ?? 0,
            })
          : s.upstreamHealthDescIncomplete,
      };
    }
    case 'network_unreachable':
      return {
        variant: 'error' as const,
        headline: s.upstreamHealthTitleUnreachable,
        detail: s.upstreamHealthDescUnreachable,
      };
    default:
      return {
        variant: result.error_category === 'account' ? ('warning' as const) : ('error' as const),
        headline:
          result.error_category === 'account'
            ? t('hostLaunchPreflightTitleAccount', { hostName })
            : s.upstreamHealthTitleUnreachable,
        detail: result.message || s.upstreamHealthDescUnreachable,
      };
  }
}

/**
 * 从 Studio 启动或重启已接管宿主前，官方模型目录拉取失败时的决策弹窗。
 *
 * 提供三条清晰路径：重试并启动 / 前往网络排查（或账号管理） / 仍要启动（兜底逃生舱）。
 */
export const HostLaunchPreflightDialog: React.FC<HostLaunchPreflightDialogProps> = ({
  hostName,
  result,
  isRetrying,
  onRetryAndLaunch,
  onForceLaunch,
  onOpenNetworkSettings,
  onOpenAccounts,
  onDismiss,
}) => {
  const { s, t } = useTranslation();
  const isAccountIssue = result.error_category === 'account';
  const isCatalogIssue = result.error_category === 'catalog' || result.error_kind === 'catalog_incomplete';

  const title = isAccountIssue
    ? t('hostLaunchPreflightTitleAccount', { hostName })
    : isCatalogIssue
      ? t('hostLaunchPreflightTitleCatalog', { hostName })
      : t('hostLaunchPreflightTitleNode', { hostName });

  const detail = resolvePreflightDetail(hostName, result, s, t);
  const riskText = isAccountIssue
    ? s.hostLaunchPreflightRiskAccount
    : result.has_cached_catalog
      ? t('hostLaunchPreflightRiskWithCache', { hostName, count: result.model_count })
      : t('hostLaunchPreflightRiskNoCache', { hostName });

  const forceLabel = result.has_cached_catalog
    ? s.hostLaunchPreflightForceWithCache
    : s.hostLaunchPreflightForceNoCache;

  const secondaryNavigate = isAccountIssue ? onOpenAccounts : onOpenNetworkSettings;
  const secondaryLabel = isAccountIssue
    ? s.hostLaunchPreflightGoAccounts
    : s.hostLaunchPreflightGoNetwork;

  return (
    <StudioDialogScaffold
      title={title}
      onDismiss={onDismiss}
      maxWidth={480}
      icon={
        <AlertTriangle
          size={18}
          style={{
            color:
              detail.variant === 'warning'
                ? 'var(--studio-status-warning, #B45309)'
                : 'var(--studio-status-error, #B91C1C)',
          }}
        />
      }
      actions={
        <div className="flex w-full flex-wrap items-center justify-between gap-2">
          <button
            type="button"
            disabled={isRetrying}
            onClick={onForceLaunch}
            className="cursor-pointer rounded-lg px-2 py-1.5 text-xs font-medium text-[var(--studio-text-muted)] transition-colors hover:text-[var(--studio-text-primary)] disabled:cursor-not-allowed disabled:opacity-50"
          >
            {forceLabel}
          </button>

          <div className="flex items-center gap-2">
            {secondaryNavigate && (
              <StudioButton
                variant="outlined"
                size="md"
                disabled={isRetrying}
                onClick={() => {
                  onDismiss();
                  secondaryNavigate();
                }}
              >
                {secondaryLabel}
              </StudioButton>
            )}
            <StudioButton
              variant="primary"
              size="md"
              disabled={isRetrying}
              onClick={onRetryAndLaunch}
              icon={isRetrying ? <Loader2 size={14} className="animate-spin" /> : <RefreshCw size={14} />}
            >
              {isRetrying ? s.hostLaunchPreflightRetrying : s.hostLaunchPreflightRetryAndLaunch}
            </StudioButton>
          </div>
        </div>
      }
    >
      <div className="space-y-3">
        <StudioInlineAlert variant={detail.variant} title={detail.headline}>
          <div>{detail.detail}</div>
          {result.message && result.message !== detail.detail && (
            <div className="mt-1 break-all font-mono text-[11px] opacity-80">{result.message}</div>
          )}
        </StudioInlineAlert>

        <p className="text-xs leading-relaxed text-[var(--studio-text-secondary)]">{riskText}</p>
      </div>
    </StudioDialogScaffold>
  );
};
