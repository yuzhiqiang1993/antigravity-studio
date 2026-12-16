import React, { useCallback, useEffect, useMemo, useRef, useState } from 'react';
import { Globe, Loader2, Lock, RefreshCw, RotateCcw, ShieldCheck, Terminal, X } from 'lucide-react';
import type {
  HostLaunchArgItem,
  HostLaunchEnvItem,
  HostLaunchPreview,
  HostLaunchVerificationResult,
} from '../../types/ipc';
import { useTranslation } from '../../i18n';
import { StudioApi } from '../../ipc/bindings';
import { useConfigStore } from '../../stores/useConfigStore';
import { notify } from '../../stores/useNotificationStore';
import { configSaveErrorMessage, runConfigSave } from '../../utils/configSave';
import { readErrorMessage } from '../../utils/errorMessage';
import { StudioSwitch } from '../ui/StudioSwitch';
import { HostLaunchVerifyBanner } from './HostLaunchVerifyBanner';

export interface HostLaunchInjectionPreviewProps {
  hostKey: string;
}

type TranslationStrings = ReturnType<typeof useTranslation>['s'];

/** 归一化宿主 key，保证 vscode 与 extension 共享同一份排除项。 */
function normalizeExclusionHostKey(hostKey: string): string {
  const lower = hostKey.trim().toLowerCase();
  return lower === 'vscode' ? 'extension' : lower;
}

/** 去重展示环境变量：Unix 下 HTTP_PROXY / http_proxy 值相同，预览区只列大写主键避免刷屏。 */
function deduplicateDisplayEnv(items: HostLaunchEnvItem[]): HostLaunchEnvItem[] {
  const seen = new Set<string>();
  const out: HostLaunchEnvItem[] = [];
  for (const item of items) {
    const upper = item.key.toUpperCase();
    if (seen.has(upper)) continue;
    seen.add(upper);
    out.push(item);
  }
  return out;
}

function buildUpdatedExcludedMap(
  current: Record<string, string[] | undefined> | undefined,
  hostKey: string,
  itemId: string,
  exclude: boolean,
): Record<string, string[]> {
  const normHost = normalizeExclusionHostKey(hostKey);
  const next: Record<string, string[]> = {};
  for (const [key, list] of Object.entries(current ?? {})) {
    if (!Array.isArray(list) || list.length === 0) continue;
    const normKey = normalizeExclusionHostKey(key);
    const merged = new Set([...(next[normKey] ?? []), ...list]);
    next[normKey] = Array.from(merged);
  }
  const targetSet = new Set(next[normHost] ?? []);
  if (exclude) {
    targetSet.add(itemId);
  } else {
    targetSet.delete(itemId);
  }
  if (targetSet.size > 0) {
    next[normHost] = Array.from(targetSet);
  } else {
    delete next[normHost];
  }
  return next;
}

function resolveProxyStatusNote(
  preview: HostLaunchPreview | null,
  s: TranslationStrings,
): string | null {
  if (!preview || preview.proxy_env_status === 'injected') return null;
  switch (preview.proxy_env_status) {
    case 'disabled':
      return s.settingsHostLaunchPreviewProxyDisabled;
    case 'direct':
      return s.settingsHostLaunchPreviewProxyDirect;
    case 'auth_skipped':
      return s.settingsHostLaunchPreviewProxyAuthSkipped;
    case 'excluded':
      return s.settingsHostLaunchPreviewProxyExcluded;
    default:
      return s.settingsHostLaunchPreviewProxyUnavailable;
  }
}

function useHostLaunchPreview(hostKey: string) {
  const { s } = useTranslation();
  const [preview, setPreview] = useState<HostLaunchPreview | null>(null);
  const [loading, setLoading] = useState(true);
  const [loadError, setLoadError] = useState<string | null>(null);
  const reqSeqRef = useRef(0);

  const reload = useCallback(async () => {
    const seq = ++reqSeqRef.current;
    setLoading(true);
    setLoadError(null);
    try {
      const result = await StudioApi.getHostLaunchPreview(hostKey);
      if (reqSeqRef.current !== seq) return;
      setPreview(result);
    } catch (err: unknown) {
      if (reqSeqRef.current !== seq) return;
      setPreview(null);
      setLoadError(readErrorMessage(err) || s.commonUnknownError);
    } finally {
      if (reqSeqRef.current === seq) {
        setLoading(false);
      }
    }
  }, [hostKey, s.commonUnknownError]);

  useEffect(() => {
    setPreview(null);
    setLoadError(null);
    void reload();
    return () => {
      reqSeqRef.current += 1;
    };
  }, [reload]);

  return { preview, setPreview, loading, loadError, setLoadError, reload };
}

interface PreviewHeaderProps {
  loading: boolean;
  verifying: boolean;
  mutating: boolean;
  onVerify: () => void;
  onReload: () => void;
}

function PreviewHeader({ loading, verifying, mutating, onVerify, onReload }: PreviewHeaderProps) {
  const { s } = useTranslation();

  return (
    <div className="flex items-center justify-between gap-2">
      <div className="flex items-center gap-1.5 text-xs font-semibold text-[var(--md-sys-color-on-surface)]">
        <Terminal size={14} className="text-[var(--md-sys-color-primary)]" />
        <span>{s.settingsHostLaunchPreviewTitle}</span>
      </div>
      <div className="flex items-center gap-1.5">
        <button
          type="button"
          onClick={onVerify}
          disabled={verifying || loading || mutating}
          className="inline-flex cursor-pointer items-center gap-1 rounded-md border px-2 py-0.5 text-[11px] font-semibold transition-colors hover:brightness-95 disabled:opacity-50"
          style={{
            backgroundColor: 'var(--md-sys-color-surface)',
            borderColor: 'color-mix(in srgb, var(--md-sys-color-primary) 35%, transparent)',
            color: 'var(--studio-text-accent)',
          }}
        >
          {verifying ? <Loader2 size={11} className="animate-spin" /> : <ShieldCheck size={11} />}
          <span>{verifying ? s.settingsHostLaunchVerifying : s.settingsHostLaunchVerifyBtn}</span>
        </button>
        <button
          type="button"
          onClick={onReload}
          disabled={loading || verifying || mutating}
          className="inline-flex cursor-pointer items-center gap-1 rounded-md px-1.5 py-0.5 text-[11px] font-medium transition-colors hover:bg-[color-mix(in_srgb,var(--md-sys-color-on-surface)_8%,transparent)] disabled:opacity-50"
          style={{ color: 'var(--studio-text-accent)' }}
        >
          <RefreshCw size={11} className={loading ? 'animate-spin' : undefined} />
          <span>{s.commonRefresh}</span>
        </button>
      </div>
    </div>
  );
}

interface ProxyEnvQuickToggleProps {
  checked: boolean;
  disabled: boolean;
  onChange: (checked: boolean) => void;
}

function ProxyEnvQuickToggle({ checked, disabled, onChange }: ProxyEnvQuickToggleProps) {
  const { s } = useTranslation();

  return (
    <div
      className="flex items-center justify-between gap-3 rounded-lg border px-2.5 py-2"
      style={{
        backgroundColor: 'var(--md-sys-color-surface)',
        borderColor: 'color-mix(in srgb, var(--md-sys-color-outline-variant) 55%, transparent)',
      }}
    >
      <div className="flex min-w-0 items-center gap-2">
        <Globe size={14} className="shrink-0 text-[var(--md-sys-color-primary)]" />
        <div className="min-w-0">
          <div className="text-xs font-semibold text-[var(--md-sys-color-on-surface)]">
            {s.settingsHostLaunchProxyEnvTitle}
          </div>
          <div className="text-[11px] leading-snug text-[var(--md-sys-color-on-surface-variant)]">
            {s.settingsHostLaunchProxyEnvShortDesc}
          </div>
        </div>
      </div>
      <StudioSwitch size="sm" checked={checked} disabled={disabled} onChange={onChange} />
    </div>
  );
}

function useHostLaunchVerify(
  hostKey: string,
  setPreview: React.Dispatch<React.SetStateAction<HostLaunchPreview | null>>,
  setLoadError: React.Dispatch<React.SetStateAction<string | null>>,
) {
  const { s } = useTranslation();
  const [verifying, setVerifying] = useState(false);
  const [verifyResult, setVerifyResult] = useState<HostLaunchVerificationResult | null>(null);
  const [verifyError, setVerifyError] = useState<string | null>(null);
  const verifySeqRef = useRef(0);

  const resetVerify = useCallback(() => {
    verifySeqRef.current += 1;
    setVerifying(false);
    setVerifyResult(null);
    setVerifyError(null);
  }, []);

  useEffect(() => {
    resetVerify();
  }, [hostKey, resetVerify]);

  const runVerify = useCallback(async (blocked: boolean) => {
    if (verifying || blocked) return;
    const seq = ++verifySeqRef.current;
    setVerifying(true);
    setVerifyError(null);
    try {
      const result = await StudioApi.verifyHostLaunchConfig(hostKey);
      if (verifySeqRef.current !== seq) return;
      setVerifyResult(result);
      if (result.preview) {
        setPreview(result.preview);
        setLoadError(null);
      }
    } catch (err: unknown) {
      if (verifySeqRef.current !== seq) return;
      setVerifyResult(null);
      setVerifyError(readErrorMessage(err) || s.commonUnknownError);
    } finally {
      if (verifySeqRef.current === seq) {
        setVerifying(false);
      }
    }
  }, [hostKey, verifying, s.commonUnknownError, setLoadError, setPreview]);

  return { verifying, verifyResult, verifyError, resetVerify, runVerify };
}

/** 宿主启动弹窗内的透明预览区块：紧贴检测按钮展示实测反馈，并支持按项移除与恢复自动注入配置。 */
export const HostLaunchInjectionPreview: React.FC<HostLaunchInjectionPreviewProps> = ({ hostKey }) => {
  const { t, s } = useTranslation();
  const proxyEnvEnabled = useConfigStore((state) => state.config?.host_launch_proxy_env_enabled !== false);
  const { preview, setPreview, loading, loadError, setLoadError, reload } = useHostLaunchPreview(hostKey);
  const { verifying, verifyResult, verifyError, resetVerify, runVerify } = useHostLaunchVerify(hostKey, setPreview, setLoadError);
  const [mutating, setMutating] = useState(false);

  const displayEnv = useMemo(
    () => deduplicateDisplayEnv(preview?.auto_env ?? []),
    [preview?.auto_env],
  );
  const autoArgs = preview?.auto_args ?? [];
  const proxyStatusNote = resolveProxyStatusNote(preview, s);
  const controlsBusy = mutating || verifying;

  const runMutation = async (patch: Record<string, unknown>) => {
    if (controlsBusy) return;
    setMutating(true);
    resetVerify();
    try {
      const ok = await runConfigSave(
        () => useConfigStore.getState().patchAndSave(patch),
        () => notify.success(s.settingsConfigSaved),
        (error) => notify.error(t('settingsConfigSaveFailed', { error: configSaveErrorMessage(error) })),
      );
      if (ok) {
        await reload();
      }
    } finally {
      setMutating(false);
    }
  };

  const handleToggleExclusion = (itemId: string, exclude: boolean) => {
    const current = useConfigStore.getState().config?.host_launch_excluded_injections;
    const nextMap = buildUpdatedExcludedMap(current, hostKey, itemId, exclude);
    void runMutation({ host_launch_excluded_injections: nextMap });
  };

  const handleReload = () => {
    if (controlsBusy) return;
    resetVerify();
    void reload();
  };

  return (
    <div
      className="space-y-2.5 rounded-xl border p-3"
      style={{
        backgroundColor: 'color-mix(in srgb, var(--md-sys-color-surface-variant) 32%, transparent)',
        borderColor: 'color-mix(in srgb, var(--md-sys-color-outline-variant) 60%, transparent)',
      }}
    >
      <PreviewHeader
        loading={loading}
        verifying={verifying}
        mutating={mutating}
        onVerify={() => void runVerify(mutating)}
        onReload={handleReload}
      />

      {/* 结果条紧跟检测按钮，点击后第一帧即可见反馈，无需向下翻找 */}
      <HostLaunchVerifyBanner verifying={verifying} result={verifyResult} error={verifyError} />

      <ProxyEnvQuickToggle
        checked={proxyEnvEnabled}
        disabled={controlsBusy}
        onChange={(checked) => void runMutation({ host_launch_proxy_env_enabled: checked })}
      />

      {loading && !preview ? (
        <p className="text-[11px] text-[var(--md-sys-color-on-surface-variant)]">{s.commonLoading}</p>
      ) : loadError ? (
        <p role="alert" className="text-[11px] text-[var(--md-sys-color-error)]">{loadError}</p>
      ) : (
        <PreviewEntryList
          autoArgs={autoArgs}
          displayEnv={displayEnv}
          proxyStatusNote={proxyStatusNote}
          disabled={controlsBusy}
          onToggleExclusion={handleToggleExclusion}
        />
      )}
    </div>
  );
};

interface InjectionActionControlProps {
  itemId: string;
  removable: boolean;
  excluded?: boolean;
  lockTooltip: string;
  sourceLabel: string;
  disabled: boolean;
  onToggleExclusion: (itemId: string, exclude: boolean) => void;
}

function InjectionActionControl({
  itemId,
  removable,
  excluded,
  lockTooltip,
  sourceLabel,
  disabled,
  onToggleExclusion,
}: InjectionActionControlProps) {
  const { s } = useTranslation();

  if (excluded) {
    return (
      <div className="flex shrink-0 items-center gap-1.5">
        <span
          className="rounded px-1.5 py-0.5 text-[10px] font-medium"
          style={{
            backgroundColor: 'color-mix(in srgb, var(--md-sys-color-surface-variant) 65%, transparent)',
            color: 'var(--md-sys-color-on-surface-variant)',
          }}
        >
          {s.settingsHostLaunchPreviewRemovedTag}
        </span>
        {removable && (
          <button
            type="button"
            disabled={disabled}
            onClick={() => onToggleExclusion(itemId, false)}
            className="inline-flex cursor-pointer items-center gap-0.5 rounded px-1.5 py-0.5 text-[10px] font-semibold transition-colors hover:bg-[color-mix(in_srgb,var(--md-sys-color-primary)_10%,transparent)] disabled:opacity-50"
            style={{ color: 'var(--studio-text-accent)' }}
          >
            <RotateCcw size={10} />
            <span>{s.settingsHostLaunchPreviewRestoreBtn}</span>
          </button>
        )}
      </div>
    );
  }

  return (
    <div className="flex shrink-0 items-center gap-1.5">
      <span
        className="rounded px-1.5 py-0.5 text-[10px] font-medium"
        style={{
          backgroundColor: 'color-mix(in srgb, var(--md-sys-color-surface-variant) 65%, transparent)',
          color: 'var(--md-sys-color-on-surface-variant)',
        }}
      >
        {sourceLabel}
      </span>
      {removable ? (
        <button
          type="button"
          disabled={disabled}
          title={s.settingsHostLaunchPreviewRemoveBtn}
          aria-label={s.settingsHostLaunchPreviewRemoveBtn}
          onClick={() => onToggleExclusion(itemId, true)}
          className="inline-flex h-5 w-5 cursor-pointer items-center justify-center rounded text-[var(--md-sys-color-on-surface-variant)] transition-colors hover:bg-[color-mix(in_srgb,var(--md-sys-color-error)_12%,transparent)] hover:text-[var(--md-sys-color-error)] disabled:opacity-50"
        >
          <X size={12} />
        </button>
      ) : (
        <span
          title={lockTooltip}
          className="inline-flex h-5 w-5 items-center justify-center text-[var(--md-sys-color-on-surface-variant)] opacity-55"
        >
          <Lock size={11} />
        </span>
      )}
    </div>
  );
}

interface PreviewEntryListProps {
  autoArgs: HostLaunchArgItem[];
  displayEnv: HostLaunchEnvItem[];
  proxyStatusNote: string | null;
  disabled: boolean;
  onToggleExclusion: (itemId: string, exclude: boolean) => void;
}

function PreviewEntryList({
  autoArgs,
  displayEnv,
  proxyStatusNote,
  disabled,
  onToggleExclusion,
}: PreviewEntryListProps) {
  const { s } = useTranslation();

  return (
    <div className="space-y-2 text-[11px]">
      {autoArgs.length > 0 && (
        <div className="space-y-1">
          <div className="font-semibold text-[var(--md-sys-color-on-surface-variant)]">
            {s.settingsHostLaunchPreviewArgsLabel}
          </div>
          <div
            className="divide-y rounded-lg border"
            style={{
              backgroundColor: 'var(--md-sys-color-surface)',
              borderColor: 'color-mix(in srgb, var(--md-sys-color-outline-variant) 55%, transparent)',
            }}
          >
            {autoArgs.map((item) => (
              <div
                key={item.id || item.arg}
                className="flex items-center justify-between gap-2 px-2.5 py-1.5"
                style={{
                  borderColor: 'color-mix(in srgb, var(--md-sys-color-outline-variant) 40%, transparent)',
                }}
              >
                <span
                  className={`min-w-0 flex-1 truncate font-mono text-[11px] select-all ${
                    item.excluded
                      ? 'text-[var(--md-sys-color-on-surface-variant)] line-through opacity-60'
                      : 'text-[var(--md-sys-color-on-surface)]'
                  }`}
                >
                  {item.arg}
                </span>
                <InjectionActionControl
                  itemId={item.id}
                  removable={item.removable}
                  excluded={item.excluded}
                  lockTooltip=""
                  sourceLabel={s.settingsHostLaunchPreviewSourceHud}
                  disabled={disabled}
                  onToggleExclusion={onToggleExclusion}
                />
              </div>
            ))}
          </div>
        </div>
      )}

      <div className="space-y-1">
        <div className="font-semibold text-[var(--md-sys-color-on-surface-variant)]">
          {s.settingsHostLaunchPreviewEnvLabel}
        </div>
        {displayEnv.length > 0 ? (
          <div
            className="divide-y rounded-lg border"
            style={{
              backgroundColor: 'var(--md-sys-color-surface)',
              borderColor: 'color-mix(in srgb, var(--md-sys-color-outline-variant) 55%, transparent)',
            }}
          >
            {displayEnv.map((item) => (
              <PreviewEnvRow
                key={item.id || item.key}
                item={item}
                disabled={disabled}
                onToggleExclusion={onToggleExclusion}
              />
            ))}
          </div>
        ) : (
          <p className="text-[11px] text-[var(--md-sys-color-on-surface-variant)]">
            {s.settingsHostLaunchPreviewEmpty}
          </p>
        )}
      </div>

      {proxyStatusNote && (
        <p className="leading-snug text-[var(--md-sys-color-on-surface-variant)]">{proxyStatusNote}</p>
      )}
    </div>
  );
}

function PreviewEnvRow({
  item,
  disabled,
  onToggleExclusion,
}: {
  item: HostLaunchEnvItem;
  disabled: boolean;
  onToggleExclusion: (itemId: string, exclude: boolean) => void;
}) {
  const { s } = useTranslation();
  const isGateway = item.source === 'gateway';
  const lockTooltip = isGateway
    ? s.settingsHostLaunchPreviewLockedGateway
    : s.settingsHostLaunchPreviewLockedNoProxy;

  return (
    <div
      className="flex items-center justify-between gap-2 px-2.5 py-1.5"
      style={{
        borderColor: 'color-mix(in srgb, var(--md-sys-color-outline-variant) 40%, transparent)',
      }}
    >
      <div
        className={`min-w-0 flex-1 truncate font-mono text-[11px] ${
          item.excluded ? 'line-through opacity-55' : ''
        }`}
        title={`${item.key}=${item.value}`}
      >
        <span className="font-semibold text-[var(--studio-text-accent)]">{item.key}</span>
        <span className="text-[var(--md-sys-color-on-surface-variant)]">=</span>
        <span className="select-all text-[var(--md-sys-color-on-surface)]">{item.value}</span>
      </div>
      <InjectionActionControl
        itemId={item.id}
        removable={item.removable}
        excluded={item.excluded}
        lockTooltip={lockTooltip}
        sourceLabel={
          isGateway ? s.settingsHostLaunchPreviewSourceGateway : s.settingsHostLaunchPreviewSourceProxy
        }
        disabled={disabled}
        onToggleExclusion={onToggleExclusion}
      />
    </div>
  );
}
