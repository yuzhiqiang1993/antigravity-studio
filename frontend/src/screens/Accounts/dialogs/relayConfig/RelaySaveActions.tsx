import { StudioButton } from '../../../../components/StudioButton';
import { useTranslation } from '../../../../i18n';
import type { useRelayDraftSave } from './useRelayDraft';

interface RelaySaveActionsProps {
  actions: ReturnType<typeof useRelayDraftSave>;
  saveError: string;
  modelDispatchMissingRules: boolean;
  baseRevision: number | null;
  configRevision: number | null;
}

export function RelaySaveActions({ actions, saveError, modelDispatchMissingRules, baseRevision, configRevision }: RelaySaveActionsProps) {
  const { saving, refresh, close, save } = actions;
  const { t } = useTranslation();
  return (
    <div className="flex w-full flex-col gap-2">
      {(saveError || modelDispatchMissingRules || baseRevision !== configRevision) && (
        <p role="alert" className="break-words text-xs text-[var(--md-sys-color-error)]">
          {saveError ||
            (modelDispatchMissingRules
              ? t('relayDialogDispatchRulesRequiredWarning')
              : t('accountsRelayConfigStale'))}
        </p>
      )}
      <div className="flex items-center justify-end gap-2.5">
        {(saveError || baseRevision !== configRevision || baseRevision === null) && (
          <StudioButton type="button" variant="outlined" size="sm" disabled={saving} onClick={refresh}>
            {t('accountsRelayConfigRefreshDraft')}
          </StudioButton>
        )}
        <StudioButton
          type="button"
          variant="outlined"
          size="sm"
          onClick={close}
          disabled={saving}
        >
          {t('commonCancel' as never) || '取消'}
        </StudioButton>
        <StudioButton
          type="button"
          size="sm"
          loading={saving}
          disabled={baseRevision === null || modelDispatchMissingRules}
          onClick={save}
        >
          {t('commonSave' as never) || '保存策略'}
        </StudioButton>
      </div>
    </div>
  );
}
