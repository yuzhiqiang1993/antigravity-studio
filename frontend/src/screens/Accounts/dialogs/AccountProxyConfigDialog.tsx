import React, { useState } from 'react';
import { Network, Globe, User, Lock, CheckCircle2, CircleAlert, RefreshCw, ChevronDown } from 'lucide-react';
import type { AccountInfo } from '../../../types';
import { StudioDialogScaffold } from '../../../components/StudioDialogScaffold';
import { StudioTooltip } from '../../../components/StudioTooltip';
import { StudioTextField } from '../../../components/StudioTextField';
import { StudioSegmented } from '../../../components/StudioSegmented';
import { StudioDropdownMenu, StudioDropdownMenuItem } from '../../../components/StudioMenu';
import { useTranslation } from '../../../i18n';
import { notify } from '../../../stores/useNotificationStore';
import { AccountProxyConfig } from '../../../domain/quota/types';

const PROTOCOLS: { value: 'http' | 'socks5'; label: string }[] = [
  { value: 'socks5', label: 'SOCKS5' },
  { value: 'http', label: 'HTTP' },
];

/**
 * 账号专属网络代理配置弹窗
 *
 * 分段选择「跟随全局」/「配置独立专属代理」；独立模式展开协议/主机/端口/用户名/密码与连通性测试。
 */
export interface AccountProxyTestResult {
  success: boolean;
  latencyMs: number;
  warning?: string | null;
  error?: string | null;
}

export interface AccountProxyConfigDialogProps {
  account: AccountInfo;
  onDismiss: () => void;
  onSave: (config: AccountProxyConfig | null) => void | Promise<void>;
  /** 连通性测试；返回 { success, latencyMs, warning, error }；未提供时按钮禁用并提示 */
  onTestProxy?: ((config: AccountProxyConfig) => Promise<AccountProxyTestResult>) | null;
}

export const AccountProxyConfigDialog: React.FC<AccountProxyConfigDialogProps> = (props) => {
  const { account, onDismiss } = props;

  const proxyDraftState = useProxyDraft(props);
  const { t, isCustomMode, setIsCustomMode, setTestResult, isPortValid, portText, isHostEmpty,
    isHostFormatInvalid, username, setUsername, password, setPassword } = proxyDraftState;

  return (
    <StudioDialogScaffold
      title={(account.profile?.email || '').trim() !== '' ? account.profile.email : account.id}
      subtitle={t('accountsProxyConfigDesc')}
      icon={<Network size={18} />}
      onDismiss={onDismiss}
      maxWidth={490}
      actions={
        <>
          <button
            type="button"
            onClick={onDismiss}
            className="h-8 cursor-pointer rounded-md border px-3 text-[12px] font-medium transition-colors hover:bg-black/5 dark:hover:bg-white/10"
            style={{
              borderColor:
                'color-mix(in srgb, var(--md-sys-color-outline-variant, #CBD5E1) 65%, transparent)',
              color: 'var(--md-sys-color-on-surface, #0F172A)',
            }}
          >
            {t('commonCancel')}
          </button>
          {renderProxySave(props, proxyDraftState)}
        </>
      }
    >
      <div className="flex w-full flex-col gap-3.5">
        {/* 1. 模式分段选择器 */}
        <StudioSegmented<boolean>
          options={[
            { value: false, label: t('accountsProxyInheritGlobal') },
            { value: true, label: t('accountsProxyCustomDedicated') },
          ]}
          value={isCustomMode}
          onChange={(value) => {
            setIsCustomMode(value);
            setTestResult(null);
          }}
          size="md"
          height={34}
          equalWidth
          className="w-full"
        />

        {/* 2. 跟随全局模式说明 */}
        {!isCustomMode && (
          renderSystemProxy(proxyDraftState)
        )}

        {/* 3. 独立专属代理配置 */}
        {isCustomMode && (
          <div
            className="flex w-full flex-col gap-2.5 rounded-xl border p-3.5"
            style={{
              backgroundColor:
                'color-mix(in srgb, var(--md-sys-color-surface-variant, #F1F5F9) 40%, transparent)',
              borderColor:
                'color-mix(in srgb, var(--md-sys-color-outline-variant, #CBD5E1) 55%, transparent)',
            }}
          >
            {/* 第一行：协议 + 主机 + 端口 */}
            {renderProxyAddress(proxyDraftState)}

            {!isPortValid && portText !== '' && (
              <span className="text-[11px]" style={{ color: 'var(--md-sys-color-error, #B91C1C)' }}>
                {t('accountsProxyPortInvalid')}
              </span>
            )}
            {isHostEmpty && (
              <span className="text-[11px]" style={{ color: 'var(--md-sys-color-error, #B91C1C)' }}>
                {t('accountsProxyHostRequired')}
              </span>
            )}
            {isHostFormatInvalid && (
              <span className="text-[11px]" style={{ color: 'var(--md-sys-color-error, #B91C1C)' }}>
                {t('accountsProxyHostInvalid')}
              </span>
            )}

            {/* 第二行：用户名 + 密码 */}
            <div className="flex w-full items-center gap-2">
              <StudioTextField
                value={username}
                onValueChange={(v) => {
                  setUsername(v);
                  setTestResult(null);
                }}
                placeholder={t('accountsProxyUsername')}
                leadingIcon={<User size={16} style={{ color: 'var(--studio-text-muted, #64748B)' }} />}
                className="flex-1"
              />
              <StudioTextField
                type="password"
                passwordToggle
                value={password}
                onValueChange={(v) => {
                  setPassword(v);
                  setTestResult(null);
                }}
                placeholder={t('accountsProxyPassword')}
                leadingIcon={<Lock size={16} style={{ color: 'var(--studio-text-muted, #64748B)' }} />}
                className="flex-1"
              />
            </div>

            {/* 第三行：连通性测试 */}
            {renderProxyTest(props, proxyDraftState)}
          </div>
        )}
      </div>
    </StudioDialogScaffold>
  );
};

function useProxyDraft(
  { account, onTestProxy }: AccountProxyConfigDialogProps
) {
  const { t } = useTranslation();
  const initial = account.proxy_config as AccountProxyConfig | null | undefined;

  const [isCustomMode, setIsCustomMode] = useState(initial?.enabled === true);
  const [protocol, setProtocol] = useState<'http' | 'socks5'>(
    (initial?.protocol as 'http' | 'socks5') || 'socks5'
  );
  const [host, setHost] = useState(initial?.host || '');
  const [portText, setPortText] = useState(
    initial?.port && initial.port > 0 ? String(initial.port) : '1080'
  );
  const [username, setUsername] = useState(initial?.username || '');
  const [password, setPassword] = useState(initial?.password || '');
  const [protocolMenuOpen, setProtocolMenuOpen] = useState(false);

  const [isTesting, setIsTesting] = useState(false);
  const [isSaving, setIsSaving] = useState(false);
  const [testResult, setTestResult] = useState<{ status: 'success' | 'warning' | 'error'; text: string } | null>(null);

  const portNumber = Number.parseInt(portText, 10);
  const isPortValid = Number.isFinite(portNumber) && portNumber >= 1 && portNumber <= 65535;
  const trimmedHost = host.trim();
  const isHostEmpty = trimmedHost === '';
  const isHostFormatInvalid = trimmedHost.includes('://') || trimmedHost.includes('/');
  const isHostValid = !isHostEmpty && !isHostFormatInvalid;
  const canSave = !isCustomMode || (isHostValid && isPortValid);

  const buildProxyPayload = (): AccountProxyConfig => {
    const trimmedUser = username.trim();
    return {
      enabled: true,
      protocol,
      host: trimmedHost,
      port: isPortValid ? portNumber : 1080,
      username: trimmedUser !== '' ? trimmedUser : undefined,
      password: trimmedUser !== '' && password !== '' ? password : undefined,
    };
  };

  const runTest = async () => {
    if (!onTestProxy || !isHostValid || !isPortValid) return;
    setIsTesting(true);
    setTestResult(null);
    try {
      const result = await onTestProxy(buildProxyPayload());
      if (result.success && !result.warning) {
        setTestResult({
          status: 'success',
          text: `${t('accountsProxyTestSuccess')} (${result.latencyMs}ms)`,
        });
      } else if (result.success && result.warning) {
        setTestResult({
          status: 'warning',
          text: `${result.warning} (${result.latencyMs}ms)`,
        });
      } else {
        setTestResult({
          status: 'error',
          text: t('accountsProxyTestFailed', { reason: result.error || t('commonUnknown') }),
        });
      }
    } catch (err) {
      setTestResult({
        status: 'error',
        text: t('accountsProxyTestFailed', {
          reason: err instanceof Error ? err.message : t('commonUnknown'),
        }),
      });
    } finally {
      setIsTesting(false);
    }
  };

  const protocolLabel =
    PROTOCOLS.find((p) => p.value === protocol)?.label || protocol.toUpperCase();
  return {
    t, canSave, isCustomMode, protocol, host, isPortValid, portNumber, username, password,
    setIsCustomMode, setTestResult, setProtocolMenuOpen, protocolLabel, protocolMenuOpen, setProtocol,
    setHost, portText, setPortText, isHostEmpty, isHostFormatInvalid, isHostValid, buildProxyPayload,
    setUsername, setPassword, isTesting, runTest, isSaving, setIsSaving, testResult
  };
}

function renderProxySave(
  { onSave }: AccountProxyConfigDialogProps,
  { canSave, isCustomMode, buildProxyPayload, isSaving, setIsSaving, t }: ReturnType<typeof useProxyDraft>
) {
  const canSubmit = canSave && !isSaving;
  return (
    <button
      type="button"
      disabled={!canSubmit}
      onClick={async () => {
        if (!canSubmit) return;
        setIsSaving(true);
        try {
          await onSave(isCustomMode ? buildProxyPayload() : null);
        } catch (err: unknown) {
          notify.error(`${t('commonError')}: ${err instanceof Error ? err.message : t('commonUnknown')}`);
        } finally {
          setIsSaving(false);
        }
      }}
      className={`h-8 rounded-md px-3.5 text-[12px] font-semibold transition-all ${canSubmit ? 'cursor-pointer active:scale-[0.98]' : 'cursor-not-allowed opacity-50'
        }`}
      style={{
        backgroundColor: 'var(--md-sys-color-primary, #0284C7)',
        color: 'var(--md-sys-color-on-primary, #FFFFFF)',
      }}
    >
      {t('commonSave')}
    </button>
  );
}

function renderSystemProxy(
  { t }: ReturnType<typeof useProxyDraft>
) {
  return (
    <div
      className="flex w-full items-center gap-3 rounded-xl border px-3.5 py-3"
      style={{
        backgroundColor:
          'color-mix(in srgb, var(--md-sys-color-surface-variant, #F1F5F9) 45%, transparent)',
        borderColor:
          'color-mix(in srgb, var(--md-sys-color-outline-variant, #CBD5E1) 55%, transparent)',
      }}
    >
      <span
        className="flex h-9 w-9 shrink-0 items-center justify-center rounded-full"
        style={{
          backgroundColor:
            'color-mix(in srgb, var(--md-sys-color-primary, #0284C7) 10%, transparent)',
        }}
      >
        <Globe size={20} style={{ color: 'var(--md-sys-color-primary, #0284C7)' }} />
      </span>
      <div className="flex min-w-0 flex-col gap-0.5">
        <span
          className="text-[14px] font-semibold"
          style={{ color: 'var(--md-sys-color-on-surface, #0F172A)' }}
        >
          {t('accountsProxyInheritGlobal')}
        </span>
        <span
          className="text-[12px]"
          style={{ color: 'var(--md-sys-color-on-surface-variant, #475569)' }}
        >
          {t('accountsProxyInheritGlobalDesc')}
        </span>
      </div>
    </div>
  );
}

function renderProxyAddress(
  { setProtocolMenuOpen, protocolLabel, protocolMenuOpen, protocol, setProtocol, setTestResult, host,
    setHost, isHostFormatInvalid, t, portText, setPortText, isPortValid }: ReturnType<typeof useProxyDraft>
) {
  return (
    <div className="flex w-full items-center gap-2">
      <div className="relative w-[112px] shrink-0">
        <button
          type="button"
          onClick={() => setProtocolMenuOpen(true)}
          className="flex h-9 w-full cursor-pointer items-center justify-between rounded-md border px-2.5 text-[12px] font-medium transition-colors"
          style={{
            backgroundColor:
              'color-mix(in srgb, var(--md-sys-color-surface-variant, #F1F5F9) 55%, transparent)',
            borderColor:
              'color-mix(in srgb, var(--md-sys-color-outline-variant, #CBD5E1) 65%, transparent)',
            color: 'var(--md-sys-color-on-surface, #0F172A)',
          }}
        >
          <span>{protocolLabel}</span>
          <ChevronDown size={14} style={{ color: 'var(--studio-text-muted, #64748B)' }} />
        </button>
        <StudioDropdownMenu
          open={protocolMenuOpen}
          onClose={() => setProtocolMenuOpen(false)}
          minWidth={112}
        >
          {PROTOCOLS.map((p) => (
            <StudioDropdownMenuItem
              key={p.value}
              text={p.label}
              isSelected={protocol === p.value}
              showCheckSlot
              onClick={() => {
                setProtocol(p.value);
                setProtocolMenuOpen(false);
                setTestResult(null);
              }}
            />
          ))}
        </StudioDropdownMenu>
      </div>

      <StudioTextField
        value={host}
        onValueChange={(v) => {
          setHost(v);
          setTestResult(null);
        }}
        placeholder={t('accountsProxyHost')}
        isError={isHostFormatInvalid}
        leadingIcon={<Network size={16} style={{ color: 'var(--studio-text-muted, #64748B)' }} />}
        className="flex-1"
      />

      <StudioTextField
        value={portText}
        onValueChange={(v) => {
          setPortText(v.replace(/\D/g, '').slice(0, 5));
          setTestResult(null);
        }}
        placeholder={t('accountsProxyPort')}
        isError={portText !== '' && !isPortValid}
        className="w-[88px] shrink-0"
      />
    </div>
  );
}

function renderProxyTest(
  { onTestProxy }: AccountProxyConfigDialogProps,
  { t, isTesting, isHostValid, isPortValid, runTest, testResult }: ReturnType<typeof useProxyDraft>
) {
  return (
    <div className="flex w-full items-center justify-between">
      <StudioTooltip
        text={onTestProxy ? t('accountsProxyTestBtn') : t('accountsProxyTestUnavailable')}
      >
        <button
          type="button"
          disabled={isTesting || !isHostValid || !isPortValid || !onTestProxy}
          onClick={runTest}
          className={`flex h-[30px] items-center gap-1.5 rounded-md border px-3 text-[12px] font-medium transition-colors ${isTesting || !isHostValid || !isPortValid || !onTestProxy
              ? 'cursor-not-allowed opacity-50'
              : 'cursor-pointer hover:bg-black/5 dark:hover:bg-white/10'
            }`}
          style={{
            borderColor:
              'color-mix(in srgb, var(--md-sys-color-outline-variant, #CBD5E1) 65%, transparent)',
            color: 'var(--md-sys-color-on-surface, #0F172A)',
          }}
        >
          <RefreshCw size={14} className={isTesting ? 'animate-spin' : undefined} />
          {isTesting ? t('accountsProxyTesting') : t('accountsProxyTestBtn')}
        </button>
      </StudioTooltip>

      {testResult && (
        <StudioTooltip text={testResult.text}>
          <span
            className="flex max-w-[240px] items-center gap-1 rounded border px-2 py-1 text-[12px] font-medium"
            style={{
              backgroundColor: testResult.status === 'success'
                ? 'color-mix(in srgb, var(--studio-status-success-container, #DCFCE7) 45%, transparent)'
                : testResult.status === 'warning'
                  ? 'color-mix(in srgb, var(--studio-status-warning-container, #FEF3C7) 55%, transparent)'
                  : 'color-mix(in srgb, var(--studio-status-error-container, #FEE2E2) 45%, transparent)',
              borderColor: testResult.status === 'success'
                ? 'color-mix(in srgb, var(--studio-status-success, #047857) 30%, transparent)'
                : testResult.status === 'warning'
                  ? 'color-mix(in srgb, var(--studio-status-warning, #B45309) 35%, transparent)'
                  : 'color-mix(in srgb, var(--studio-status-error, #B91C1C) 30%, transparent)',
              color: testResult.status === 'success'
                ? 'var(--studio-status-success, #047857)'
                : testResult.status === 'warning'
                  ? 'var(--studio-status-warning, #B45309)'
                  : 'var(--studio-status-error, #B91C1C)',
            }}
          >
            {testResult.status === 'success' ? <CheckCircle2 size={14} className="shrink-0" /> : <CircleAlert size={14} className="shrink-0" />}
            <span className="truncate">{testResult.text}</span>
          </span>
        </StudioTooltip>
      )}
    </div>
  );
}
