import React, { useMemo, useState } from 'react';
import { AlertTriangle, ChevronDown, Globe, Network, Pencil } from 'lucide-react';
import type {
  AccountInfo,
  LocalProxyHint,
  OutboundProxyConfig,
} from '../../types/ipc';
import { useTranslation } from '../../i18n';
import { useConfigStore } from '../../stores/useConfigStore';
import { StudioDropdownMenu, StudioDropdownMenuItem, StudioMenuDivider, StudioMenuSectionLabel } from '../ui/StudioMenu';
import { StudioSegmented } from '../ui/StudioSegmented';
import { StudioTextField } from '../ui/StudioTextField';
import type { BrowserProxyMode } from '../../domain/browser/targetDisplay';
import { parseCustomProxyDraft, type CustomProxyDraft } from './BrowserCustomProxyFields';

export interface ResolvedProxyPreview {
  label: string;
  effectiveProxy: string;
  tone: 'ok' | 'neutral' | 'warn';
  warnText: string;
  matchedHint: LocalProxyHint | null;
}

export function resolveProxyPreview(params: {
  proxyMode: BrowserProxyMode;
  customDraft: CustomProxyDraft;
  isGecko: boolean;
  selectedAccount: AccountInfo | null;
  globalProxy: OutboundProxyConfig | null;
  localProxyHints: LocalProxyHint[];
  s: ReturnType<typeof useTranslation>['s'];
}): ResolvedProxyPreview {
  const { proxyMode, customDraft, isGecko, selectedAccount, globalProxy, localProxyHints, s } = params;
  const findHint = (host: string, port: number) =>
    localProxyHints.find((h) => h.host.toLowerCase() === host.toLowerCase() && h.port === port) ?? null;

  if (proxyMode === 'system') {
    return { label: s.browserProxyModeSystem, effectiveProxy: '', tone: 'neutral', warnText: '', matchedHint: null };
  }
  if (proxyMode === 'account') {
    const cfg = selectedAccount?.proxy_config;
    const hasAuth = Boolean(cfg?.username?.trim() || cfg?.password);
    if (!cfg?.enabled || !cfg.host?.trim() || !cfg.port) {
      return { label: `${s.browserProxyModeAccount} · ${s.browserFormProxyNotConfigured}`, effectiveProxy: '', tone: 'neutral', warnText: '', matchedHint: null };
    }
    const url = `${(cfg.protocol || 'http').toLowerCase()}://${cfg.host.trim()}:${cfg.port}`;
    const warn = isGecko ? s.browserProxyGeckoHint : hasAuth ? s.browserProxyAuthWarning : '';
    return { label: `${s.browserProxyModeAccount} · ${url}`, effectiveProxy: warn ? '' : url, tone: warn ? 'warn' : 'ok', warnText: warn, matchedHint: findHint(cfg.host.trim(), cfg.port) };
  }
  if (proxyMode === 'global') {
    const hasAuth = Boolean(globalProxy?.auth?.username?.trim() || globalProxy?.auth?.password);
    if (globalProxy?.mode !== 'manual' || !globalProxy.host?.trim() || !globalProxy.port) {
      return { label: `${s.browserProxyModeGlobal} · ${s.browserFormProxyNotConfigured}`, effectiveProxy: '', tone: 'neutral', warnText: '', matchedHint: null };
    }
    const url = `${(globalProxy.protocol || 'http').toLowerCase()}://${globalProxy.host.trim()}:${globalProxy.port}`;
    const warn = isGecko ? s.browserProxyGeckoHint : hasAuth ? s.browserProxyAuthWarning : '';
    return { label: `${s.browserProxyModeGlobal} · ${url}`, effectiveProxy: warn ? '' : url, tone: warn ? 'warn' : 'ok', warnText: warn, matchedHint: findHint(globalProxy.host.trim(), globalProxy.port) };
  }
  if (isGecko) {
    return { label: s.browserProxyModeCustom, effectiveProxy: '', tone: 'warn', warnText: s.browserProxyGeckoHint, matchedHint: null };
  }
  const parsed = parseCustomProxyDraft(customDraft);
  if (!parsed) {
    return { label: s.browserProxyModeCustom, effectiveProxy: '', tone: 'warn', warnText: s.browserProxyCustomHint, matchedHint: null };
  }
  const url = `${parsed.protocol}://${parsed.host}:${parsed.port}`;
  const hint = findHint(parsed.host, parsed.port);
  return {
    label: hint ? hint.label : url,
    effectiveProxy: url,
    tone: 'ok',
    warnText: '',
    matchedHint: hint,
  };
}

function ManualCustomProxyRow({
  draft,
  onChange,
}: {
  draft: CustomProxyDraft;
  onChange: (next: CustomProxyDraft) => void;
}) {
  const { s } = useTranslation();
  return (
    <div className="flex flex-wrap items-center gap-1.5">
      <StudioSegmented<'http' | 'socks5'>
        value={draft.protocol}
        onChange={(protocol) => onChange({ ...draft, protocol })}
        size="sm"
        height={32}
        options={[
          { value: 'http', label: 'HTTP' },
          { value: 'socks5', label: 'SOCKS5' },
        ]}
      />
      <StudioTextField
        value={draft.host}
        onValueChange={(host) => onChange({ ...draft, host })}
        placeholder={s.browserProxyCustomHost}
        height={32}
        fontSize={12}
        className="min-w-[132px] flex-1"
      />
      <StudioTextField
        value={draft.port}
        onValueChange={(port) => onChange({ ...draft, port: port.replace(/[^0-9]/g, '') })}
        placeholder={s.browserProxyCustomPort}
        height={32}
        fontSize={12}
        className="w-[76px]"
      />
    </div>
  );
}

function ProxyDropdownItems({
  proxyMode,
  isGecko,
  accountProxyText,
  globalProxyText,
  localProxyHints,
  matchedHint,
  showManualRow,
  onSelectMode,
  onSelectHint,
  onSelectManual,
}: {
  proxyMode: BrowserProxyMode;
  isGecko: boolean;
  accountProxyText: string;
  globalProxyText: string;
  localProxyHints: LocalProxyHint[];
  matchedHint: LocalProxyHint | null;
  showManualRow: boolean;
  onSelectMode: (mode: BrowserProxyMode) => void;
  onSelectHint: (hint: LocalProxyHint) => void;
  onSelectManual: () => void;
}) {
  const { s } = useTranslation();
  return (
    <>
      <StudioMenuSectionLabel text={s.browserFormProxySectionModes} />
      <StudioDropdownMenuItem text={s.browserProxyModeSystem} leadingIcon={<Globe size={14} />} isSelected={proxyMode === 'system'} showCheckSlot onClick={() => onSelectMode('system')} />
      <StudioDropdownMenuItem text={s.browserProxyModeAccount} leadingIcon={<Network size={14} />} trailingText={accountProxyText} isSelected={proxyMode === 'account'} showCheckSlot onClick={() => onSelectMode('account')} />
      <StudioDropdownMenuItem text={s.browserProxyModeGlobal} leadingIcon={<Network size={14} />} trailingText={globalProxyText} isSelected={proxyMode === 'global'} showCheckSlot onClick={() => onSelectMode('global')} />
      {!isGecko && localProxyHints.length > 0 && (
        <>
          <StudioMenuDivider />
          <StudioMenuSectionLabel text={s.browserFormProxySectionLocal} />
          {localProxyHints.slice(0, 14).map((hint) => (
            <StudioDropdownMenuItem
              key={`${hint.protocol}://${hint.host}:${hint.port}`}
              text={hint.label}
              leadingIcon={
                <span
                  className="h-2 w-2 shrink-0 rounded-full"
                  style={{ backgroundColor: hint.reachable ? 'var(--studio-status-success)' : 'var(--studio-text-muted)' }}
                />
              }
              trailingText={hint.timezone ? hint.region || hint.timezone : `${hint.port}`}
              isSelected={proxyMode === 'custom' && matchedHint?.host === hint.host && matchedHint?.port === hint.port}
              showCheckSlot
              onClick={() => onSelectHint(hint)}
            />
          ))}
        </>
      )}
      {!isGecko && (
        <>
          <StudioMenuDivider />
          <StudioDropdownMenuItem text={s.browserFormProxyPickerManual} leadingIcon={<Pencil size={13} />} isSelected={proxyMode === 'custom' && showManualRow} showCheckSlot onClick={onSelectManual} />
        </>
      )}
    </>
  );
}

/** 一行式出口代理选择器：本机 Clash/本地代理端口直接作为一级选项点选，仅手填时展开单行输入。 */
export const BrowserProxySelector: React.FC<{
  proxyMode: BrowserProxyMode;
  customDraft: CustomProxyDraft;
  localProxyHints: LocalProxyHint[];
  selectedAccount: AccountInfo | null;
  isGecko: boolean;
  onChangeMode: (mode: BrowserProxyMode) => void;
  onChangeCustomDraft: (draft: CustomProxyDraft) => void;
}> = ({
  proxyMode,
  customDraft,
  localProxyHints,
  selectedAccount,
  isGecko,
  onChangeMode,
  onChangeCustomDraft,
}) => {
  const { s } = useTranslation();
  const globalProxy = useConfigStore((st) => st.config?.outbound_proxy ?? null);
  const [menuOpen, setMenuOpen] = useState(false);
  const [manualInputOpen, setManualInputOpen] = useState(false);

  const preview = useMemo(
    () => resolveProxyPreview({ proxyMode, customDraft, isGecko, selectedAccount, globalProxy, localProxyHints, s }),
    [proxyMode, customDraft, isGecko, selectedAccount, globalProxy, localProxyHints, s],
  );
  const accountProxyText =
    selectedAccount?.proxy_config?.enabled && selectedAccount.proxy_config.host && selectedAccount.proxy_config.port
      ? `${selectedAccount.proxy_config.host}:${selectedAccount.proxy_config.port}`
      : s.browserFormProxyNotConfigured;
  const globalProxyText =
    globalProxy?.mode === 'manual' && globalProxy.host && globalProxy.port
      ? `${globalProxy.host}:${globalProxy.port}`
      : s.browserFormProxyNotConfigured;
  const showManualRow = proxyMode === 'custom' && !isGecko && (manualInputOpen || !preview.matchedHint);
  const dotColor =
    preview.tone === 'ok'
      ? 'var(--studio-status-success)'
      : preview.tone === 'warn'
        ? 'var(--studio-status-warning)'
        : 'var(--studio-text-muted)';

  return (
    <div className="flex flex-col gap-1.5">
      <div className="relative">
        <button
          type="button"
          onClick={() => setMenuOpen((v) => !v)}
          className="flex h-9 w-full cursor-pointer items-center justify-between gap-2 rounded-lg border px-3 text-[12px] font-medium transition-colors hover:border-[var(--md-sys-color-outline)]"
          style={{
            backgroundColor: 'var(--md-sys-color-surface)',
            borderColor: preview.tone === 'warn'
              ? 'color-mix(in srgb, var(--studio-status-warning) 50%, transparent)'
              : 'color-mix(in srgb, var(--md-sys-color-outline-variant) 70%, transparent)',
            color: 'var(--studio-text-primary)',
          }}
        >
          <span className="flex min-w-0 items-center gap-2">
            <span className="h-2 w-2 shrink-0 rounded-full" style={{ backgroundColor: dotColor }} />
            <span className="truncate">{preview.label}</span>
          </span>
          <ChevronDown size={13} className="shrink-0 text-[var(--studio-text-muted)]" />
        </button>
        <StudioDropdownMenu open={menuOpen} onClose={() => setMenuOpen(false)} minWidth={320} maxHeight={340}>
          <ProxyDropdownItems
            proxyMode={proxyMode}
            isGecko={isGecko}
            accountProxyText={accountProxyText}
            globalProxyText={globalProxyText}
            localProxyHints={localProxyHints}
            matchedHint={preview.matchedHint}
            showManualRow={showManualRow}
            onSelectMode={(mode) => { onChangeMode(mode); setManualInputOpen(false); setMenuOpen(false); }}
            onSelectHint={(hint) => {
              onChangeMode('custom');
              onChangeCustomDraft({ protocol: hint.protocol === 'socks5' ? 'socks5' : 'http', host: hint.host, port: String(hint.port) });
              setManualInputOpen(false);
              setMenuOpen(false);
            }}
            onSelectManual={() => { onChangeMode('custom'); setManualInputOpen(true); setMenuOpen(false); }}
          />
        </StudioDropdownMenu>
      </div>
      {showManualRow && <ManualCustomProxyRow draft={customDraft} onChange={onChangeCustomDraft} />}
      {preview.warnText && (
        <div
          className="flex items-start gap-1.5 rounded-lg px-2.5 py-1.5 text-[11px]"
          style={{
            backgroundColor: 'color-mix(in srgb, var(--studio-status-warning-container) 42%, transparent)',
            color: 'var(--studio-status-warning)',
          }}
        >
          <AlertTriangle size={12} className="mt-0.5 shrink-0" />
          <span>{preview.warnText}</span>
        </div>
      )}
    </div>
  );
};
