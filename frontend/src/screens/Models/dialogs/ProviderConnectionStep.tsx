import React, { useEffect, useRef, useState } from 'react';
import { Eye, EyeOff, ChevronRight, AlertCircle, FileKey } from 'lucide-react';
import { StudioDropdownMenu, StudioDropdownMenuItem } from '../../../components/StudioMenu';
import { useTranslation } from '../../../i18n';
import { PROTOCOL_OPTIONS, isVertexProvider, protocolDescriptionKey, vertexEndpointPreview } from '../providerUtils';
import type { ProviderProtocol } from '../types';

export interface ProviderConnectionStepProps {
  name: string;
  onNameChange: (value: string) => void;
  protocol: ProviderProtocol;
  onProtocolChange: (value: ProviderProtocol) => void;
  baseUrl: string;
  onBaseUrlChange: (value: string) => void;
  apiKey: string;
  onApiKeyChange: (value: string) => void;
  modelsEndpoint: string;
  onModelsEndpointChange: (value: string) => void;
  generateEndpoint: string;
  onGenerateEndpointChange: (value: string) => void;
  connectTimeoutSeconds: string;
  onConnectTimeoutSecondsChange: (value: string) => void;
  streamIdleTimeoutSeconds: string;
  onStreamIdleTimeoutSecondsChange: (value: string) => void;
  requestTimeoutSeconds: string;
  onRequestTimeoutSecondsChange: (value: string) => void;
  maxRetriesText: string;
  onMaxRetriesTextChange: (value: string) => void;
  fetchError: string | null;
  isFetching: boolean;
  /** 规范化失焦回调（由父级统一调用 normalizeBaseUrl） */
  onBaseUrlBlur: (value: string) => void;
  onSkipFetch?: (() => void) | null;
  /** Google Cloud 服务账号配置（仅 Vertex AI 地址展示） */
  gcp?: GoogleCloudFieldsProps;
  className?: string;
}

/** Vertex AI 服务账号字段：凭据文件、项目 ID 与位置。 */
export interface GoogleCloudFieldsProps {
  credentialsFile: string;
  onCredentialsFileChange: (value: string) => void;
  onCredentialsFileBlur: (value: string) => void;
  onPickCredentialsFile: () => void;
  /** 凭据文件校验结果：服务账号邮箱或错误信息 */
  serviceAccountEmail: string | null;
  credentialsError: string | null;
  projectId: string;
  onProjectIdChange: (value: string) => void;
  location: string;
  onLocationChange: (value: string) => void;
}

/** 桌面端紧凑标准单行输入框（1:1 对齐 CMP `ProviderConnectionStep.StudioCustomTextField`，固定高度 38px）。 */
interface CompactTextFieldProps {
  value: string;
  onValueChange: (value: string) => void;
  placeholder?: string;
  disabled?: boolean;
  isPassword?: boolean;
  showPasswordToggle?: boolean;
  isPasswordVisible?: boolean;
  onPasswordToggle?: () => void;
  onBlur?: (value: string) => void;
  /** 仅允许数字输入 */
  digitsOnly?: boolean;
  maxDigitsValue?: number;
}

const CompactTextField: React.FC<CompactTextFieldProps> = ({
  value,
  onValueChange,
  placeholder = '',
  disabled = false,
  isPassword = false,
  showPasswordToggle = false,
  isPasswordVisible = false,
  onPasswordToggle,
  onBlur,
  digitsOnly = false,
  maxDigitsValue,
}) => {
  const [focused, setFocused] = useState(false);

  const handleChange = (next: string) => {
    if (digitsOnly) {
      if (next !== '' && !/^\d+$/.test(next)) return;
      if (maxDigitsValue !== undefined && next !== '' && Number.parseInt(next, 10) > maxDigitsValue) return;
    }
    onValueChange(next);
  };

  return (
    <div
      className="flex h-[38px] w-full items-center gap-2 rounded-lg border px-3 transition-colors duration-150"
      style={{
        backgroundColor: disabled
          ? 'color-mix(in srgb, var(--md-sys-color-surface-variant, #E2E8F0) 40%, transparent)'
          : 'var(--md-sys-color-surface, #FFFFFF)',
        borderColor: focused
          ? 'var(--md-sys-color-primary, #0284C7)'
          : 'var(--md-sys-color-outline-variant, #CBD5E1)',
        borderWidth: focused ? 2 : 1,
      }}
    >
      <input
        type={isPassword && !isPasswordVisible ? 'password' : 'text'}
        value={value}
        disabled={disabled}
        placeholder={placeholder}
        onChange={(event) => handleChange(event.target.value)}
        onFocus={() => setFocused(true)}
        onBlur={() => {
          setFocused(false);
          onBlur?.(value);
        }}
        className="min-w-0 flex-1 bg-transparent text-[14px] outline-none placeholder:text-[13px] disabled:cursor-not-allowed"
        style={{
          color: disabled
            ? 'color-mix(in srgb, var(--md-sys-color-on-surface, #0F172A) 38%, transparent)'
            : 'var(--md-sys-color-on-surface, #0F172A)',
        }}
      />
      {showPasswordToggle && onPasswordToggle && (
        <button
          type="button"
          onClick={onPasswordToggle}
          className="flex h-6 w-6 shrink-0 cursor-pointer items-center justify-center rounded transition-colors hover:bg-black/5 dark:hover:bg-white/10"
          style={{ color: 'var(--md-sys-color-on-surface-variant, #475569)' }}
        >
          {isPasswordVisible ? <EyeOff size={16} /> : <Eye size={16} />}
        </button>
      )}
    </div>
  );
};

/** 字段标签（含必填星号，1:1 对齐 CMP 的 `*` 语义）。 */
const FieldLabel: React.FC<{ text: string; required?: boolean }> = ({ text, required }) => (
  <div className="flex items-center gap-1">
    <span className="text-[14px] font-semibold" style={{ color: 'var(--md-sys-color-on-surface, #0F172A)' }}>
      {text}
    </span>
    {required && (
      <span className="text-[14px] font-bold" style={{ color: 'var(--md-sys-color-error, #B91C1C)' }}>
        *
      </span>
    )}
  </div>
);

/**
 * Provider 连接配置步骤（1:1 对齐 CMP `ProviderConnectionStep.kt`）。
 *
 * 区块顺序：名称 + 协议 → Base URL + API Key → 高级设置（端点 / 超时 / 重试）→ 错误提示。
 * 高级设置默认折叠，且当端点或超时存在非默认值时自动展开。
 */
export const ProviderConnectionStep: React.FC<ProviderConnectionStepProps> = ({
  name,
  onNameChange,
  protocol,
  onProtocolChange,
  baseUrl,
  onBaseUrlChange,
  apiKey,
  onApiKeyChange,
  modelsEndpoint,
  onModelsEndpointChange,
  generateEndpoint,
  onGenerateEndpointChange,
  connectTimeoutSeconds,
  onConnectTimeoutSecondsChange,
  streamIdleTimeoutSeconds,
  onStreamIdleTimeoutSecondsChange,
  requestTimeoutSeconds,
  onRequestTimeoutSecondsChange,
  maxRetriesText,
  onMaxRetriesTextChange,
  fetchError,
  isFetching,
  onBaseUrlBlur,
  onSkipFetch,
  gcp,
  className,
}) => {
  const { s } = useTranslation();
  const [showApiKey, setShowApiKey] = useState(false);
  const [protocolMenuOpen, setProtocolMenuOpen] = useState(false);
  const [showAdvanced, setShowAdvanced] = useState(
    () =>
      modelsEndpoint.trim() !== '' ||
      generateEndpoint.trim() !== '' ||
      (connectTimeoutSeconds.trim() !== '' &&
        connectTimeoutSeconds !== '30' &&
        connectTimeoutSeconds !== '10') ||
      (streamIdleTimeoutSeconds.trim() !== '' && streamIdleTimeoutSeconds !== '600') ||
      (requestTimeoutSeconds.trim() !== '' && requestTimeoutSeconds !== '600') ||
      (maxRetriesText.trim() !== '' && maxRetriesText !== '2'),
  );
  const errorRef = useRef<HTMLDivElement | null>(null);

  useEffect(() => {
    if (fetchError && errorRef.current) {
      errorRef.current.scrollIntoView({ behavior: 'smooth', block: 'nearest' });
    }
  }, [fetchError]);

  const isVertex = Boolean(gcp) && isVertexProvider(baseUrl, protocol);
  const hintColor = 'color-mix(in srgb, var(--md-sys-color-on-surface-variant, #475569) 80%, transparent)';

  const selectedProtocolLabel =
    PROTOCOL_OPTIONS.find((option) => option.protocol === protocol)?.label ?? '';

  return (
    <div className={`flex w-full flex-col gap-4 overflow-y-auto px-[24px] py-[16px] ${className ?? ''}`}>
      {/* 行 1：名称 + 协议 */}
      <div className="flex flex-col gap-4 sm:flex-row">
        <div className="flex flex-1 flex-col gap-1.5">
          <FieldLabel text={s.providerNameLabel} required />
          <CompactTextField
            value={name}
            onValueChange={onNameChange}
            placeholder={s.providerNamePlaceholder}
            disabled={isFetching}
          />
          <span className="text-[12px]" style={{ color: 'color-mix(in srgb, var(--md-sys-color-on-surface-variant, #475569) 80%, transparent)' }}>
            {s.providerNameDesc}
          </span>
        </div>

        <div className="flex flex-1 flex-col gap-1.5">
          <FieldLabel text={s.providerProtocolLabel} />
          <div className="relative">
            <button
              type="button"
              disabled={isFetching}
              onClick={() => setProtocolMenuOpen((open) => !open)}
              className="flex h-[38px] w-full cursor-pointer items-center justify-between gap-2 rounded-lg border px-3 text-left text-[14px] transition-colors hover:brightness-[1.02] disabled:cursor-not-allowed disabled:opacity-60"
              style={{
                backgroundColor: 'var(--md-sys-color-surface, #FFFFFF)',
                borderColor: 'var(--md-sys-color-outline-variant, #CBD5E1)',
                color: 'var(--md-sys-color-on-surface, #0F172A)',
              }}
            >
              <span className="truncate">{selectedProtocolLabel}</span>
              <ChevronRight
                size={16}
                className={`shrink-0 transition-transform duration-150 ${protocolMenuOpen ? 'rotate-90' : ''}`}
                style={{ color: 'var(--md-sys-color-on-surface-variant, #475569)' }}
              />
            </button>

            <StudioDropdownMenu
              open={protocolMenuOpen}
              onClose={() => setProtocolMenuOpen(false)}
              minWidth={340}
            >
              {PROTOCOL_OPTIONS.map((option) => (
                <StudioDropdownMenuItem
                  key={option.protocol}
                  text={option.label}
                  isSelected={option.protocol === protocol}
                  showCheckSlot
                  onClick={() => {
                    setProtocolMenuOpen(false);
                    onProtocolChange(option.protocol);
                  }}
                />
              ))}
            </StudioDropdownMenu>
          </div>
          <span className="text-[12px]" style={{ color: 'color-mix(in srgb, var(--md-sys-color-on-surface-variant, #475569) 80%, transparent)' }}>
            {s[protocolDescriptionKey(protocol)]}
          </span>
        </div>
      </div>

      {/* 行 2：Base URL + API Key */}
      <div className="flex flex-col gap-4 sm:flex-row">
        <div className="flex flex-1 flex-col gap-1.5">
          <FieldLabel text={s.providerBaseUrlLabel} required />
          <CompactTextField
            value={baseUrl}
            onValueChange={onBaseUrlChange}
            placeholder={s.providerBaseUrlPlaceholder}
            disabled={isFetching}
            onBlur={onBaseUrlBlur}
          />
          <span className="text-[12px]" style={{ color: 'color-mix(in srgb, var(--md-sys-color-on-surface-variant, #475569) 80%, transparent)' }}>
            {s.providerBaseUrlDesc}
          </span>
        </div>

        <div className="flex flex-1 flex-col gap-1.5">
          <div className="flex items-center gap-1.5">
            <FieldLabel text={s.providerApiKeyLabel} />
            <span
              className="rounded px-1.5 py-0.5 text-[10px] font-medium"
              style={{
                backgroundColor: 'color-mix(in srgb, var(--md-sys-color-on-surface, #0F172A) 6%, transparent)',
                color: 'var(--md-sys-color-on-surface-variant, #475569)',
              }}
            >
              {s.reasoningOptional}
            </span>
          </div>
          <CompactTextField
            value={apiKey}
            onValueChange={onApiKeyChange}
            placeholder={s.providerApiKeyPlaceholder}
            disabled={isFetching}
            isPassword
            showPasswordToggle
            isPasswordVisible={showApiKey}
            onPasswordToggle={() => setShowApiKey((visible) => !visible)}
          />
          <span className="text-[12px]" style={{ color: 'color-mix(in srgb, var(--md-sys-color-on-surface-variant, #475569) 80%, transparent)' }}>
            {isVertex ? s.providerApiKeyVertexDesc : s.providerApiKeyDesc}
          </span>
        </div>
      </div>

      {/* Vertex AI：服务账号凭据文件 + 项目 / 位置 */}
      {isVertex && gcp && (
        <div
          className="flex w-full flex-col gap-3 rounded-[10px] border px-3.5 py-3"
          style={{
            backgroundColor: 'var(--md-sys-color-surface, #FFFFFF)',
            borderColor: 'color-mix(in srgb, var(--md-sys-color-outline-variant, #CBD5E1) 55%, transparent)',
          }}
        >
          <div className="flex flex-col gap-0.5">
            <span className="text-[13px] font-semibold" style={{ color: 'var(--md-sys-color-on-surface, #0F172A)' }}>
              {s.providerGcpSectionTitle}
            </span>
            <span className="text-[12px]" style={{ color: hintColor }}>
              {s.providerGcpSectionDesc}
            </span>
          </div>

          <div className="flex flex-col gap-1.5">
            <FieldLabel text={s.providerCredentialsFileLabel} />
            <div className="flex items-center gap-2">
              <div className="min-w-0 flex-1">
                <CompactTextField
                  value={gcp.credentialsFile}
                  onValueChange={gcp.onCredentialsFileChange}
                  onBlur={gcp.onCredentialsFileBlur}
                  placeholder={s.providerCredentialsFilePlaceholder}
                  disabled={isFetching}
                />
              </div>
              <button
                type="button"
                disabled={isFetching}
                onClick={gcp.onPickCredentialsFile}
                className="flex h-[38px] shrink-0 cursor-pointer items-center gap-1.5 rounded-lg border px-3 text-[13px] font-medium transition-colors hover:bg-black/[0.03] disabled:cursor-not-allowed disabled:opacity-60 dark:hover:bg-white/[0.06]"
                style={{
                  borderColor: 'var(--md-sys-color-outline-variant, #CBD5E1)',
                  color: 'var(--md-sys-color-on-surface, #0F172A)',
                }}
              >
                <FileKey size={15} />
                {s.providerCredentialsFilePick}
              </button>
            </div>
            {gcp.credentialsError ? (
              <span className="text-[12px]" style={{ color: 'var(--md-sys-color-error, #B91C1C)' }}>
                {gcp.credentialsError}
              </span>
            ) : gcp.serviceAccountEmail ? (
              <span className="truncate text-[12px]" style={{ color: hintColor }}>
                {s.providerCredentialsServiceAccount}
                {gcp.serviceAccountEmail}
              </span>
            ) : null}
          </div>

          <div className="flex flex-col gap-4 sm:flex-row">
            <div className="flex flex-1 flex-col gap-1.5">
              <FieldLabel text={s.providerGcpProjectLabel} />
              <CompactTextField
                value={gcp.projectId}
                onValueChange={gcp.onProjectIdChange}
                placeholder={s.providerGcpProjectPlaceholder}
                disabled={isFetching}
              />
            </div>
            <div className="flex flex-1 flex-col gap-1.5">
              <FieldLabel text={s.providerGcpLocationLabel} />
              <CompactTextField
                value={gcp.location}
                onValueChange={gcp.onLocationChange}
                placeholder={s.providerGcpLocationPlaceholder}
                disabled={isFetching}
              />
            </div>
          </div>

          {gcp.credentialsFile.trim() !== '' && (
            <div className="flex min-w-0 items-baseline gap-2">
              <span className="shrink-0 text-[12px] font-medium" style={{ color: 'var(--md-sys-color-on-surface-variant, #475569)' }}>
                {s.providerGcpEndpointPreview}
              </span>
              <code className="min-w-0 truncate text-[12px]" title={vertexEndpointPreview(baseUrl, gcp.projectId, gcp.location)} style={{ color: hintColor }}>
                {vertexEndpointPreview(baseUrl, gcp.projectId, gcp.location)}
              </code>
            </div>
          )}
        </div>
      )}

      {/* 高级设置折叠区 */}
      <div
        className="w-full overflow-hidden rounded-[10px] border"
        style={{
          backgroundColor: 'var(--md-sys-color-surface, #FFFFFF)',
          borderColor: 'color-mix(in srgb, var(--md-sys-color-outline-variant, #CBD5E1) 55%, transparent)',
        }}
      >
        <button
          type="button"
          onClick={() => setShowAdvanced((open) => !open)}
          className="flex w-full cursor-pointer items-center justify-between gap-3 px-3.5 py-2.5 transition-colors hover:bg-black/[0.02] dark:hover:bg-white/[0.04]"
        >
          <span className="flex items-center gap-2">
            <ChevronRight
              size={16}
              className={`transition-transform duration-200 ${showAdvanced ? 'rotate-90' : ''}`}
              style={{ color: 'var(--md-sys-color-on-surface-variant, #475569)' }}
            />
            <span className="text-[12px] font-semibold" style={{ color: 'var(--md-sys-color-on-surface, #0F172A)' }}>
              {s.providerAdvancedSettings}
            </span>
          </span>
          <span className="text-[12px]" style={{ color: 'color-mix(in srgb, var(--md-sys-color-on-surface-variant, #475569) 65%, transparent)' }}>
            {showAdvanced ? s.providerAdvancedCollapse : s.providerAdvancedAutoGenerated}
          </span>
        </button>

        {showAdvanced && (
          <div className="flex w-full flex-col gap-3 px-3.5 pb-3.5">
            <span className="text-[12px] font-semibold" style={{ color: 'var(--md-sys-color-on-surface, #0F172A)' }}>
              {s.providerAdvancedEndpointsSectionTitle}
            </span>

            <div className="flex flex-col gap-3.5 sm:flex-row">
              <div className="flex flex-1 flex-col gap-1.5">
                <span className="text-[12px] font-medium" style={{ color: 'var(--md-sys-color-on-surface-variant, #475569)' }}>
                  {s.providerCustomModelsEndpoint}
                </span>
                <CompactTextField
                  value={modelsEndpoint}
                  onValueChange={onModelsEndpointChange}
                  placeholder={s.providerEndpointAutoInferPlaceholder}
                  disabled={isFetching}
                />
              </div>
              <div className="flex flex-1 flex-col gap-1.5">
                <span className="text-[12px] font-medium" style={{ color: 'var(--md-sys-color-on-surface-variant, #475569)' }}>
                  {s.providerCustomCompletionsEndpoint}
                </span>
                <CompactTextField
                  value={generateEndpoint}
                  onValueChange={onGenerateEndpointChange}
                  placeholder={s.providerEndpointAutoInferPlaceholder}
                  disabled={isFetching}
                />
              </div>
            </div>

            <div className="h-px w-full" style={{ backgroundColor: 'color-mix(in srgb, var(--md-sys-color-outline-variant, #CBD5E1) 35%, transparent)' }} />

            <span className="text-[12px] font-semibold" style={{ color: 'var(--md-sys-color-on-surface, #0F172A)' }}>
              {s.providerAdvancedNetworkSectionTitle}
            </span>

            <div className="flex flex-col gap-3.5 sm:flex-row">
              <div className="flex flex-1 flex-col gap-1.5">
                <span className="text-[12px] font-medium" style={{ color: 'var(--md-sys-color-on-surface-variant, #475569)' }}>
                  {s.providerConnectTimeoutLabel}
                </span>
                <CompactTextField
                  value={connectTimeoutSeconds}
                  onValueChange={onConnectTimeoutSecondsChange}
                  placeholder="30"
                  disabled={isFetching}
                  digitsOnly
                />
                <span className="text-[10px]" style={{ color: 'color-mix(in srgb, var(--md-sys-color-on-surface-variant, #475569) 75%, transparent)' }}>
                  {s.providerConnectTimeoutDesc}
                </span>
              </div>
              <div className="flex flex-1 flex-col gap-1.5">
                <span className="text-[12px] font-medium" style={{ color: 'var(--md-sys-color-on-surface-variant, #475569)' }}>
                  {s.providerStreamIdleTimeoutLabel}
                </span>
                <CompactTextField
                  value={streamIdleTimeoutSeconds}
                  onValueChange={onStreamIdleTimeoutSecondsChange}
                  placeholder="600"
                  disabled={isFetching}
                  digitsOnly
                />
                <span className="text-[10px]" style={{ color: 'color-mix(in srgb, var(--md-sys-color-on-surface-variant, #475569) 75%, transparent)' }}>
                  {s.providerStreamIdleTimeoutDesc}
                </span>
              </div>
            </div>

            <div className="flex flex-col gap-3.5 sm:flex-row">
              <div className="flex flex-1 flex-col gap-1.5">
                <span className="text-[12px] font-medium" style={{ color: 'var(--md-sys-color-on-surface-variant, #475569)' }}>
                  {s.providerRequestTimeoutLabel}
                </span>
                <CompactTextField
                  value={requestTimeoutSeconds}
                  onValueChange={onRequestTimeoutSecondsChange}
                  placeholder="600"
                  disabled={isFetching}
                  digitsOnly
                />
                <span className="text-[10px]" style={{ color: 'color-mix(in srgb, var(--md-sys-color-on-surface-variant, #475569) 75%, transparent)' }}>
                  {s.providerRequestTimeoutDesc}
                </span>
              </div>
              <div className="flex flex-1 flex-col gap-1.5">
                <span className="text-[12px] font-medium" style={{ color: 'var(--md-sys-color-on-surface-variant, #475569)' }}>
                  {s.providerMaxRetriesLabel}
                </span>
                <CompactTextField
                  value={maxRetriesText}
                  onValueChange={onMaxRetriesTextChange}
                  placeholder="2"
                  disabled={isFetching}
                  digitsOnly
                  maxDigitsValue={10}
                />
                <span className="text-[10px]" style={{ color: 'color-mix(in srgb, var(--md-sys-color-on-surface-variant, #475569) 75%, transparent)' }}>
                  {s.providerMaxRetriesDesc}
                </span>
              </div>
            </div>
          </div>
        )}
      </div>

      {/* 错误提示 */}
      {fetchError && (
        <div
          ref={errorRef}
          className="flex w-full flex-col gap-2 rounded-lg border px-3.5 py-2.5"
          style={{
            backgroundColor: 'color-mix(in srgb, var(--md-sys-color-error-container, #FEE2E2) 45%, transparent)',
            borderColor: 'color-mix(in srgb, var(--md-sys-color-error, #B91C1C) 35%, transparent)',
          }}
        >
          <div className="flex items-center gap-2">
            <AlertCircle size={16} className="shrink-0" style={{ color: 'var(--md-sys-color-error, #B91C1C)' }} />
            <span className="flex-1 text-[12px] font-medium" style={{ color: 'var(--md-sys-color-error, #B91C1C)' }}>
              {fetchError}
            </span>
          </div>

          {onSkipFetch && (
            <div className="flex justify-end">
              <button
                type="button"
                onClick={onSkipFetch}
                className="h-7 cursor-pointer rounded px-2.5 text-[12px] font-semibold transition-colors hover:bg-black/5 dark:hover:bg-white/10"
                style={{ color: 'var(--md-sys-color-error, #B91C1C)' }}
              >
                {s.providerSkipFetchManualAdd}
              </button>
            </div>
          )}
        </div>
      )}
    </div>
  );
};
