import React, { useEffect, useRef, useState } from 'react';
import {
  AlertCircle,
  CheckCircle2,
  ChevronRight,
  Eye,
  EyeOff,
  FileKey,
  Upload,
  X,
} from 'lucide-react';
import { StudioDropdownMenu, StudioDropdownMenuItem } from '../../../components/StudioMenu';
import { StudioSegmented } from '../../../components/StudioSegmented';
import { useTranslation } from '../../../i18n';
import {
  isSuggestedEndpoint,
  isVertexProvider,
  PROTOCOL_OPTIONS,
  protocolDescriptionKey,
  vertexEndpointPreview,
} from '../providerUtils';
import type { ProviderProtocol } from '../types';

export type VertexAuthMode = 'service_account' | 'api_key';

export interface GoogleCloudFieldsProps {
  authMode: VertexAuthMode;
  onAuthModeChange: (mode: VertexAuthMode) => void;
  credentialsFile: string;
  onCredentialsFileChange: (value: string) => void;
  onCredentialsFileBlur: (value: string) => void;
  onPickCredentialsFile: () => void;
  onDropCredentialsJson?: (rawJson: string) => void;
  onClearCredentials?: () => void;
  /** 凭据文件或拖入 JSON 校验结果：服务账号邮箱 / 内联状态 / 错误信息 */
  serviceAccountEmail: string | null;
  inlineServiceAccountEmail?: string | null;
  credentialsError: string | null;
  projectId: string;
  onProjectIdChange: (value: string) => void;
  location: string;
  onLocationChange: (value: string) => void;
}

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
  onSubmit?: () => void;
  /** Google Cloud 服务账号配置（仅 Vertex AI 地址展示） */
  gcp?: GoogleCloudFieldsProps;
  className?: string;
}

const VERTEX_LOCATION_PRESETS = [
  { value: 'global', recommended: true },
  { value: 'us', recommended: false },
  { value: 'eu', recommended: false },
  { value: 'us-central1', recommended: false },
  { value: 'asia-northeast1', recommended: false },
];

/** 桌面端紧凑标准单行输入框（固定高度 38px，支持密码切换、一键清空与回车提交）。 */
interface CompactTextFieldProps {
  value: string;
  onValueChange: (value: string) => void;
  placeholder?: string;
  disabled?: boolean;
  isPassword?: boolean;
  showPasswordToggle?: boolean;
  isPasswordVisible?: boolean;
  onPasswordToggle?: () => void;
  onClear?: () => void;
  onBlur?: (value: string) => void;
  onEnter?: () => void;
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
  onClear,
  onBlur,
  onEnter,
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
      className="flex h-[38px] w-full items-center gap-1.5 rounded-lg border px-3 transition-all duration-150"
      style={{
        backgroundColor: disabled
          ? 'color-mix(in srgb, var(--md-sys-color-surface-variant, #E2E8F0) 40%, transparent)'
          : 'var(--md-sys-color-surface, #FFFFFF)',
        borderColor: focused
          ? 'var(--md-sys-color-primary, #0284C7)'
          : 'var(--md-sys-color-outline-variant, #CBD5E1)',
        boxShadow: focused
          ? '0 0 0 2px color-mix(in srgb, var(--md-sys-color-primary, #0284C7) 18%, transparent)'
          : 'none',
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
        onKeyDown={(event) => {
          if (event.key === 'Enter' && onEnter) {
            event.preventDefault();
            onEnter();
          }
        }}
        className="min-w-0 flex-1 bg-transparent text-[13.5px] outline-none placeholder:text-[12.5px] disabled:cursor-not-allowed"
        style={{
          color: disabled
            ? 'color-mix(in srgb, var(--md-sys-color-on-surface, #0F172A) 38%, transparent)'
            : 'var(--md-sys-color-on-surface, #0F172A)',
        }}
      />
      {onClear && value.trim() !== '' && !disabled && (
        <button
          type="button"
          onClick={onClear}
          aria-label="Clear"
          className="flex h-5 w-5 shrink-0 cursor-pointer items-center justify-center rounded transition-colors hover:bg-black/5 dark:hover:bg-white/10"
          style={{ color: 'var(--md-sys-color-on-surface-variant, #475569)' }}
        >
          <X size={13} />
        </button>
      )}
      {showPasswordToggle && onPasswordToggle && (
        <button
          type="button"
          onClick={onPasswordToggle}
          className="flex h-6 w-6 shrink-0 cursor-pointer items-center justify-center rounded transition-colors hover:bg-black/5 dark:hover:bg-white/10"
          style={{ color: 'var(--md-sys-color-on-surface-variant, #475569)' }}
        >
          {isPasswordVisible ? <EyeOff size={15} /> : <Eye size={15} />}
        </button>
      )}
    </div>
  );
};

/** 字段标签（含必填星号）。 */
const FieldLabel: React.FC<{ text: string; required?: boolean }> = ({ text, required }) => (
  <div className="flex items-center gap-1">
    <span className="text-[13.5px] font-semibold" style={{ color: 'var(--md-sys-color-on-surface, #0F172A)' }}>
      {text}
    </span>
    {required && (
      <span className="text-[13.5px] font-bold" style={{ color: 'var(--md-sys-color-error, #B91C1C)' }}>
        *
      </span>
    )}
  </div>
);

/**
 * Provider 连接配置步骤：
 * - 普通厂商：名称 + 协议、Base URL + API Key、默认折叠的高级设置；
 * - Vertex AI：明确区分「服务账号凭据」与「API Key」，支持拖入 JSON / 文件选择、快捷位置芯片与实时端点预览。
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
  onSubmit,
  gcp,
  className,
}) => {
  const { s } = useTranslation();
  const [showApiKey, setShowApiKey] = useState(false);
  const [protocolMenuOpen, setProtocolMenuOpen] = useState(false);
  const [isDraggingJson, setIsDraggingJson] = useState(false);

  // 仅当用户偏离了推荐端点或自定义了超时/重试时默认展开高级设置
  const [showAdvanced, setShowAdvanced] = useState(() => {
    const hasCustomModels =
      modelsEndpoint.trim() !== '' && !isSuggestedEndpoint(modelsEndpoint, baseUrl, 'models');
    const hasCustomGenerate =
      generateEndpoint.trim() !== '' && !isSuggestedEndpoint(generateEndpoint, baseUrl, 'generate');
    return (
      hasCustomModels ||
      hasCustomGenerate ||
      (connectTimeoutSeconds.trim() !== '' &&
        connectTimeoutSeconds !== '30' &&
        connectTimeoutSeconds !== '10') ||
      (streamIdleTimeoutSeconds.trim() !== '' && streamIdleTimeoutSeconds !== '600') ||
      (requestTimeoutSeconds.trim() !== '' && requestTimeoutSeconds !== '600') ||
      (maxRetriesText.trim() !== '' && maxRetriesText !== '2')
    );
  });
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

  const handleDropCredentials = async (event: React.DragEvent<HTMLDivElement>) => {
    event.preventDefault();
    event.stopPropagation();
    setIsDraggingJson(false);
    if (isFetching || !gcp) return;
    const file = event.dataTransfer.files?.[0];
    if (!file) return;
    // 部分桌面 WebView 环境会暴露原生路径；若不可用则直接读取 JSON 内容载入
    const nativePath = (file as File & { path?: string }).path;
    if (nativePath && nativePath.trim() !== '') {
      gcp.onCredentialsFileChange(nativePath.trim());
      gcp.onCredentialsFileBlur(nativePath.trim());
      return;
    }
    if (gcp.onDropCredentialsJson) {
      try {
        const text = await file.text();
        gcp.onDropCredentialsJson(text);
      } catch {
        // 忽略读取异常
      }
    }
  };

  const activeLocation = (gcp?.location ?? '').trim() || 'global';

  return (
    <div className={`flex w-full flex-col gap-3.5 overflow-y-auto px-[24px] py-[16px] ${className ?? ''}`}>
      {/* 行 1：名称 + 协议 */}
      <div className="flex flex-col gap-3.5 sm:flex-row">
        <div className="flex flex-1 flex-col gap-1.5">
          <FieldLabel text={s.providerNameLabel} required />
          <CompactTextField
            value={name}
            onValueChange={onNameChange}
            placeholder={s.providerNamePlaceholder}
            disabled={isFetching}
            onEnter={onSubmit}
          />
          <span className="text-[11.5px]" style={{ color: hintColor }}>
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
              className="flex h-[38px] w-full cursor-pointer items-center justify-between gap-2 rounded-lg border px-3 text-left text-[13.5px] transition-colors hover:brightness-[1.02] disabled:cursor-not-allowed disabled:opacity-60"
              style={{
                backgroundColor: 'var(--md-sys-color-surface, #FFFFFF)',
                borderColor: 'var(--md-sys-color-outline-variant, #CBD5E1)',
                color: 'var(--md-sys-color-on-surface, #0F172A)',
              }}
            >
              <span className="truncate">{selectedProtocolLabel}</span>
              <ChevronRight
                size={15}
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
          <span className="text-[11.5px]" style={{ color: hintColor }}>
            {s[protocolDescriptionKey(protocol)]}
          </span>
        </div>
      </div>

      {/* 行 2：非 Vertex 展示 Base URL + API Key；Vertex 单独占整行 Base URL 并把认证统一到下方区块 */}
      {!isVertex ? (
        <div className="flex flex-col gap-3.5 sm:flex-row">
          <div className="flex flex-1 flex-col gap-1.5">
            <FieldLabel text={s.providerBaseUrlLabel} required />
            <CompactTextField
              value={baseUrl}
              onValueChange={onBaseUrlChange}
              placeholder={s.providerBaseUrlPlaceholder}
              disabled={isFetching}
              onBlur={onBaseUrlBlur}
              onEnter={onSubmit}
            />
            <span className="text-[11.5px]" style={{ color: hintColor }}>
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
              onEnter={onSubmit}
            />
            <span className="text-[11.5px]" style={{ color: hintColor }}>
              {s.providerApiKeyDesc}
            </span>
          </div>
        </div>
      ) : (
        <>
          <div className="flex flex-col gap-1.5">
            <FieldLabel text={s.providerBaseUrlLabel} required />
            <CompactTextField
              value={baseUrl}
              onValueChange={onBaseUrlChange}
              placeholder={s.providerBaseUrlPlaceholder}
              disabled={isFetching}
              onBlur={onBaseUrlBlur}
              onEnter={onSubmit}
            />
          </div>

          {/* Vertex AI 认证与项目/位置区（支持切换服务账号凭据或 API Key） */}
          {gcp && (
            <div
              onDragOver={(event) => {
                if (gcp.authMode !== 'service_account' || isFetching) return;
                event.preventDefault();
                setIsDraggingJson(true);
              }}
              onDragLeave={() => setIsDraggingJson(false)}
              onDrop={handleDropCredentials}
              className={`flex w-full flex-col gap-3 rounded-xl border px-4 py-3.5 transition-colors ${
                isDraggingJson ? 'border-sky-500 bg-sky-50/50 dark:bg-sky-950/30' : ''
              }`}
              style={
                isDraggingJson
                  ? undefined
                  : {
                      backgroundColor: 'color-mix(in srgb, var(--md-sys-color-surface-variant, #F1F5F9) 28%, var(--md-sys-color-surface, #FFFFFF))',
                      borderColor: 'color-mix(in srgb, var(--md-sys-color-outline-variant, #CBD5E1) 65%, transparent)',
                    }
              }
            >
              <div className="flex flex-wrap items-center justify-between gap-2">
                <div className="flex flex-col gap-0.5">
                  <span className="text-[13px] font-semibold" style={{ color: 'var(--md-sys-color-on-surface, #0F172A)' }}>
                    {s.providerGcpAuthModeLabel}
                  </span>
                  <span className="text-[11.5px]" style={{ color: hintColor }}>
                    {gcp.authMode === 'service_account' ? s.providerGcpSectionDesc : s.providerGcpAuthApiKeyDesc}
                  </span>
                </div>

                <StudioSegmented<VertexAuthMode>
                  size="xs"
                  value={gcp.authMode}
                  onChange={gcp.onAuthModeChange}
                  options={[
                    { value: 'service_account', label: s.providerGcpAuthServiceAccount },
                    { value: 'api_key', label: s.providerGcpAuthApiKey },
                  ]}
                />
              </div>

              {gcp.authMode === 'service_account' ? (
                <>
                  {/* 凭据文件（支持路径输入、系统选择器与直接拖入 JSON） */}
                  <div className="flex flex-col gap-1.5">
                    <FieldLabel text={s.providerCredentialsFileLabel} />
                    <div className="flex items-center gap-2">
                      <div className="min-w-0 flex-1">
                        <CompactTextField
                          value={gcp.credentialsFile}
                          onValueChange={gcp.onCredentialsFileChange}
                          onBlur={gcp.onCredentialsFileBlur}
                          onClear={
                            gcp.credentialsFile || gcp.inlineServiceAccountEmail
                              ? gcp.onClearCredentials
                              : undefined
                          }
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
                          backgroundColor: 'var(--md-sys-color-surface, #FFFFFF)',
                          borderColor: 'var(--md-sys-color-outline-variant, #CBD5E1)',
                          color: 'var(--md-sys-color-on-surface, #0F172A)',
                        }}
                      >
                        <FileKey size={14} />
                        <span>{s.providerCredentialsFilePick}</span>
                      </button>
                    </div>

                    {gcp.credentialsError ? (
                      <div className="flex items-center gap-1.5 text-[11.5px]" style={{ color: 'var(--md-sys-color-error, #B91C1C)' }}>
                        <AlertCircle size={13} className="shrink-0" />
                        <span>{gcp.credentialsError}</span>
                      </div>
                    ) : gcp.serviceAccountEmail || gcp.inlineServiceAccountEmail ? (
                      <div className="flex items-center justify-between gap-2 text-[11.5px] text-emerald-700 dark:text-emerald-400">
                        <div className="flex min-w-0 items-center gap-1.5">
                          <CheckCircle2 size={13} className="shrink-0" />
                          <span className="truncate">
                            {gcp.inlineServiceAccountEmail && !gcp.credentialsFile
                              ? `${s.providerCredentialsInlineLoaded}${gcp.inlineServiceAccountEmail}`
                              : `${s.providerCredentialsServiceAccount}${gcp.serviceAccountEmail}`}
                          </span>
                        </div>
                        {gcp.inlineServiceAccountEmail && !gcp.credentialsFile && gcp.onClearCredentials && (
                          <button
                            type="button"
                            onClick={gcp.onClearCredentials}
                            className="shrink-0 cursor-pointer text-[11px] font-medium underline opacity-80 hover:opacity-100"
                          >
                            {s.commonClear}
                          </button>
                        )}
                      </div>
                    ) : isDraggingJson ? (
                      <div className="flex items-center gap-1.5 text-[11.5px] font-medium text-[var(--studio-text-accent)]">
                        <Upload size={13} />
                        <span>{s.providerCredentialsFilePlaceholder}</span>
                      </div>
                    ) : null}
                  </div>

                  {/* 项目 ID + 位置（附快捷区域芯片与说明） */}
                  <div className="grid grid-cols-1 gap-3.5 sm:grid-cols-2">
                    <div className="flex flex-col gap-1.5">
                      <FieldLabel text={s.providerGcpProjectLabel} />
                      <CompactTextField
                        value={gcp.projectId}
                        onValueChange={gcp.onProjectIdChange}
                        placeholder={s.providerGcpProjectPlaceholder}
                        disabled={isFetching}
                        onEnter={onSubmit}
                      />
                    </div>

                    <div className="flex flex-col gap-1.5">
                      <FieldLabel text={s.providerGcpLocationLabel} />
                      <CompactTextField
                        value={gcp.location}
                        onValueChange={gcp.onLocationChange}
                        placeholder={s.providerGcpLocationPlaceholder}
                        disabled={isFetching}
                        onEnter={onSubmit}
                      />
                      <div className="flex flex-wrap items-center gap-1.5 pt-0.5">
                        {VERTEX_LOCATION_PRESETS.map((preset) => {
                          const active = activeLocation === preset.value;
                          return (
                            <button
                              key={preset.value}
                              type="button"
                              disabled={isFetching}
                              onClick={() => gcp.onLocationChange(preset.value)}
                              className={`inline-flex h-[22px] cursor-pointer items-center gap-1 rounded-md border px-2 text-[11px] font-medium transition-colors ${
                                active
                                  ? 'border-sky-500 bg-sky-50 dark:bg-sky-950/60 text-[var(--studio-text-accent)]'
                                  : 'border-slate-200 dark:border-slate-700 bg-white/80 dark:bg-slate-800/60 text-slate-600 dark:text-slate-300 hover:border-slate-300 dark:hover:border-slate-600'
                              }`}
                            >
                              <span>{preset.value}</span>
                              {preset.recommended && (
                                <span className="text-[10px] opacity-80">· {s.providerGcpLocationRecommended}</span>
                              )}
                            </button>
                          );
                        })}
                      </div>
                      <span className="text-[11px] leading-snug" style={{ color: hintColor }}>
                        {s.providerGcpLocationHint}
                      </span>
                    </div>
                  </div>

                  {/* 常驻实时请求端点预览 */}
                  <div
                    className="flex min-w-0 items-baseline gap-2 border-t pt-2.5"
                    style={{ borderColor: 'color-mix(in srgb, var(--md-sys-color-outline-variant, #CBD5E1) 40%, transparent)' }}
                  >
                    <span className="shrink-0 text-[11.5px] font-medium" style={{ color: 'var(--md-sys-color-on-surface-variant, #475569)' }}>
                      {s.providerGcpEndpointPreview}
                    </span>
                    <code
                      className="min-w-0 truncate text-[11.5px] font-mono"
                      title={vertexEndpointPreview(baseUrl, gcp.projectId, gcp.location)}
                      style={{ color: hintColor }}
                    >
                      {vertexEndpointPreview(baseUrl, gcp.projectId, gcp.location)}
                    </code>
                  </div>
                </>
              ) : (
                <div className="flex flex-col gap-1.5">
                  <FieldLabel text={s.providerApiKeyLabel} />
                  <CompactTextField
                    value={apiKey}
                    onValueChange={onApiKeyChange}
                    placeholder={s.providerApiKeyPlaceholder}
                    disabled={isFetching}
                    isPassword
                    showPasswordToggle
                    isPasswordVisible={showApiKey}
                    onPasswordToggle={() => setShowApiKey((visible) => !visible)}
                    onEnter={onSubmit}
                  />
                </div>
              )}
            </div>
          )}
        </>
      )}

      {/* 高级设置折叠区（默认收起） */}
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
              size={15}
              className={`transition-transform duration-200 ${showAdvanced ? 'rotate-90' : ''}`}
              style={{ color: 'var(--md-sys-color-on-surface-variant, #475569)' }}
            />
            <span className="text-[12px] font-semibold" style={{ color: 'var(--md-sys-color-on-surface, #0F172A)' }}>
              {s.providerAdvancedSettings}
            </span>
          </span>
          <span className="text-[11.5px]" style={{ color: 'color-mix(in srgb, var(--md-sys-color-on-surface-variant, #475569) 65%, transparent)' }}>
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
                <span className="text-[10.5px]" style={{ color: 'color-mix(in srgb, var(--md-sys-color-on-surface-variant, #475569) 75%, transparent)' }}>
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
                <span className="text-[10.5px]" style={{ color: 'color-mix(in srgb, var(--md-sys-color-on-surface-variant, #475569) 75%, transparent)' }}>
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
                <span className="text-[10.5px]" style={{ color: 'color-mix(in srgb, var(--md-sys-color-on-surface-variant, #475569) 75%, transparent)' }}>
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
                <span className="text-[10.5px]" style={{ color: 'color-mix(in srgb, var(--md-sys-color-on-surface-variant, #475569) 75%, transparent)' }}>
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
