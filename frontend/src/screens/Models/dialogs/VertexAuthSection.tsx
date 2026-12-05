import React, { useState } from 'react';
import { AlertCircle, CheckCircle2, FileKey, Upload } from 'lucide-react';
import { StudioSegmented } from '../../../components/ui/StudioSegmented';
import { StudioTextField } from '../../../components/ui/StudioTextField';
import { useTranslation } from '../../../i18n';
import { vertexEndpointPreview } from '../../../domain/model/providerUtils';

export type VertexAuthMode = 'service_account' | 'api_key';

export interface GoogleCloudFieldsProps {
  authMode: VertexAuthMode;
  onAuthModeChange: (mode: VertexAuthMode) => void;
  credentialsFile: string;
  onCredentialsFileChange: (value: string) => void;
  onCredentialsFileBlur: (value: string) => void;
  onPickCredentialsFile: () => void;
  onDropCredentialsFile?: (file: File) => void;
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

const VERTEX_LOCATION_PRESETS = [
  { value: 'global', recommended: true },
  { value: 'us', recommended: false },
  { value: 'eu', recommended: false },
  { value: 'us-central1', recommended: false },
  { value: 'asia-northeast1', recommended: false },
];

export const FieldLabel: React.FC<{ text: string; required?: boolean }> = ({ text, required }) => (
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

/** 字段标题旁的浅色选填标记。 */
export function OptionalFieldBadge({ label }: { label: string }) {
  return (
    <span
      className="rounded px-1.5 py-0.5 text-[10px] font-medium"
      style={{
        backgroundColor: 'color-mix(in srgb, var(--md-sys-color-on-surface, #0F172A) 6%, transparent)',
        color: 'var(--md-sys-color-on-surface-variant, #475569)',
      }}
    >
      {label}
    </span>
  );
}

export interface VertexAuthSectionProps {
  gcp: GoogleCloudFieldsProps;
  baseUrl: string;
  apiKey: string;
  onApiKeyChange: (value: string) => void;
  isFetching: boolean;
  onSubmit?: () => void;
}

function useCredentialDrop(props: VertexAuthSectionProps) {
  const { gcp, isFetching } = props;

  const { s } = useTranslation();
  const [isDraggingJson, setIsDraggingJson] = useState(false);
  const hintColor = 'var(--studio-text-muted, #4B5B70)';
  const handleDropCredentials = (event: React.DragEvent<HTMLDivElement>) => {
    event.preventDefault();
    event.stopPropagation();
    setIsDraggingJson(false);
    if (isFetching || gcp.authMode !== 'service_account') return;
    const file = event.dataTransfer.files?.[0];
    if (!file) return;
    const nativePath = (file as File & { path?: string }).path;
    if (nativePath && nativePath.trim() !== '') {
      gcp.onCredentialsFileChange(nativePath.trim());
      gcp.onCredentialsFileBlur(nativePath.trim());
      return;
    }
    gcp.onDropCredentialsFile?.(file);
  };

  return { s, isDraggingJson, setIsDraggingJson, hintColor, handleDropCredentials };
}

function renderCredentialFile(props: VertexAuthSectionProps, drop: ReturnType<typeof useCredentialDrop>) {
  const { gcp, isFetching } = props;
  const { s, isDraggingJson } = drop;

  return (
    <div className="flex flex-col gap-1.5">
      <FieldLabel text={s.providerCredentialsFileLabel} />
      <div className="flex items-center gap-2">
        <div className="min-w-0 flex-1">
          <StudioTextField
            surface="card"
            height={38}
            fontSize={13.5}
            value={gcp.credentialsFile}
            onValueChange={gcp.onCredentialsFileChange}
            onBlur={() => gcp.onCredentialsFileBlur(gcp.credentialsFile)}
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
        <div className="flex items-center gap-1.5 text-[11.5px] text-[var(--studio-text-error)]">
          <AlertCircle size={13} className="shrink-0" />
          <span>{gcp.credentialsError}</span>
        </div>
      ) : gcp.serviceAccountEmail || gcp.inlineServiceAccountEmail ? (
        <div className="flex items-center justify-between gap-2 text-[11.5px] text-[var(--studio-text-success)]">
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
              className="shrink-0 cursor-pointer text-[11px] font-medium underline opacity-90 hover:opacity-100"
            >
              {s.commonClear}
            </button>
          )}
        </div>
      ) : isDraggingJson ? (
        <div className="flex items-center gap-1.5 text-[11.5px] font-medium text-[var(--studio-badge-active-fg)]">
          <Upload size={13} />
          <span>{s.providerCredentialsFilePlaceholder}</span>
        </div>
      ) : null}
    </div>
  );
}

function VertexProjectFields(props: VertexAuthSectionProps) {
  const { gcp, baseUrl, isFetching, onSubmit } = props;

  const { s } = useTranslation();
  const hintColor = 'var(--studio-text-muted, #4B5B70)';
  const activeLocation = (gcp.location ?? '').trim() || 'global';
  return (
    <>
      <div className="grid grid-cols-1 gap-3.5 sm:grid-cols-2">
        <div className="flex flex-col gap-1.5">
          <FieldLabel text={s.providerGcpProjectLabel} />
          <StudioTextField
            surface="card"
            height={38}
            fontSize={13.5}
            value={gcp.projectId}
            onValueChange={gcp.onProjectIdChange}
            placeholder={s.providerGcpProjectPlaceholder}
            disabled={isFetching}
            onEnter={onSubmit}
          />
        </div>

        <div className="flex flex-col gap-1.5">
          <FieldLabel text={s.providerGcpLocationLabel} />
          <StudioTextField
            surface="card"
            height={38}
            fontSize={13.5}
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
                      ? 'studio-badge-active'
                      : 'border-[var(--md-sys-color-outline-variant)] bg-[var(--md-sys-color-surface)] text-[var(--studio-text-secondary)] hover:border-[var(--md-sys-color-outline)]'
                  }`}
                >
                  <span>{preset.value}</span>
                  {preset.recommended && (
                    <span className="text-[10px]">· {s.providerGcpLocationRecommended}</span>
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
  );
}

export const VertexAuthSection: React.FC<VertexAuthSectionProps> = (props) => {
  const { gcp, apiKey, onApiKeyChange, isFetching, onSubmit } = props;

  const drop = useCredentialDrop(props);
  const { s, isDraggingJson, setIsDraggingJson, hintColor, handleDropCredentials } = drop;
  return (
    <div
      onDragOver={(event) => {
        if (gcp.authMode !== 'service_account' || isFetching) return;
        event.preventDefault();
        setIsDraggingJson(true);
      }}
      onDragLeave={() => setIsDraggingJson(false)}
      onDrop={handleDropCredentials}
      className={`flex w-full flex-col gap-3 rounded-xl border px-4 py-3.5 transition-colors ${
        isDraggingJson ? 'border-[var(--md-sys-color-primary)] bg-[var(--studio-badge-active-bg)]' : ''
      }`}
      style={
        isDraggingJson
          ? undefined
          : {
              backgroundColor:
                'color-mix(in srgb, var(--md-sys-color-surface-variant, #F1F5F9) 28%, var(--md-sys-color-surface, #FFFFFF))',
              borderColor:
                'color-mix(in srgb, var(--md-sys-color-outline-variant, #CBD5E1) 65%, transparent)',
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
          {renderCredentialFile(props, drop)}
          <VertexProjectFields {...props} />
        </>
      ) : (
        <div className="flex flex-col gap-1.5">
          <FieldLabel text={s.providerApiKeyLabel} />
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
        </div>
      )}
    </div>
  );
};
