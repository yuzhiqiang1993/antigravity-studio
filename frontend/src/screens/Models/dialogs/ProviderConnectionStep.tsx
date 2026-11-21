import React, { useEffect, useRef, useState } from 'react';
import { AlertCircle, ChevronRight } from 'lucide-react';
import { StudioDropdownMenu, StudioDropdownMenuItem } from '../../../components/StudioMenu';
import { StudioTextField } from '../../../components/StudioTextField';
import { useTranslation } from '../../../i18n';
import {
  isSuggestedEndpoint,
  isVertexProvider,
  PROTOCOL_OPTIONS,
  protocolDescriptionKey,
} from '../../../domain/model/providerUtils';
import type { ProviderProtocol } from '../../../domain/model/types';
import {
  FieldLabel,
  VertexAuthSection,
  type GoogleCloudFieldsProps,
  type VertexAuthMode,
} from './VertexAuthSection';
import { ProviderAdvancedSection } from './ProviderAdvancedSection';

export type { GoogleCloudFieldsProps, VertexAuthMode };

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

function ProviderProtocolFields(props: ProviderConnectionStepProps) {
  const { name, onNameChange, protocol, onProtocolChange, isFetching, onSubmit } = props;

  const { s } = useTranslation();
  const [protocolMenuOpen, setProtocolMenuOpen] = useState(false);
  const hintColor = 'var(--studio-text-muted, #4B5B70)';
  const selectedProtocolLabel =
    PROTOCOL_OPTIONS.find((option) => option.protocol === protocol)?.label ?? '';

  return (
    <div className="flex flex-col gap-3.5 sm:flex-row">
      <div className="flex flex-1 flex-col gap-1.5">
        <FieldLabel text={s.providerNameLabel} required />
        <StudioTextField
          surface="card"
          height={38}
          fontSize={13.5}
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
  );
}

function ProviderEndpointFields(props: ProviderConnectionStepProps) {
  const {
    protocol, baseUrl, onBaseUrlChange, apiKey, onApiKeyChange, isFetching, onBaseUrlBlur,
    onSubmit, gcp,
  } = props;

  const { s } = useTranslation();
  const isVertex = Boolean(gcp) && isVertexProvider(baseUrl, protocol);
  const hintColor = 'var(--studio-text-muted, #4B5B70)';
  return (
    <>
      {/* 行 2：非 Vertex 展示 Base URL + API Key；Vertex 单独占整行 Base URL 并把认证统一到下方区块 */}
      {!isVertex ? (
        <div className="flex flex-col gap-3.5 sm:flex-row">
          <div className="flex flex-1 flex-col gap-1.5">
            <FieldLabel text={s.providerBaseUrlLabel} required />
            <StudioTextField
              surface="card"
              height={38}
              fontSize={13.5}
              value={baseUrl}
              onValueChange={onBaseUrlChange}
              placeholder={s.providerBaseUrlPlaceholder}
              disabled={isFetching}
              onBlur={() => onBaseUrlBlur(baseUrl)}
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
            <StudioTextField
              surface="card"
              height={38}
              fontSize={13.5}
              value={apiKey}
              onValueChange={onApiKeyChange}
              placeholder={s.providerApiKeyPlaceholder}
              disabled={isFetching}
              passwordToggle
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
            <StudioTextField
              surface="card"
              height={38}
              fontSize={13.5}
              value={baseUrl}
              onValueChange={onBaseUrlChange}
              placeholder={s.providerBaseUrlPlaceholder}
              disabled={isFetching}
              onBlur={() => onBaseUrlBlur(baseUrl)}
              onEnter={onSubmit}
            />
          </div>

          {gcp && (
            <VertexAuthSection
              gcp={gcp}
              baseUrl={baseUrl}
              apiKey={apiKey}
              onApiKeyChange={onApiKeyChange}
              isFetching={isFetching}
              onSubmit={onSubmit}
            />
          )}
        </>
      )}
    </>
  );
}

export const ProviderConnectionStep: React.FC<ProviderConnectionStepProps> = (props) => {
  const {
    baseUrl, modelsEndpoint, onModelsEndpointChange, generateEndpoint,
    onGenerateEndpointChange, connectTimeoutSeconds, onConnectTimeoutSecondsChange,
    streamIdleTimeoutSeconds, onStreamIdleTimeoutSecondsChange, requestTimeoutSeconds,
    onRequestTimeoutSecondsChange, maxRetriesText, onMaxRetriesTextChange, fetchError,
    isFetching, onSkipFetch, className,
  } = props;

  const { s } = useTranslation();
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

  return (
    <div className={`flex w-full flex-col gap-3.5 overflow-y-auto px-[24px] py-[16px] ${className ?? ''}`}>
      {/* 行 1：名称 + 协议 */}
      <ProviderProtocolFields {...props} />

      <ProviderEndpointFields {...props} />

      {/* 高级设置折叠区 */}
      <ProviderAdvancedSection
        showAdvanced={showAdvanced}
        onToggleAdvanced={() => setShowAdvanced((open) => !open)}
        modelsEndpoint={modelsEndpoint}
        onModelsEndpointChange={onModelsEndpointChange}
        generateEndpoint={generateEndpoint}
        onGenerateEndpointChange={onGenerateEndpointChange}
        connectTimeoutSeconds={connectTimeoutSeconds}
        onConnectTimeoutSecondsChange={onConnectTimeoutSecondsChange}
        streamIdleTimeoutSeconds={streamIdleTimeoutSeconds}
        onStreamIdleTimeoutSecondsChange={onStreamIdleTimeoutSecondsChange}
        requestTimeoutSeconds={requestTimeoutSeconds}
        onRequestTimeoutSecondsChange={onRequestTimeoutSecondsChange}
        maxRetriesText={maxRetriesText}
        onMaxRetriesTextChange={onMaxRetriesTextChange}
        isFetching={isFetching}
      />

      {/* 错误提示 */}
      {fetchError && (
        <div
          ref={errorRef}
          className="flex w-full flex-col gap-2 rounded-lg border px-3.5 py-2.5"
          style={{
            backgroundColor: 'var(--studio-badge-error-bg)',
            borderColor: 'var(--studio-badge-error-border)',
          }}
        >
          <div className="flex items-center gap-2">
            <AlertCircle size={16} className="shrink-0" style={{ color: 'var(--studio-badge-error-dot)' }} />
            <span className="flex-1 text-[12px] font-medium" style={{ color: 'var(--studio-badge-error-fg)' }}>
              {fetchError}
            </span>
          </div>

          {onSkipFetch && (
            <div className="flex justify-end">
              <button
                type="button"
                onClick={onSkipFetch}
                className="h-7 cursor-pointer rounded px-2.5 text-[12px] font-semibold transition-colors hover:bg-black/5 dark:hover:bg-white/10"
                style={{ color: 'var(--studio-badge-error-fg)' }}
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
