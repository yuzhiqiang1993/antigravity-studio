import React from 'react';
import { AlertTriangle } from 'lucide-react';
import type {
  BrowserCustomProxy,
  BrowserEnvironmentSnapshot,
  BrowserLaunchTarget,
} from '../../types/ipc';
import { useTranslation } from '../../i18n';
import { assessAccountTargetLoginState } from '../../domain/browser/targetDisplay';

export interface CustomProxyDraft {
  protocol: 'http' | 'socks5';
  host: string;
  port: string;
}

export function customProxyToDraft(proxy: BrowserCustomProxy | null | undefined): CustomProxyDraft {
  if (!proxy) {
    return { protocol: 'http', host: '127.0.0.1', port: '7890' };
  }
  return {
    protocol: proxy.protocol === 'socks5' ? 'socks5' : 'http',
    host: proxy.host || '127.0.0.1',
    port: proxy.port ? String(proxy.port) : '7890',
  };
}

export function parseCustomProxyDraft(draft: CustomProxyDraft): BrowserCustomProxy | null {
  const host = draft.host.trim();
  const port = Number.parseInt(draft.port.trim(), 10);
  if (!host || !Number.isInteger(port) || port < 1 || port > 65535) return null;
  if (/[\s/@\\]/.test(host)) return null;
  return { protocol: draft.protocol, host, port };
}

/** 基于 Local State 纯文本邮箱的账号一致性提醒条（零 Cookie 侵入）。 */
export const BrowserLoginWarningBanner: React.FC<{
  snapshot: BrowserEnvironmentSnapshot | null;
  target: BrowserLaunchTarget;
  accountEmail: string;
  hasExplicitBinding: boolean;
  showUnboundHint?: boolean;
}> = ({ snapshot, target, accountEmail, hasExplicitBinding, showUnboundHint = false }) => {
  const { s, t } = useTranslation();
  const assessment = assessAccountTargetLoginState(snapshot, target, accountEmail, hasExplicitBinding);
  let message = '';
  if (assessment.status === 'mismatch' && assessment.detectedEmail) {
    message = t('browserLoginWarningMismatch', { detected: assessment.detectedEmail });
  } else if (assessment.status === 'unlogged') {
    message = t('browserLoginWarningUnlogged', { email: accountEmail });
  } else if (showUnboundHint && assessment.status === 'unbound_default') {
    message = s.browserLoginWarningUnbound;
  }
  if (!message) return null;

  return (
    <div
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
