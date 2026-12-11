import React from 'react';
import type { OutboundProxyInspection } from '../../../types/ipc';
import { useTranslation } from '../../../i18n';
import { Loader2, ArrowRight } from 'lucide-react';
import { formatEgressCountryDisplay } from '../../../domain/quota/egressRegions';

/** 出站代理连接方式。 */
export type OutboundProxyMode = 'auto' | 'direct' | 'system' | 'manual';

/** 出站代理协议。 */
export type OutboundProxyProtocol = 'http' | 'socks5';

/** 出站代理配置。 */
export interface OutboundProxyDraft {
  mode: OutboundProxyMode;
  protocol: OutboundProxyProtocol;
  host: string;
  port: number;
  fallbackToDirect: boolean;
  /** 代理基础认证（可选），与后端 `outbound_proxy.auth` 一一对应。 */
  username?: string;
  password?: string;
}

/** 连通性测试结果（字段与 Go 端 `OutboundProxyTestResult` 的 json tag 严格对齐）。 */
export interface OutboundProxyTestResult {
  success: boolean;
  latency_ms: number;
  status_code?: number;
  direct: boolean;
  fell_back_to_direct: boolean;
  endpoint_label?: string;
  session_verified: boolean;
  warning?: string;
  error?: string;
  region_code?: string;
  country_name?: string;
}

/** 端点格式化。 */
const formatEndpoint = (protocol: OutboundProxyProtocol, address: string): string =>
  `${protocol === 'http' ? 'HTTP' : 'SOCKS5'} ${address}`;

/**
 * 出站代理状态与连通性测试条。
 *
 * 左侧：状态点 + 一行状态文案（按测试结果 / 当前模式动态生成）；
 * 右侧：胶囊按钮触发连通性测试，测试中显示 spinner。
 */
export const OutboundProxyStatusBar: React.FC<{
  draft: OutboundProxyDraft;
  inspection: OutboundProxyInspection | null;
  environmentProxyLabel?: string;
  testResult: OutboundProxyTestResult | null;
  isTesting: boolean;
  onTest: () => void;
}> = ({ draft, inspection, environmentProxyLabel, testResult, isTesting, onTest }) => {
  const { t, s, language } = useTranslation();
  const isEn = language === 'en-US';

  const isFallback = testResult?.fell_back_to_direct === true;
  const isWarning = !isFallback && testResult?.success === true && Boolean(testResult?.warning);
  const isSuccess = !isFallback && !isWarning && testResult?.success === true;
  const isFailed = !isFallback && !isWarning && testResult?.success === false;

  const dotColor = isTesting
    ? 'var(--md-sys-color-primary)'
    : isSuccess
      ? 'var(--studio-badge-success-dot, #065F46)'
      : isFallback || isWarning
        ? 'var(--studio-badge-warning-dot, #92400E)'
        : isFailed
          ? 'var(--studio-badge-error-dot, #B91C1C)'
          : 'var(--studio-badge-neutral-dot, #475569)';

  const containerBg = isSuccess
    ? 'var(--studio-badge-success-bg, #E6F2EC)'
    : isFallback || isWarning
      ? 'var(--studio-badge-warning-bg, #FBF0D9)'
      : isFailed
        ? 'var(--studio-badge-error-bg, #FDECEC)'
        : 'color-mix(in srgb, var(--md-sys-color-surface-variant) 32%, transparent)';

  const borderColor = isSuccess
    ? 'var(--studio-badge-success-border)'
    : isFallback || isWarning
      ? 'var(--studio-badge-warning-border)'
      : isFailed
        ? 'var(--studio-badge-error-border)'
        : 'color-mix(in srgb, var(--md-sys-color-outline-variant) 55%, transparent)';

  const textColor = isSuccess
    ? 'var(--studio-badge-success-fg, #064E3B)'
    : isFallback || isWarning
      ? 'var(--studio-badge-warning-fg, #78350F)'
      : isFailed
        ? 'var(--studio-badge-error-fg, #7F1D1D)'
        : 'var(--md-sys-color-on-surface-variant)';

  const defaultDescription = useProxyModeDescription({ draft, inspection, environmentProxyLabel });

  const endpointLabel =
    testResult?.endpoint_label ??
    (testResult?.direct
      ? s.settingsOutboundDirectRoute
      : formatEndpoint(draft.protocol, `${draft.host}:${draft.port}`));

  const egressDisplay = formatEgressCountryDisplay(testResult, isEn);
  const egressSuffix = egressDisplay
    ? t('accountsProxyEgressTooltipSuffix', { region: egressDisplay })
    : '';

  const displayText = isTesting
    ? s.settingsOutboundTesting
    : isFallback
      ? s.settingsOutboundTestFallback
      : isWarning
        ? `${s.settingsOutboundTestWarningPrefix}${testResult?.warning ?? ''}${egressSuffix}`
        : isSuccess
          ? `${t('settingsOutboundTestSuccess', {
              endpoint: endpointLabel,
              latencyMs: String(testResult?.latency_ms ?? 0),
            })}${testResult?.session_verified ? s.settingsOutboundTestSessionVerified : ''}${egressSuffix}`
          : isFailed
            ? t('settingsOutboundTestFailed', { error: testResult?.error ?? s.commonUnknown })
            : defaultDescription;

  // 状态条只放一行结论，完整诊断（代理错误、凭据问题）通过悬停与通知展示。
  const detailText = testResult?.error || testResult?.warning || undefined;

  return (
    <div
      className="flex w-full items-center justify-between gap-2 rounded-md border px-3 py-1.5"
      style={{ backgroundColor: containerBg, borderColor }}
    >
      <div className="flex min-w-0 flex-1 items-center gap-2">
        <span className="h-2 w-2 shrink-0 rounded-full" style={{ backgroundColor: dotColor }} />
        <span className="truncate text-xs" style={{ color: textColor }} title={detailText}>
          {displayText}
        </span>
      </div>

      <button
        type="button"
        onClick={onTest}
        disabled={isTesting}
        className="flex h-6 shrink-0 cursor-pointer items-center gap-1 rounded-full border px-2.5 text-[11px] font-medium text-[var(--md-sys-color-on-surface)] transition-colors disabled:cursor-not-allowed disabled:opacity-60"
        style={{
          backgroundColor: 'color-mix(in srgb, var(--md-sys-color-surface-variant) 85%, transparent)',
          borderColor: 'color-mix(in srgb, var(--md-sys-color-outline) 35%, transparent)',
        }}
      >
        {isTesting ? (
          <Loader2 size={10} className="studio-spin" />
        ) : (
          <ArrowRight size={10} className="opacity-60" />
        )}
        {isTesting ? s.settingsOutboundTesting : s.settingsOutboundTest}
      </button>
    </div>
  );
};

interface UseProxyModeDescriptionProps {
  draft: OutboundProxyDraft;
  inspection: OutboundProxyInspection | null;
  environmentProxyLabel: string | undefined;
}

function useProxyModeDescription({
  draft,
  inspection,
  environmentProxyLabel,
}: UseProxyModeDescriptionProps) {
  const { t, s } = useTranslation();
  /** 未测试时的默认说明。 */
  let defaultDescription: string;
  switch (draft.mode) {
    case 'direct':
      defaultDescription = s.settingsOutboundDirectActiveDesc;
      break;
    case 'auto':
      defaultDescription = inspection?.system_proxies.length
        ? t('settingsOutboundAutoActiveWithProxyDesc', { proxy: formatEndpoint(inspection.system_proxies[0].protocol as OutboundProxyProtocol, `${inspection.system_proxies[0].host}:${inspection.system_proxies[0].port}`) })
        : environmentProxyLabel
          ? t('settingsOutboundAutoActiveWithProxyDesc', { proxy: environmentProxyLabel })
          : s.settingsOutboundAutoActiveNoProxyDesc;
      break;
    case 'system':
      defaultDescription = inspection?.system_proxies.length
        ? `${s.settingsOutboundSystemActivePrefix}${formatEndpoint(inspection.system_proxies[0].protocol as OutboundProxyProtocol, `${inspection.system_proxies[0].host}:${inspection.system_proxies[0].port}`)}${draft.fallbackToDirect ? s.settingsOutboundFallbackEnabledSuffix : s.settingsOutboundStrictSuffix}`
        : s.settingsOutboundSystemMissingPrefix + (draft.fallbackToDirect ? s.settingsOutboundSystemMissingFallbackSuffix : s.settingsOutboundSystemMissingBlockedSuffix);
      break;
    case 'manual':
      defaultDescription =
        draft.host.trim() !== '' && draft.port >= 1 && draft.port <= 65535
          ? `${s.settingsOutboundManualActivePrefix}${formatEndpoint(draft.protocol, `${draft.host}:${draft.port}`)}${draft.fallbackToDirect ? s.settingsOutboundFallbackEnabledSuffix : s.settingsOutboundStrictSuffix}`
          : s.settingsOutboundManualInvalidDesc;
      break;
  }

  return defaultDescription;
}
