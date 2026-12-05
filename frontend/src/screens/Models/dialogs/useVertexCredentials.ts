import { useCallback, useEffect } from 'react';
import { StudioApi } from '../../../ipc/bindings';
import type { Provider } from '../../../domain/model/types';
import { parseServiceAccountJson } from '../lib/serviceAccountParser';
import type { GoogleCloudFieldsProps, VertexAuthMode } from './ProviderConnectionStep';

export interface VertexCredentialsDraftFields {
  credentialsFile: string;
  droppedCredentialsJson: string;
  inlineServiceAccountEmail: string | null;
  serviceAccountEmail: string | null;
  credentialsError: string | null;
  fileRead: symbol | null;
  autoProjectId: string;
  vertexAuthMode: VertexAuthMode;
  gcpProjectId: string;
  gcpLocation: string;
}

interface VertexCredentialsParams {
  initialProvider: Provider | null;
  draft: VertexCredentialsDraftFields;
  patchDraft: (patch: Partial<VertexCredentialsDraftFields>, markDirty?: boolean, expectedRead?: symbol) => void;
  setFetchError: (err: string | null) => void;
  dialogTitle: string;
  invalidFileMessage: string;
}

const clearInspection = { serviceAccountEmail: null, credentialsError: null };
const clearFile = { credentialsFile: '', droppedCredentialsJson: '', inlineServiceAccountEmail: null, ...clearInspection };

export function useVertexCredentials(params: VertexCredentialsParams): GoogleCloudFieldsProps {
  const { initialProvider, draft, patchDraft, setFetchError, dialogTitle } = params;
  // Compare the read ticket in the reducer, including error/inspection/project updates.
  // Neither an incomplete address nor an A → B → A edit is a reliable identity.
  const beginRead = useCallback(() => {
    const ticket = Symbol();
    patchDraft({ fileRead: ticket });
    return ticket;
  }, [patchDraft]);

  const inspectPath = useCallback(async (path: string, fillProject: boolean) => {
    const ticket = beginRead();
    if (!path.trim()) return patchDraft(clearInspection, false, ticket);
    try {
      const info = await StudioApi.inspectGoogleCredentialsFile(path.trim());
      patchDraft({ serviceAccountEmail: info?.client_email || null, credentialsError: null,
        ...(fillProject ? { autoProjectId: info?.project_id || '' } : {}) }, false, ticket);
    } catch (err) {
      patchDraft({ serviceAccountEmail: null, credentialsError: String(err instanceof Error ? err.message : err) }, false, ticket);
    }
  }, [beginRead, patchDraft]);

  useEffect(() => {
    if (initialProvider?.credentials_file) void inspectPath(initialProvider.credentials_file, false);
  }, [initialProvider?.credentials_file, inspectPath]);

  const pickFile = async () => {
    const ticket = beginRead();
    try {
      const info = await StudioApi.selectGoogleCredentialsFile(dialogTitle);
      if (info) patchDraft({ ...clearFile, credentialsFile: info.path,
        serviceAccountEmail: info.client_email || null, autoProjectId: info.project_id || '' }, true, ticket);
    } catch (err) {
      patchDraft({ serviceAccountEmail: null, credentialsError: String(err instanceof Error ? err.message : err) }, false, ticket);
    }
  };

  const dropFile = async (file: File) => {
    const ticket = beginRead();
    try {
      const json = (await file.text()).trim();
      const parsed = parseServiceAccountJson(json);
      if (!parsed) {
        patchDraft({ credentialsError: params.invalidFileMessage }, false, ticket);
        return;
      }
      patchDraft({ ...clearFile, droppedCredentialsJson: json, inlineServiceAccountEmail: parsed.clientEmail,
        autoProjectId: parsed.projectId || '' }, true, ticket);
    } catch (err) {
      patchDraft({ credentialsError: String(err instanceof Error ? err.message : err) }, false, ticket);
    }
  };

  return {
    authMode: draft.vertexAuthMode,
    onAuthModeChange: (vertexAuthMode) => { patchDraft({ vertexAuthMode }, true); setFetchError(null); },
    credentialsFile: draft.credentialsFile,
    onCredentialsFileChange: (credentialsFile) => patchDraft({ ...clearFile, credentialsFile }, true),
    onCredentialsFileBlur: (path) => inspectPath(path, true),
    onPickCredentialsFile: pickFile,
    onDropCredentialsFile: dropFile,
    onClearCredentials: () => patchDraft(clearFile, true),
    serviceAccountEmail: draft.serviceAccountEmail,
    inlineServiceAccountEmail: draft.inlineServiceAccountEmail,
    credentialsError: draft.credentialsError,
    projectId: draft.gcpProjectId,
    onProjectIdChange: (gcpProjectId) => patchDraft({ gcpProjectId, autoProjectId: '' }, true),
    location: draft.gcpLocation,
    onLocationChange: (gcpLocation) => patchDraft({ gcpLocation }, true),
  };
}
