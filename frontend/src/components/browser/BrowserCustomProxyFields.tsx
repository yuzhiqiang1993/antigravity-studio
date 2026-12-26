import { isValidTcpPort } from '../../utils/gatewayPort';
import defaults from '../../studioDefaults.json' with { type: 'json' };
import React from 'react';
import { AlertTriangle } from 'lucide-react';
import type {
  BrowserCustomProxy,
  BrowserEnvironmentSnapshot,
  BrowserLaunchTarget,
} from '../../types/ipc';
import { useTranslation } from '../../i18n';
import { assessAccountTargetLoginState, browserLoginWarning } from '../../domain/browser/targetDisplay';
import { usePrivacyStore } from '../../stores/usePrivacyStore';

export interface CustomProxyDraft {
  protocol: 'http' | 'socks5';
  host: string;
  port: string;
}

export function customProxyToDraft(proxy: BrowserCustomProxy | null | undefined): CustomProxyDraft {
  return {
    protocol: proxy?.protocol === 'socks5' ? 'socks5' : 'http',
    host: proxy?.host || defaults.LoopbackIPv4,
    port: String(proxy?.port || defaults.OutboundProxyPort),
  };
}

export function parseCustomProxyDraft(draft: CustomProxyDraft): BrowserCustomProxy | null {
  const host = draft.host.trim();
  const port = Number.parseInt(draft.port.trim(), 10);
  if (!host || !isValidTcpPort(port)) return null;
  if (/[\s/@\\]/.test(host)) return null;
  return { protocol: draft.protocol, host, port };
}

/** 基于 Local State 纯文本邮箱的账号一致性提醒条（零 Cookie 侵入）。 */
export const BrowserLoginWarningBanner: React.FC<{
  snapshot: BrowserEnvironmentSnapshot | null;
  target: BrowserLaunchTarget;
  accountEmail: string;
  hasExplicitBinding: boolean;
}> = ({ snapshot, target, accountEmail, hasExplicitBinding }) => {
  const { t } = useTranslation();
  const privacy = usePrivacyStore((st) => st.isPrivacyMode);
  const assessment = assessAccountTargetLoginState(snapshot, target, accountEmail, hasExplicitBinding);
  const message = browserLoginWarning(assessment, accountEmail, privacy, t);
  if (!message) return null;

  return (
    <div
      role="status"
      className="flex items-start gap-1.5 rounded-lg border px-2.5 py-1.5 text-[11px] leading-snug"
      style={{
        backgroundColor: 'color-mix(in srgb, var(--studio-status-warning-container) 38%, transparent)',
        borderColor: 'color-mix(in srgb, var(--studio-status-warning) 32%, transparent)',
        color: 'var(--studio-status-warning)',
      }}
    >
      <AlertTriangle size={12} className="mt-0.5 shrink-0" />
      <span>{message}</span>
    </div>
  );
};
