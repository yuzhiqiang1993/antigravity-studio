import { useCallback, useEffect, useRef, useState } from 'react';
import { StudioApi } from '../../../ipc/bindings';
import { isVertexProvider } from '../../../domain/model/providerUtils';
import type { Provider, ProviderProtocol } from '../../../domain/model/types';
import { parseServiceAccountJson } from '../serviceAccountParser';
import type { GoogleCloudFieldsProps, VertexAuthMode } from './ProviderConnectionStep';

export interface VertexCredentialsDraftFields {
  baseUrl: string;
  protocol: ProviderProtocol;
  apiKey: string;
  credentialsFile: string;
  droppedCredentialsJson: string;
  inlineServiceAccountEmail: string | null;
  vertexAuthMode: VertexAuthMode;
  gcpProjectId: string;
  gcpLocation: string;
}

interface VertexCredentialsParams {
  initialProvider: Provider | null;
  draft: VertexCredentialsDraftFields;
  patchDraft: (patch: Partial<VertexCredentialsDraftFields>, markDirty?: boolean) => void;
  setFetchError: (err: string | null) => void;
  dialogTitle: string;
}

function useCredentialInspection(params: VertexCredentialsParams) {
  const { initialProvider, patchDraft } = params;

  const { gcpProjectId } = params.draft;
  const [serviceAccountEmail, setServiceAccountEmail] = useState<string | null>(null);
  const [credentialsError, setCredentialsError] = useState<string | null>(null);
  const autoFilledProjectRef = useRef<string>('');
  const gcpProjectIdRef = useRef(gcpProjectId);
  gcpProjectIdRef.current = gcpProjectId;

  const autoFillProjectId = useCallback(
    (projectId?: string) => {
      if (!projectId) return;
      const trimmed = gcpProjectIdRef.current.trim();
      if (trimmed === '' || trimmed === autoFilledProjectRef.current) {
        autoFilledProjectRef.current = projectId;
        patchDraft({ gcpProjectId: projectId }, false);
      }
    },
    [patchDraft],
  );

  const applyCredentialsInfo = useCallback(
    (
      info: { path?: string; project_id?: string; client_email?: string } | null,
      autoFillProject: boolean,
    ) => {
      if (!info) return;
      setServiceAccountEmail(info.client_email || null);
      setCredentialsError(null);
      if (autoFillProject) {
        autoFillProjectId(info.project_id);
      }
    },
    [autoFillProjectId],
  );

  const inspectCredentialsPath = useCallback(
    async (rawPath: string, autoFillProject: boolean) => {
      const trimmed = rawPath.trim();
      if (!trimmed) {
        setServiceAccountEmail(null);
        setCredentialsError(null);
        return;
      }
      try {
        const info = await StudioApi.inspectGoogleCredentialsFile(trimmed);
        applyCredentialsInfo(info, autoFillProject);
      } catch (err: any) {
        setServiceAccountEmail(null);
        setCredentialsError(err?.message || String(err) || '凭据文件无效');
      }
    },
    [applyCredentialsInfo],
  );

  useEffect(() => {
    if (initialProvider?.credentials_file) {
      void inspectCredentialsPath(initialProvider.credentials_file, false);
    }
  }, [initialProvider?.credentials_file, inspectCredentialsPath]);

  return {
    serviceAccountEmail, setServiceAccountEmail, credentialsError, setCredentialsError,
    autoFillProjectId, applyCredentialsInfo, inspectCredentialsPath,
  };
}

function useCredentialInputs(
  params: VertexCredentialsParams,
  inspection: ReturnType<typeof useCredentialInspection>,
) {
  const { patchDraft, dialogTitle } = params;
  const { setServiceAccountEmail, setCredentialsError, autoFillProjectId, applyCredentialsInfo } = inspection;

  const handlePickCredentialsFile = useCallback(async () => {
    try {
      const info = await StudioApi.selectGoogleCredentialsFile(dialogTitle);
      if (!info) return;
      patchDraft(
        {
          credentialsFile: info.path,
          droppedCredentialsJson: '',
          inlineServiceAccountEmail: null,
        },
        true,
      );
      applyCredentialsInfo(info, true);
    } catch (err: any) {
      setServiceAccountEmail(null);
      setCredentialsError(err?.message || String(err) || '读取凭据文件失败');
    }
  }, [dialogTitle, patchDraft, applyCredentialsInfo]);

  const handleDropCredentialsJson = useCallback(
    (rawJson: string) => {
      const parsed = parseServiceAccountJson(rawJson);
      if (!parsed) {
        patchDraft({ inlineServiceAccountEmail: null }, false);
        setCredentialsError('无法识别该 JSON 文件：请确认包含 Google 服务账号的 client_email 与 private_key');
        return;
      }
      patchDraft(
        {
          credentialsFile: '',
          droppedCredentialsJson: rawJson.trim(),
          inlineServiceAccountEmail: parsed.clientEmail,
        },
        true,
      );
      setServiceAccountEmail(null);
      setCredentialsError(null);
      autoFillProjectId(parsed.projectId);
    },
    [patchDraft, autoFillProjectId],
  );

  const handleClearCredentials = useCallback(() => {
    patchDraft(
      {
        credentialsFile: '',
        droppedCredentialsJson: '',
        inlineServiceAccountEmail: null,
      },
      true,
    );
    setServiceAccountEmail(null);
    setCredentialsError(null);
  }, [patchDraft]);

  return { handlePickCredentialsFile, handleDropCredentialsJson, handleClearCredentials };
}

export function useVertexCredentials(params: VertexCredentialsParams) {
  const { draft, patchDraft, setFetchError } = params;

  const {
    baseUrl,
    protocol,
    apiKey,
    credentialsFile,
    droppedCredentialsJson,
    inlineServiceAccountEmail,
    vertexAuthMode,
    gcpProjectId,
    gcpLocation,
  } = draft;
  const inspection = useCredentialInspection(params);
  const {
    serviceAccountEmail, setServiceAccountEmail, credentialsError, setCredentialsError,
    inspectCredentialsPath,
  } = inspection;
  const inputs = useCredentialInputs(params, inspection);
  const { handlePickCredentialsFile, handleDropCredentialsJson, handleClearCredentials } = inputs;
  const isVertex = isVertexProvider(baseUrl, protocol);
  const resolvedCredentialsFile =
    isVertex && vertexAuthMode === 'api_key' ? '' : credentialsFile.trim();
  const resolvedApiKey =
    isVertex && vertexAuthMode === 'service_account'
      ? (resolvedCredentialsFile ? '' : droppedCredentialsJson.trim())
      : apiKey.trim();

  const gcpProps: GoogleCloudFieldsProps = {
    authMode: vertexAuthMode,
    onAuthModeChange: (mode) => {
      patchDraft({ vertexAuthMode: mode }, true);
      setFetchError(null);
    },
    credentialsFile,
    onCredentialsFileChange: (val) => {
      if (val.trim()) {
        patchDraft(
          {
            credentialsFile: val,
            droppedCredentialsJson: '',
            inlineServiceAccountEmail: null,
          },
          true,
        );
      } else {
        patchDraft({ credentialsFile: val }, true);
        setServiceAccountEmail(null);
        setCredentialsError(null);
      }
    },
    onCredentialsFileBlur: (val) => {
      void inspectCredentialsPath(val, true);
    },
    onPickCredentialsFile: handlePickCredentialsFile,
    onDropCredentialsJson: handleDropCredentialsJson,
    onClearCredentials: handleClearCredentials,
    serviceAccountEmail,
    inlineServiceAccountEmail,
    credentialsError,
    projectId: gcpProjectId,
    onProjectIdChange: (val) => patchDraft({ gcpProjectId: val }, true),
    location: gcpLocation,
    onLocationChange: (val) => patchDraft({ gcpLocation: val }, true),
  };

  return {
    resolvedCredentialsFile,
    resolvedApiKey,
    gcpProps,
  };
}
