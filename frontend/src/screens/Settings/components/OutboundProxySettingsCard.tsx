import React, { useState } from 'react';
import { clsx } from 'clsx';
import { shallow } from 'zustand/shallow';
import type { OutboundProxyInspection, OutboundProxyTestResult } from '../../../types/ipc';
import { useTranslation } from '../../../i18n';
import { StudioSegmented } from '../../../components/ui/StudioSegmented';
import {
  validateManualProxy,
  type OutboundProxyDraft,
  type OutboundProxyMode,
  type OutboundProxyProtocol,
} from '../lib/outboundProxy';
import { OutboundProxyStatusBar } from './OutboundProxyStatusBar';

const inputBase =
  'h-[30px] rounded-md border bg-[color-mix(in_srgb,var(--md-sys-color-surface-variant)_45%,transparent)] px-2 text-xs font-medium text-[var(--md-sys-color-on-surface)] outline-none transition-colors';

/**
 * 手动代理紧凑表单。
 *
 * 结构：`[HTTP|SOCKS5]  host : port  [保存]`，整条包裹在
 * `surfaceVariant` 28% 底 + `outlineVariant` 60% 边框 + 圆角 12px 的容器内；
 * 保存按钮在无改动或校验失败时禁用。
 */
const CompactManualProxyForm: React.FC<{
  draft: OutboundProxyDraft;
  hasChanges: boolean;
  onProtocolChange: (protocol: OutboundProxyProtocol) => void;
  onHostChange: (host: string) => void;
  onPortChange: (port: number) => void;
  onAuthChange: (auth: { username: string; password: string }) => void;
  onApply: () => void;
}> = ({ draft, hasChanges, onProtocolChange, onHostChange, onPortChange, onAuthChange, onApply }) => {
  const { s } = useTranslation();

  const { hostError, portError, invalid } = validateManualProxy(draft);
  const canSave = hasChanges && !invalid;
  const applyOnEnter = (e: React.KeyboardEvent<HTMLInputElement>) => {
    if (e.key === 'Enter' && canSave) onApply();
  };

  return (
    <div className="flex w-full flex-col gap-2">
      <div
        className={clsx(
          'flex w-full flex-wrap items-center gap-2 rounded-xl border px-4 py-2',
          'border-[color-mix(in_srgb,var(--md-sys-color-outline-variant)_60%,transparent)]',
          'bg-[color-mix(in_srgb,var(--md-sys-color-surface-variant)_28%,transparent)]'
        )}
      >
        {/* 协议切换胶囊 (HTTP / SOCKS5) */}
        <StudioSegmented<OutboundProxyProtocol>
          size="xs"
          value={draft.protocol}
          onChange={onProtocolChange}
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
          onKeyDown={applyOnEnter}
          className={clsx(inputBase, 'min-w-[120px] flex-1')}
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
          onKeyDown={applyOnEnter}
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
          disabled={!canSave}
          className="h-[30px] shrink-0 cursor-pointer rounded-md bg-[var(--md-sys-color-primary)] px-3 text-[11px] font-semibold text-[var(--md-sys-color-on-primary)] transition-opacity disabled:cursor-not-allowed disabled:opacity-40"
        >
          {s.commonSave}
        </button>
      </div>

      <ProxyAuthentication draft={draft} onAuthChange={onAuthChange} />
    </div>
  );
};

function ProxyAuthentication({ draft, onAuthChange }: Pick<
  React.ComponentProps<typeof CompactManualProxyForm>, 'draft' | 'onAuthChange'
>) {
  const { t } = useTranslation();
  return (
    <div className="flex w-full flex-wrap items-center gap-2 rounded-xl border border-[color-mix(in_srgb,var(--md-sys-color-outline-variant)_60%,transparent)] bg-[color-mix(in_srgb,var(--md-sys-color-surface-variant)_28%,transparent)] px-4 py-2">
      <span className="shrink-0 text-[11px] font-semibold text-[var(--md-sys-color-on-surface-variant)]">
        {t('settingsOutboundAuthTitle')}
      </span>
      <input
        type="text"
        value={draft.username ?? ''}
        placeholder={t('settingsOutboundAuthUsername')}
        autoComplete="off"
        onChange={(e) => onAuthChange({ username: e.target.value, password: draft.password ?? '' })}
        className={clsx(inputBase, 'min-w-[110px] flex-1')}
      />
      <input
        type="password"
        value={draft.password ?? ''}
        placeholder={t('settingsOutboundAuthPassword')}
        autoComplete="new-password"
        onChange={(e) => onAuthChange({ username: draft.username ?? '', password: e.target.value })}
        className={clsx(inputBase, 'min-w-[110px] flex-1 font-mono')}
      />
    </div>
  );
}

function OutboundProxyCardFrame({
  title,
  icon,
  children,
}: {
  title: React.ReactNode;
  icon: React.ReactNode;
  children: React.ReactNode;
}) {
  return (
    <section className="w-full rounded-2xl border border-[var(--md-sys-color-outline-variant)] bg-[var(--md-sys-color-surface)]">
      <div className="flex flex-col gap-1 px-5 py-4">
        <div className="flex items-center gap-2">
          <span className="shrink-0" style={{ color: 'var(--md-sys-color-primary)' }}>
            {icon}
          </span>
          <span className="text-[14px] font-semibold text-[var(--studio-text-primary)]">{title}</span>
        </div>
        <div
          className="my-2 h-px w-full"
          style={{
            backgroundColor: 'color-mix(in srgb, var(--md-sys-color-outline-variant) 55%, transparent)',
          }}
        />
        {children}
      </div>
    </section>
  );
}

/**
 * 出站代理设置卡片。
 *
 * 行为契约：
 * - 模式切换时先清空上一次测试结果；
 * - 切到 MANUAL 且当前仍是默认值时，用 AUTO 探测结果预填 host/port；
 * - SYSTEM / MANUAL 模式下才展示「直连回退」开关；
 * - SYSTEM 模式且未探测到系统代理且未开启回退时，显示错误提示。
 */
export const OutboundProxySettingsCard: React.FC<{
  savedConfig: OutboundProxyDraft;
  inspection: OutboundProxyInspection | null;
  isTesting: boolean;
  testResult: OutboundProxyTestResult | null;
  onSave: (draft: OutboundProxyDraft) => void;
  onClearTestResult: () => void;
  onTest: (draft: OutboundProxyDraft) => void;
  title: React.ReactNode;
  icon: React.ReactNode;
  footer?: React.ReactNode;
  /** 嵌入 SettingsGroup 容器时省略外框与重复标题头。 */
  embedded?: boolean;
}> = ({
  savedConfig,
  inspection,
  isTesting,
  testResult,
  onSave,
  onClearTestResult,
  onTest,
  title,
  icon,
  footer,
  embedded = false,
}) => {
  const { s } = useTranslation();
  const {
    draft, handleSelectMode, showFallbackSwitch, updateDraftAndSave,
    hasChanges, updateDraftOnly, systemUnavailable
  } = useOutboundDraft({ savedConfig, inspection, onClearTestResult, onSave });

  const body = (
    <div className="flex flex-col gap-2">
      <div className="flex flex-col gap-1">
        <StudioSegmented<OutboundProxyMode>
          size="sm"
          value={draft.mode}
          onChange={handleSelectMode}
          className="w-fit flex-wrap"
          options={[
            { value: 'auto', label: s.settingsOutboundAuto, badge: s.settingsOutboundRecommended },
            { value: 'direct', label: s.settingsOutboundDirect },
            { value: 'system', label: s.settingsOutboundSystem },
            { value: 'manual', label: s.settingsOutboundManual },
          ]}
        />
      </div>

      {/* 直连回退开关（仅在系统代理或手动代理模式下显示） */}
      {showFallbackSwitch && (
        <DirectFallbackSetting draft={draft} updateDraftAndSave={updateDraftAndSave} />
      )}

      {/* 手动代理配置输入行（仅在手动代理模式下平滑展开） */}
      {draft.mode === 'manual' && (
        <div className="studio-card-enter flex flex-col py-1">
          <CompactManualProxyForm
            draft={draft}
            hasChanges={hasChanges}
            onProtocolChange={(protocol) => {
              const updated = { ...draft, protocol };
              if (savedConfig.mode === 'manual') updateDraftAndSave(updated);
              else updateDraftOnly(updated);
            }}
            onHostChange={(host) => updateDraftOnly({ ...draft, host })}
            onPortChange={(port) => updateDraftOnly({ ...draft, port })}
            onAuthChange={(auth) => updateDraftOnly({ ...draft, ...auth })}
            onApply={() => updateDraftAndSave(draft)}
          />
        </div>
      )}

      {systemUnavailable && (
        <p className="py-0.5 text-[12px] leading-snug text-[var(--md-sys-color-error)]">
          {s.settingsOutboundSystemUnavailable}
        </p>
      )}

      {/* 底部一体化状态与连通性测试条 */}
      <OutboundProxyStatusBar
        draft={draft}
        inspection={inspection}
        testResult={testResult}
        isTesting={isTesting}
        onTest={() => onTest(draft)}
      />

      {footer}
    </div>
  );

  return embedded ? body : <OutboundProxyCardFrame title={title} icon={icon}>{body}</OutboundProxyCardFrame>;
};

interface DirectFallbackSettingProps {
  draft: OutboundProxyDraft;
  updateDraftAndSave: (updated: OutboundProxyDraft) => void;
}

function DirectFallbackSetting({ draft, updateDraftAndSave }: DirectFallbackSettingProps) {
  const { s } = useTranslation();

  return (
    <div className="studio-card-enter flex flex-col">
      <div
        className="my-1 h-px w-full"
        style={{
          backgroundColor: 'color-mix(in srgb, var(--md-sys-color-outline-variant) 70%, transparent)',
        }}
      />
      <div className="flex flex-wrap items-center justify-between gap-x-4 gap-y-2 py-0.5">
        <div className="flex min-w-[180px] flex-1 flex-col gap-0.5">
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
              : 'bg-[var(--md-sys-color-surface-container-highest)]'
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
  );
}

interface UseOutboundDraftProps {
  savedConfig: OutboundProxyDraft;
  inspection: OutboundProxyInspection | null;
  onClearTestResult: () => void;
  onSave: (draft: OutboundProxyDraft) => void;
}

function useOutboundDraft({
  savedConfig,
  inspection,
  onClearTestResult,
  onSave,
}: UseOutboundDraftProps) {
  const [draft, setDraft] = useState<OutboundProxyDraft>(savedConfig);

  // 外部保存后同步草稿
  React.useEffect(() => {
    setDraft(savedConfig);
  }, [savedConfig]);

  const systemUnavailable = draft.mode === 'system' && !inspection?.system_proxies.length && !draft.fallbackToDirect;

  const updateDraftOnly = (updated: OutboundProxyDraft) => {
    setDraft(updated);
    onClearTestResult();
  };

  const updateDraftAndSave = (updated: OutboundProxyDraft) => {
    updateDraftOnly(updated);
    if (!validateManualProxy(updated).invalid) onSave(updated);
  };

  const handleInspectForManual = () => {
    const isPristine = draft.host === '' && draft.port === 0;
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
      // 切到手动模式时复用最近的检测结果预填地址。
      handleInspectForManual();
    } else {
      updateDraftAndSave({ ...draft, mode: newMode });
    }
  };

  const showFallbackSwitch = draft.mode === 'system' || draft.mode === 'manual';
  const hasChanges = !shallow(draft, savedConfig);

  return {
    draft, handleSelectMode, showFallbackSwitch, updateDraftAndSave, hasChanges,
    updateDraftOnly, systemUnavailable
  };
}
