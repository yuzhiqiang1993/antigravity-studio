import React, { useState } from 'react';
import { clsx } from 'clsx';
import type { AppConfig } from '../../../types';
import type { OutboundProxyInspection } from '../../../mygo';
import { useTranslation } from '../../../i18n';
import { StudioPillGroup } from '../components/StudioPillGroup';
import { Check, Loader2, ArrowRight } from 'lucide-react';

/** 出站代理连接方式（1:1 对齐 CMP `OutboundProxyMode`）。 */
export type OutboundProxyMode = 'auto' | 'direct' | 'system' | 'manual';

/** 出站代理协议（1:1 对齐 CMP `OutboundProxyProtocol`）。 */
export type OutboundProxyProtocol = 'http' | 'socks5';

/** 出站代理配置（1:1 对齐 CMP `OutboundProxyConfig`）。 */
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
}

export const DEFAULT_OUTBOUND_PROXY: OutboundProxyDraft = {
  mode: 'auto',
  protocol: 'http',
  host: '',
  port: 0,
  fallbackToDirect: true,
};

/** 从 AppConfig 读取出站代理草稿（对齐 CMP `config.outboundProxy`）。 */
export function readOutboundProxy(config: AppConfig | null): OutboundProxyDraft {
  const raw = (config as unknown as { outbound_proxy?: Record<string, unknown> } | null)?.outbound_proxy;
  if (!raw) return DEFAULT_OUTBOUND_PROXY;
  const auth = raw.auth as { username?: string; password?: string } | undefined;
  return {
    mode: ((raw.mode as OutboundProxyMode) ?? 'auto'),
    protocol: ((raw.protocol as OutboundProxyProtocol) ?? 'http'),
    host: String(raw.host ?? ''),
    port: Number(raw.port ?? 0),
    fallbackToDirect: raw.fallback_to_direct !== false,
    username: auth?.username ?? '',
    password: auth?.password ?? '',
  };
}

/** 写回 AppConfig（保持其余字段不变，对齐 CMP `settingsViewModel.saveOutboundProxy`）。 */
export function writeOutboundProxy(config: AppConfig, draft: OutboundProxyDraft): AppConfig {
  // 任一凭据为空时不写 auth，避免把空用户名下发给上游。
  const username = (draft.username ?? '').trim();
  const auth = username ? { username, password: draft.password ?? '' } : undefined;
  return {
    ...config,
    outbound_proxy: {
      mode: draft.mode,
      protocol: draft.protocol,
      host: draft.host,
      port: draft.port,
      fallback_to_direct: draft.fallbackToDirect,
      ...(auth ? { auth } : {}),
    },
  } as unknown as AppConfig;
}

/** 端点格式化（1:1 对齐 CMP `NetworkProxyEndpointExt.kt::format()`）。 */
export const formatEndpoint = (protocol: OutboundProxyProtocol, address: string): string =>
  `${protocol === 'http' ? 'HTTP' : 'SOCKS5'} ${address}`;

/**
 * 出站代理模式胶囊组（1:1 对齐 CMP `OutboundProxyModePillGroup`）。
 *
 * AUTO 带「推荐」角标，与 CMP `StudioPillOption(..., s.settingsOutboundRecommended)` 一致。
 */
export const OutboundProxyModePillGroup: React.FC<{
  selectedMode: OutboundProxyMode;
  onSelectMode: (mode: OutboundProxyMode) => void;
}> = ({ selectedMode, onSelectMode }) => {
  const { s } = useTranslation();
  return (
    <StudioPillGroup<OutboundProxyMode>
      selectedValue={selectedMode}
      onSelect={onSelectMode}
      options={[
        { value: 'auto', label: s.settingsOutboundAuto, badge: s.settingsOutboundRecommended },
        { value: 'direct', label: s.settingsOutboundDirect },
        { value: 'system', label: s.settingsOutboundSystem },
        { value: 'manual', label: s.settingsOutboundManual },
      ]}
    />
  );
};

/** 模式说明（1:1 对齐 CMP `OutboundProxySettingsCard` 的 `modeDescription` 分支）。 */
export function modeDescription(mode: OutboundProxyMode, s: ReturnType<typeof useTranslation>['s']): string {
  switch (mode) {
    case 'auto':
      return s.settingsOutboundAutoDescription;
    case 'direct':
      return s.settingsOutboundDirectDescription;
    case 'system':
      return s.settingsOutboundSystemDescription;
    case 'manual':
      return s.settingsOutboundManualDescription;
  }
}

/**
 * 手动代理紧凑表单（1:1 对齐 CMP `CompactManualProxyForm`）。
 *
 * 结构：`[HTTP|SOCKS5]  host : port  [保存]`，整条包裹在
 * `surfaceVariant` 28% 底 + `outlineVariant` 60% 边框 + 圆角 12px 的容器内；
 * 保存按钮在无改动或校验失败时禁用（CMP `enabled = !hostError && !portError && hasChanges`）。
 */
export const CompactManualProxyForm: React.FC<{
  draft: OutboundProxyDraft;
  hasChanges: boolean;
  onProtocolChange: (protocol: OutboundProxyProtocol) => void;
  onHostChange: (host: string) => void;
  onPortChange: (port: number) => void;
  onAuthChange: (auth: { username: string; password: string }) => void;
  onApply: () => void;
}> = ({ draft, hasChanges, onProtocolChange, onHostChange, onPortChange, onAuthChange, onApply }) => {
  const { t, s } = useTranslation();

  const hostError = draft.host.trim() === '' || draft.host.includes('://') || draft.host.includes('/');
  const portError = draft.port < 1 || draft.port > 65535;

  const inputBase =
    'h-[30px] rounded-md border bg-[color-mix(in_srgb,var(--md-sys-color-surface-variant)_45%,transparent)] px-2 text-xs font-medium text-[var(--md-sys-color-on-surface)] outline-none transition-colors';

  return (
    <div className="flex w-full flex-col gap-2">
      <div
        className={clsx(
          'flex w-full items-center gap-2 rounded-xl border px-4 py-2',
          'border-[color-mix(in_srgb,var(--md-sys-color-outline-variant)_60%,transparent)]',
          'bg-[color-mix(in_srgb,var(--md-sys-color-surface-variant)_28%,transparent)]'
        )}
      >
        {/* 协议切换胶囊 (HTTP / SOCKS5) */}
        <StudioPillGroup<OutboundProxyProtocol>
          selectedValue={draft.protocol}
          onSelect={onProtocolChange}
          itemPaddingX={8}
          fontSize={11}
          options={[
            { value: 'http', label: 'HTTP' },
            { value: 'socks5', label: 'SOCKS5' },
          ]}
        />

        {/* 主机输入框 */}
        <input
          type="text"
          value={draft.host}
          placeholder={s.settingsOutboundHost}
          onChange={(e) => onHostChange(e.target.value)}
          onKeyDown={(e) => {
            if (e.key === 'Enter' && !hostError && !portError) onApply();
          }}
          className={clsx(inputBase, 'min-w-0 flex-1')}
          style={{
            borderColor: hostError
              ? 'var(--md-sys-color-error)'
              : 'color-mix(in srgb, var(--md-sys-color-outline) 35%, transparent)',
          }}
        />

        <span className="text-xs font-bold text-[var(--md-sys-color-on-surface-variant)]">:</span>

        {/* 端口输入框 */}
        <input
          type="text"
          inputMode="numeric"
          value={draft.port > 0 ? String(draft.port) : ''}
          placeholder={s.settingsOutboundPort}
          onChange={(e) => {
            const digits = e.target.value.replace(/\D/g, '');
            onPortChange(digits === '' ? 0 : Number(digits));
          }}
          onKeyDown={(e) => {
            if (e.key === 'Enter' && !hostError && !portError) onApply();
          }}
          className={clsx(inputBase, 'w-[76px] text-center font-mono')}
          style={{
            borderColor: portError
              ? 'var(--md-sys-color-error)'
              : 'color-mix(in srgb, var(--md-sys-color-outline) 35%, transparent)',
          }}
        />

        <button
          type="button"
          onClick={onApply}
          disabled={hostError || portError || !hasChanges}
          className="h-[30px] shrink-0 cursor-pointer rounded-md bg-[var(--md-sys-color-primary)] px-3 text-[11px] font-semibold text-[var(--md-sys-color-on-primary)] transition-opacity disabled:cursor-not-allowed disabled:opacity-40"
        >
          {s.commonSave}
        </button>
      </div>

      {/* 代理认证（可选）：留空表示该代理无需鉴权 */}
      <div className="flex w-full items-center gap-2 rounded-xl border border-[color-mix(in_srgb,var(--md-sys-color-outline-variant)_60%,transparent)] bg-[color-mix(in_srgb,var(--md-sys-color-surface-variant)_28%,transparent)] px-4 py-2">
        <span className="shrink-0 text-[11px] font-semibold text-[var(--md-sys-color-on-surface-variant)]">
          {t('settingsOutboundAuthTitle' as never) || '代理认证（可选）'}
        </span>
        <input
          type="text"
          value={draft.username ?? ''}
          placeholder={t('settingsOutboundAuthUsername' as never) || '用户名'}
          autoComplete="off"
          onChange={(e) => onAuthChange({ username: e.target.value, password: draft.password ?? '' })}
          className={clsx(inputBase, 'min-w-0 flex-1')}
        />
        <input
          type="password"
          value={draft.password ?? ''}
          placeholder={t('settingsOutboundAuthPassword' as never) || '密码'}
          autoComplete="new-password"
          onChange={(e) => onAuthChange({ username: draft.username ?? '', password: e.target.value })}
          className={clsx(inputBase, 'min-w-0 flex-1 font-mono')}
        />
      </div>
    </div>
  );
};

/**
 * 出站代理状态与连通性测试条（1:1 对齐 CMP `OutboundProxyStatusBar`）。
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
  const { t, s } = useTranslation();

  const isFallback = testResult?.fell_back_to_direct === true;
  const isWarning = !isFallback && testResult?.success === true && Boolean(testResult?.warning);
  const isSuccess = !isFallback && !isWarning && testResult?.success === true;
  const isFailed = !isFallback && !isWarning && testResult?.success === false;

  const dotColor = isTesting
    ? 'var(--md-sys-color-primary)'
    : isSuccess
      ? 'var(--studio-status-success, #047857)'
      : isFallback || isWarning
        ? 'var(--studio-status-warning, #92400E)'
        : isFailed
          ? 'var(--studio-status-error, #B91C1C)'
          : 'color-mix(in srgb, var(--md-sys-color-outline) 60%, transparent)';

  const containerBg = isSuccess
    ? 'color-mix(in srgb, var(--studio-status-success-container, #DCFCE7) 22%, transparent)'
    : isFallback || isWarning
      ? 'color-mix(in srgb, var(--studio-status-warning-container, #FEF3C7) 22%, transparent)'
      : isFailed
        ? 'color-mix(in srgb, var(--studio-status-error-container, #FEE2E2) 22%, transparent)'
        : 'color-mix(in srgb, var(--md-sys-color-surface-variant) 32%, transparent)';

  const borderColor = isSuccess
    ? 'color-mix(in srgb, var(--studio-status-success, #047857) 35%, transparent)'
    : isFallback || isWarning
      ? 'color-mix(in srgb, var(--studio-status-warning, #92400E) 35%, transparent)'
      : isFailed
        ? 'color-mix(in srgb, var(--studio-status-error, #B91C1C) 35%, transparent)'
        : 'color-mix(in srgb, var(--md-sys-color-outline-variant) 55%, transparent)';

  const textColor = isSuccess
    ? 'var(--studio-status-on-success-container, #064E3B)'
    : isFallback || isWarning
      ? 'var(--studio-status-on-warning-container, #78350F)'
      : isFailed
        ? 'var(--studio-status-on-error-container, #7F1D1D)'
        : 'var(--md-sys-color-on-surface-variant)';

  /** 未测试时的默认说明（1:1 对齐 CMP 的 `defaultModeDescription` 分支）。 */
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

  const endpointLabel =
    testResult?.endpoint_label ??
    (testResult?.direct
      ? s.settingsOutboundDirectRoute
      : formatEndpoint(draft.protocol, `${draft.host}:${draft.port}`));

  const displayText = isTesting
    ? s.settingsOutboundTesting
    : isFallback
      ? s.settingsOutboundTestFallback
      : isWarning
        ? `${s.settingsOutboundTestWarningPrefix}${testResult?.warning ?? ''}`
        : isSuccess
          ? `${t('settingsOutboundTestSuccess', {
              endpoint: endpointLabel,
              latencyMs: String(testResult?.latency_ms ?? 0),
            })}${testResult?.session_verified ? s.settingsOutboundTestSessionVerified : ''}`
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

/**
 * 出站代理设置卡片（1:1 对齐 CMP `OutboundProxySettingsCard`）。
 *
 * 行为契约：
 * - 模式切换时先清空上一次测试结果（CMP `onClearTestResult()`）；
 * - 切到 MANUAL 且当前仍是默认值时，用 AUTO 探测结果预填 host/port；
 * - SYSTEM / MANUAL 模式下才展示「直连回退」开关（CMP `AnimatedVisibility`）；
 * - SYSTEM 模式且未探测到系统代理且未开启回退时，显示错误提示。
 */
export const OutboundProxySettingsCard: React.FC<{
  savedConfig: OutboundProxyDraft;
  inspection: OutboundProxyInspection | null;
  environmentProxyLabel?: string;
  isTesting: boolean;
  testResult: OutboundProxyTestResult | null;
  onSave: (draft: OutboundProxyDraft) => void;
  onClearTestResult: () => void;
  onTest: (draft: OutboundProxyDraft) => void;
  title: React.ReactNode;
  icon: React.ReactNode;
  children?: React.ReactNode;
}> = ({
  savedConfig,
  inspection,
  environmentProxyLabel,
  isTesting,
  testResult,
  onSave,
  onClearTestResult,
  onTest,
  title,
  icon,
  children,
}) => {
  const { s } = useTranslation();
  const [draft, setDraft] = useState<OutboundProxyDraft>(savedConfig);

  // 外部保存后同步草稿（CMP `remember(savedConfig) { mutableStateOf(savedConfig) }`）
  React.useEffect(() => {
    setDraft(savedConfig);
  }, [savedConfig]);

  const hostError = draft.mode === 'manual' && (draft.host.trim() === '' || draft.host.includes('://'));
  const portError = draft.mode === 'manual' && (draft.port < 1 || draft.port > 65535);
  const systemUnavailable = draft.mode === 'system' && !inspection?.system_proxies.length && !draft.fallbackToDirect;

  const updateDraftAndSave = (updated: OutboundProxyDraft) => {
    setDraft(updated);
    onClearTestResult();
    onSave(updated);
  };

  const updateDraftOnly = (updated: OutboundProxyDraft) => {
    setDraft(updated);
    onClearTestResult();
  };

  const handleInspectForManual = () => {
    const defaults = DEFAULT_OUTBOUND_PROXY;
    const isPristine = draft.host === defaults.host && draft.port === defaults.port;
    const detected = inspection?.system_proxies[0] ?? inspection?.environment_proxy;
    updateDraftOnly({
      ...draft,
      mode: 'manual',
      ...(isPristine && detected
        ? {
            protocol: detected.protocol as OutboundProxyProtocol,
            host: detected.host,
            port: detected.port,
          }
        : {}),
    });
  };

  const handleSelectMode = (newMode: OutboundProxyMode) => {
    if (newMode === 'manual') {
      // 切到 MANUAL 前用默认 AUTO 配置做一次探测，提取实际代理地址预填
      handleInspectForManual();
    } else {
      updateDraftAndSave({ ...draft, mode: newMode });
    }
  };

  const showFallbackSwitch = draft.mode === 'system' || draft.mode === 'manual';
  const hasChanges = JSON.stringify(draft) !== JSON.stringify(savedConfig);

  return (
    <section className="w-full rounded-2xl border border-[var(--md-sys-color-outline-variant)] bg-[var(--md-sys-color-surface)] shadow-xs">
      <div className="flex flex-col gap-1 px-5 py-4">
        <div className="flex items-center gap-2">
          <span className="shrink-0" style={{ color: 'var(--md-sys-color-primary, #0284C7)' }}>
            {icon}
          </span>
          <span className="text-sm font-semibold text-[var(--md-sys-color-on-surface)]">{title}</span>
        </div>
        <div className="h-0.5" />
        <div
          className="h-px w-full"
          style={{
            backgroundColor: 'color-mix(in srgb, var(--md-sys-color-outline-variant) 70%, transparent)',
          }}
        />
        <div className="flex flex-col gap-1 pt-1">
          {children ?? (
            <OutboundProxyModePillGroup
              selectedMode={draft.mode}
              onSelectMode={handleSelectMode}
            />
          )}
        </div>

        {/* 直连回退开关（仅在系统代理或手动代理模式下显示） */}
        {showFallbackSwitch && (
          <div className="studio-card-enter flex flex-col">
            <div
              className="my-1 h-px w-full"
              style={{
                backgroundColor: 'color-mix(in srgb, var(--md-sys-color-outline-variant) 70%, transparent)',
              }}
            />
            <div className="flex items-center justify-between gap-4 py-0.5">
              <div className="flex min-w-[220px] flex-1 flex-col gap-0.5">
                <span className="text-[13px] font-semibold text-[var(--md-sys-color-on-surface)]">
                  {s.settingsOutboundFallback}
                </span>
                <span className="text-[11px] leading-snug text-[var(--md-sys-color-on-surface-variant)]">
                  {s.settingsOutboundFallbackDescription}
                </span>
              </div>
              <button
                type="button"
                role="switch"
                aria-checked={draft.fallbackToDirect}
                onClick={() => updateDraftAndSave({ ...draft, fallbackToDirect: !draft.fallbackToDirect })}
                className={clsx(
                  'relative inline-flex h-6 w-11 shrink-0 cursor-pointer items-center rounded-full transition-colors duration-200',
                  draft.fallbackToDirect
                    ? 'bg-[var(--md-sys-color-primary)]'
                    : 'bg-slate-300 dark:bg-slate-700'
                )}
              >
                <span
                  className={clsx(
                    'pointer-events-none inline-block h-5 w-5 transform rounded-full bg-white shadow-sm transition duration-200',
                    draft.fallbackToDirect ? 'translate-x-5' : 'translate-x-0.5'
                  )}
                />
              </button>
            </div>
          </div>
        )}

        {/* 手动代理配置输入行（仅在手动代理模式下平滑展开） */}
        {draft.mode === 'manual' && (
          <div className="studio-card-enter flex flex-col py-1">
            <CompactManualProxyForm
              draft={draft}
              hasChanges={hasChanges}
              onProtocolChange={(protocol) => {
                const updated = { ...draft, protocol };
                if (!hostError && !portError && savedConfig.mode === 'manual') {
                  updateDraftAndSave(updated);
                } else {
                  updateDraftOnly(updated);
                }
              }}
              onHostChange={(host) => updateDraftOnly({ ...draft, host })}
              onPortChange={(port) => updateDraftOnly({ ...draft, port })}
              onAuthChange={(auth) => updateDraftOnly({ ...draft, ...auth })}
              onApply={() => {
                if (!hostError && !portError) updateDraftAndSave(draft);
              }}
            />
          </div>
        )}

        {systemUnavailable && (
          <p className="py-0.5 text-[11px] leading-snug text-[var(--md-sys-color-error)]">
            {s.settingsOutboundSystemUnavailable}
          </p>
        )}

        <div className="h-1" />

        {/* 底部一体化状态与连通性测试条 */}
        <OutboundProxyStatusBar
          draft={draft}
          inspection={inspection}
          environmentProxyLabel={environmentProxyLabel}
          testResult={testResult}
          isTesting={isTesting}
          onTest={() => onTest(draft)}
        />
      </div>
    </section>
  );
};

/** 已保存提示（对齐 CMP `s.settingsOutboundProxySaved` 的 Snackbar 语义）。 */
export const OutboundProxySavedIcon: React.FC = () => <Check size={14} />;
