import React, { useEffect, useState } from 'react';
import { ExternalLink, Globe, SlidersHorizontal, Sparkles } from 'lucide-react';
import type { BrowserLaunchTarget } from '../../../types/ipc';
import { useTranslation } from '../../../i18n';
import { useBrowserProfileStore } from '../../../stores/useBrowserProfileStore';
import { notify } from '../../../stores/useNotificationStore';
import { readErrorMessage } from '../../../utils/errorMessage';
import { SettingsPanel, SettingRow } from '../../../components/ui/SettingRow';
import { StudioButton } from '../../../components/ui/StudioButton';
import { StudioTooltip } from '../../../components/ui/StudioTooltip';
import { BrowserTargetPicker } from '../../../components/browser/BrowserTargetPicker';
import { BrowserProfilesDialog } from '../../../components/browser/BrowserProfilesDialog';
import { BrowserLaunchUrlsBar } from '../../../components/browser/BrowserLaunchUrlsBar';
import { copyBrowserAiSetupPrompt } from '../../../components/browser/BrowserDialogChrome';
import { SYSTEM_DEFAULT_TARGET } from '../../../domain/browser/targetDisplay';

/** 常规设置页「外部链接与浏览器」面板：全局默认目标 + 测试打开 + Profile 管理入口。 */
export const ExternalBrowserSettingsCard: React.FC = () => {
  const { s, t, language } = useTranslation();
  const snapshot = useBrowserProfileStore((st) => st.snapshot);
  const ensureLoaded = useBrowserProfileStore((st) => st.ensureLoaded);
  const setDefaultTarget = useBrowserProfileStore((st) => st.setDefaultTarget);
  const launchBrowserSession = useBrowserProfileStore((st) => st.launchBrowserSession);
  const [manageOpen, setManageOpen] = useState(false);

  useEffect(() => {
    void ensureLoaded();
  }, [ensureLoaded]);

  const currentDefault = snapshot?.default_target ?? SYSTEM_DEFAULT_TARGET;
  const managedCount = snapshot?.managed_profiles.length ?? 0;
  const systemCount = snapshot?.system_profiles.length ?? 0;

  const handleSelectDefault = async (target: BrowserLaunchTarget) => {
    try {
      await setDefaultTarget(target);
      notify.success(s.browserToastDefaultSaved);
    } catch (err: unknown) {
      notify.error(t('browserToastActionFailed', { error: readErrorMessage(err) || s.commonUnknownError }));
    }
  };

  return (
    <>
      <SettingsPanel
        title={s.browserSettingsPanelTitle}
        subtitle={s.browserSettingsPanelSubtitle}
        icon={<Globe size={15} />}
        trailing={
          <div className="flex flex-wrap items-center gap-1.5">
            <StudioTooltip text={s.browserAiAssistTooltip}>
              <StudioButton
                type="button"
                variant="tonal"
                size="sm"
                icon={<Sparkles size={13} />}
                onClick={() => void copyBrowserAiSetupPrompt(language === 'en-US', s.browserAiAssistCopied)}
              >
                {s.browserAiAssistBtn}
              </StudioButton>
            </StudioTooltip>
            <StudioButton
              type="button"
              variant="neutral"
              size="sm"
              icon={<SlidersHorizontal size={13} />}
              onClick={() => setManageOpen(true)}
            >
              <span>{s.browserSettingsManageBtn}</span>
              {snapshot && (
                <span className="ml-1 font-mono text-[10.5px] font-normal text-[var(--studio-text-muted)]">
                  {t('browserSettingsManageSummary', { managed: managedCount, system: systemCount })}
                </span>
              )}
            </StudioButton>
          </div>
        }
        bodyClassName="gap-3 p-4 sm:p-5"
      >
        <SettingRow
          icon={<Globe size={16} />}
          title={s.browserSettingsDefaultLabel}
          description={s.browserSettingsDefaultDesc}
        >
          <div className="flex flex-wrap items-center gap-2">
            <BrowserTargetPicker
              snapshot={snapshot}
              value={currentDefault}
              onChange={(target) => void handleSelectDefault(target)}
              size="sm"
              align="right"
              className="w-[240px]"
            />
            <StudioButton
              type="button"
              variant="outlined"
              size="sm"
              icon={<ExternalLink size={13} />}
              onClick={() => void launchBrowserSession({ overrideTarget: currentDefault })}
            >
              {s.browserSettingsTestOpen}
            </StudioButton>
          </div>
        </SettingRow>
        <BrowserLaunchUrlsBar />
      </SettingsPanel>

      {manageOpen && <BrowserProfilesDialog onClose={() => setManageOpen(false)} />}
    </>
  );
};
