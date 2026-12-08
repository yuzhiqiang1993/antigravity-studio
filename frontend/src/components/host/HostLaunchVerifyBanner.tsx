import React, { useEffect, useState } from 'react';
import { AlertTriangle, CheckCircle2, ChevronDown, Loader2, MinusCircle, XCircle } from 'lucide-react';
import type { HostLaunchCheckItem, HostLaunchVerificationResult } from '../../types/ipc';
import { useTranslation } from '../../i18n';

export interface HostLaunchVerifyBannerProps {
  result: HostLaunchVerificationResult | null;
  verifying?: boolean;
  error?: string | null;
}

const CHECK_TITLE_KEYS: Record<string, keyof ReturnType<typeof useTranslation>['s']> = {
  host_path: 'settingsHostLaunchCheckHostPath',
  loopback_bypass: 'settingsHostLaunchCheckLoopback',
  proxy_tunnel: 'settingsHostLaunchCheckProxyTunnel',
  oauth_reachability: 'settingsHostLaunchCheckOAuth',
};

function formatCheckLatency(ms?: number): string {
  if (!ms || ms <= 0) return '';
  return ms >= 1000 ? `${(ms / 1000).toFixed(2)}s` : `${ms}ms`;
}

function statusPalette(status: string) {
  switch (status) {
    case 'fail':
      return {
        bg: 'var(--studio-badge-error-bg)',
        border: 'var(--studio-badge-error-border)',
        fg: 'var(--studio-badge-error-fg)',
        Icon: XCircle,
      };
    case 'warn':
      return {
        bg: 'var(--studio-badge-warning-bg, color-mix(in srgb, #D97706 10%, transparent))',
        border: 'var(--studio-badge-warning-border, color-mix(in srgb, #D97706 32%, transparent))',
        fg: 'var(--studio-badge-warning-fg, #B45309)',
        Icon: AlertTriangle,
      };
    case 'skipped':
      return {
        bg: 'var(--studio-badge-neutral-bg)',
        border: 'var(--studio-badge-neutral-border)',
        fg: 'var(--studio-text-secondary)',
        Icon: MinusCircle,
      };
    default:
      return {
        bg: 'var(--studio-badge-success-bg)',
        border: 'var(--studio-badge-success-border)',
        fg: 'var(--studio-badge-success-fg)',
        Icon: CheckCircle2,
      };
  }
}

/** 宿主启动配置检测结果条（弹窗与网络代理设置共用，贴近操作按钮展示；检测中即时提示，异常自动展开明细）。 */
export const HostLaunchVerifyBanner: React.FC<HostLaunchVerifyBannerProps> = ({
  result,
  verifying = false,
  error,
}) => {
  const { s } = useTranslation();
  const [expanded, setExpanded] = useState(false);

  useEffect(() => {
    if (!result) {
      setExpanded(false);
      return;
    }
    setExpanded(result.overall !== 'ok');
  }, [result]);

  if (verifying) {
    return (
      <div
        className="flex items-center gap-2 rounded-lg border px-2.5 py-2 text-[11px] font-medium"
        style={{
          backgroundColor: 'var(--md-sys-color-surface)',
          borderColor: 'color-mix(in srgb, var(--md-sys-color-primary) 35%, transparent)',
          color: 'var(--studio-text-accent)',
        }}
      >
        <Loader2 size={13} className="shrink-0 animate-spin" />
        <span>{s.settingsHostLaunchVerifyingHint}</span>
      </div>
    );
  }

  if (error) {
    const p = statusPalette('fail');
    return (
      <div
        className="flex items-start gap-2 rounded-lg border px-2.5 py-2 text-[11px]"
        style={{ backgroundColor: p.bg, borderColor: p.border, color: p.fg }}
      >
        <XCircle size={14} className="mt-0.5 shrink-0" />
        <span className="leading-snug">{error}</span>
      </div>
    );
  }

  if (!result) return null;

  const palette = statusPalette(result.overall);
  const OverallIcon = palette.Icon;
  const checks = result.checks ?? [];

  return (
    <div
      className="rounded-lg border text-[11px]"
      style={{ backgroundColor: palette.bg, borderColor: palette.border }}
    >
      <button
        type="button"
        onClick={() => setExpanded((prev) => !prev)}
        className="flex w-full cursor-pointer items-center justify-between gap-2 px-2.5 py-2 text-left"
      >
        <div className="flex min-w-0 items-center gap-1.5 font-semibold" style={{ color: palette.fg }}>
          <OverallIcon size={14} className="shrink-0" />
          <span className="leading-snug">{result.summary}</span>
        </div>
        {checks.length > 0 && (
          <span
            className="inline-flex shrink-0 items-center gap-0.5 text-[10px] font-medium"
            style={{ color: palette.fg }}
          >
            <span>{expanded ? s.settingsHostLaunchVerifyHideDetails : s.settingsHostLaunchVerifyShowDetails}</span>
            <ChevronDown
              size={12}
              className={expanded ? 'rotate-180 transition-transform' : 'transition-transform'}
            />
          </span>
        )}
      </button>

      {expanded && checks.length > 0 && (
        <div
          className="divide-y border-t px-2.5 py-1"
          style={{
            borderColor: palette.border,
            backgroundColor: 'color-mix(in srgb, var(--md-sys-color-surface) 88%, transparent)',
          }}
        >
          {checks.map((item) => (
            <VerifyCheckRow key={item.id} item={item} />
          ))}
        </div>
      )}
    </div>
  );
};

function VerifyCheckRow({ item }: { item: HostLaunchCheckItem }) {
  const { s } = useTranslation();
  const palette = statusPalette(item.status);
  const StatusIcon = palette.Icon;
  const titleKey = CHECK_TITLE_KEYS[item.id];
  const label = (titleKey ? s[titleKey] : item.id) || item.id;
  const latency = formatCheckLatency(item.latency_ms);

  return (
    <div
      className="flex items-start gap-2 py-1.5"
      style={{ borderColor: 'color-mix(in srgb, var(--md-sys-color-outline-variant) 40%, transparent)' }}
    >
      <StatusIcon size={13} className="mt-0.5 shrink-0" style={{ color: palette.fg }} />
      <div className="min-w-0 flex-1">
        <div className="flex flex-wrap items-center justify-between gap-1.5">
          <span className="font-semibold text-[var(--md-sys-color-on-surface)]">{label}</span>
          <div className="flex items-center gap-1.5">
            <span className="font-mono text-[11px]" style={{ color: palette.fg }}>
              {item.summary}
            </span>
            {latency && (
              <span className="font-mono text-[10px] text-[var(--md-sys-color-on-surface-variant)]">
                {latency}
              </span>
            )}
          </div>
        </div>
        {item.detail && (
          <p className="mt-0.5 leading-snug text-[var(--md-sys-color-on-surface-variant)]">
            {item.detail}
          </p>
        )}
      </div>
    </div>
  );
}
