import React, { useCallback, useEffect, useState } from 'react';
import {
  BookOpen,
  Bot,
  Check,
  Copy,
  ExternalLink,
  Settings2,
  Sparkles,
  Star,
} from 'lucide-react';
import { isMyGo } from 'mygo-runtime';
import type { LocalControlInfo } from '../../types/ipc';
import { StudioApi } from '../../ipc/bindings';
import { useTranslation } from '../../i18n';
import { notify } from '../../stores/useNotificationStore';
import { copyTextToClipboard } from '../../utils/clipboard';
import { readErrorMessage } from '../../utils/errorMessage';
import { StudioBrandMark } from '../ui/StudioBrandMark';
import { StudioButton } from '../ui/StudioButton';
import { StudioDialogScaffold } from '../ui/StudioDialogScaffold';

const DEFAULT_REPO_URL = 'https://github.com/yuzhiqiang1993/antigravity-studio';
const DEFAULT_GUIDE_URL = 'https://yuzhiqiang1993.github.io/antigravity-studio/';

export interface WelcomeGuideDialogProps {
  onDismiss: () => void;
  onOpenSettings: () => void;
}

function deriveGuideURL(repoURL: string): string {
  const trimmed = repoURL.trim().replace(/\/+$/, '');
  const match = trimmed.match(/^https?:\/\/github\.com\/([^/]+)\/([^/]+)$/i);
  if (match) {
    return `https://${match[1].toLowerCase()}.github.io/${match[2]}/`;
  }
  return DEFAULT_GUIDE_URL;
}

function useWelcomeGuideData() {
  const { t, s, language } = useTranslation();
  const [controlInfo, setControlInfo] = useState<LocalControlInfo | null>(null);
  const [repoURL, setRepoURL] = useState(DEFAULT_REPO_URL);
  const [installing, setInstalling] = useState(false);

  const load = useCallback(async () => {
    if (!isMyGo()) return;
    try {
      const [ctrl, appInfo] = await Promise.all([
        StudioApi.getLocalControlInfo(),
        StudioApi.getAppInfo(),
      ]);
      setControlInfo(ctrl);
      if (appInfo?.repo_url) setRepoURL(appInfo.repo_url);
    } catch (err) {
      console.warn('[WelcomeGuide] load failed:', err);
    }
  }, []);

  useEffect(() => {
    void load();
  }, [load, language]);

  const handleOneClickSetup = useCallback(async () => {
    if (!isMyGo() || installing) return;
    setInstalling(true);
    try {
      await StudioApi.installLocalControlCLI();
      const next = await StudioApi.installLocalControlSkills([]);
      setControlInfo(next);
      notify.success(s.welcomeAiSetupSuccess);
    } catch (err) {
      notify.error(t('welcomeAiSetupFailed', { error: readErrorMessage(err) || String(err) }));
    } finally {
      setInstalling(false);
    }
  }, [installing, s.welcomeAiSetupSuccess, t]);

  return {
    controlInfo,
    repoURL,
    guideURL: deriveGuideURL(repoURL),
    installing,
    handleOneClickSetup,
  };
}

export const WelcomeGuideDialog: React.FC<WelcomeGuideDialogProps> = ({
  onDismiss,
  onOpenSettings,
}) => {
  const { s } = useTranslation();
  const { controlInfo, repoURL, guideURL, installing, handleOneClickSetup } = useWelcomeGuideData();

  return (
    <StudioDialogScaffold
      title={s.welcomeGuideTitle}
      subtitle={s.welcomeGuideSubtitle}
      icon={<StudioBrandMark className="h-6 w-6" ariaLabel="Antigravity Studio" />}
      maxWidth={580}
      onDismiss={onDismiss}
      actionsClassName="justify-between"
      actions={
        <>
          <span className="text-[11px] text-[var(--md-sys-color-on-surface-variant)]">
            {s.welcomeFooterHint}
          </span>
          <StudioButton variant="primary" size="sm" onClick={onDismiss}>
            {s.welcomeStartBtn}
          </StudioButton>
        </>
      }
    >
      <div className="flex flex-col gap-3.5 pt-1">
        <WelcomeAISetupCard
          info={controlInfo}
          installing={installing}
          onOneClickSetup={handleOneClickSetup}
          onOpenSettings={() => {
            onDismiss();
            onOpenSettings();
          }}
        />
        <WelcomeDocsCard guideURL={guideURL} />
        <WelcomeStarBanner repoURL={repoURL} />
      </div>
    </StudioDialogScaffold>
  );
};

interface WelcomeAISetupCardProps {
  info: LocalControlInfo | null;
  installing: boolean;
  onOneClickSetup: () => Promise<void>;
  onOpenSettings: () => void;
}

const WelcomeAISetupCard: React.FC<WelcomeAISetupCardProps> = ({
  info,
  installing,
  onOneClickSetup,
  onOpenSettings,
}) => {
  const { s, t } = useTranslation();
  const targets = (info?.skill_targets ?? []).filter((item) => item.detected || item.installed);
  const installedCount = targets.filter((item) => item.installed).length;
  const totalCount = Math.max(targets.length, 1);
  const isReady = Boolean(info?.cli_installed && installedCount > 0);
  const templates = info?.prompt_templates ?? [];

  return (
    <div
      className="rounded-2xl border p-4"
      style={{
        borderColor: 'color-mix(in srgb, var(--md-sys-color-primary) 28%, var(--md-sys-color-outline-variant))',
        backgroundColor: 'color-mix(in srgb, var(--md-sys-color-primary) 5%, var(--md-sys-color-surface))',
      }}
    >
      <div className="flex items-start justify-between gap-3">
        <div className="flex items-start gap-2.5">
          <span
            className="mt-0.5 flex h-8 w-8 shrink-0 items-center justify-center rounded-xl"
            style={{
              backgroundColor: 'color-mix(in srgb, var(--md-sys-color-primary) 14%, transparent)',
              color: 'var(--md-sys-color-primary)',
            }}
          >
            <Bot size={17} />
          </span>
          <div className="min-w-0">
            <div className="flex items-center gap-2">
              <h3 className="text-[13px] font-semibold text-[var(--md-sys-color-on-surface)]">
                {s.welcomeAiSectionTitle}
              </h3>
              <span
                className="rounded-full px-2 py-0.5 text-[10px] font-semibold"
                style={{
                  backgroundColor: 'var(--md-sys-color-primary-container)',
                  color: 'var(--md-sys-color-on-primary-container)',
                }}
              >
                {s.welcomeAiSectionBadge}
              </span>
            </div>
            <p className="mt-1 text-[11.5px] leading-relaxed text-[var(--md-sys-color-on-surface-variant)]">
              {s.welcomeAiSectionDesc}
            </p>
          </div>
        </div>
      </div>

      <div className="mt-3 flex flex-wrap items-center gap-2 pl-[42px]">
        <StudioButton
          size="xs"
          variant={isReady ? 'outlined' : 'primary'}
          loading={installing}
          disabled={!isMyGo()}
          icon={isReady ? <Check size={13} /> : <Sparkles size={13} />}
          onClick={() => void onOneClickSetup()}
        >
          {isReady
            ? t('welcomeAiSetupReady', { installed: installedCount, total: totalCount })
            : s.welcomeAiSetupBtn}
        </StudioButton>
        {info?.mcp_config_json && (
          <StudioButton
            size="xs"
            variant="outlined"
            icon={<Copy size={12} />}
            onClick={() => void copyTextToClipboard(info.mcp_config_json, s.localControlMcpCopied)}
          >
            {s.welcomeAiCopyMcp}
          </StudioButton>
        )}
        <button
          type="button"
          onClick={onOpenSettings}
          className="ml-auto inline-flex cursor-pointer items-center gap-1 text-[11px] font-medium text-[var(--md-sys-color-on-surface-variant)] transition-colors hover:text-[var(--md-sys-color-primary)]"
        >
          <Settings2 size={12} />
          {s.welcomeAiOpenSettings}
        </button>
      </div>

      {templates.length > 0 && (
        <div className="mt-3 border-t border-[var(--md-sys-color-outline-variant)]/50 pt-3 pl-[42px]">
          <p className="mb-2 text-[11px] text-[var(--md-sys-color-on-surface-variant)]">
            {s.welcomeAiPromptHint}
          </p>
          <div className="flex flex-wrap gap-1.5">
            {templates.map((tpl) => (
              <StudioButton
                key={tpl.id}
                size="xs"
                variant="neutral"
                icon={<Copy size={11} />}
                onClick={() =>
                  void copyTextToClipboard(
                    tpl.prompt,
                    t('localControlPromptCopied', { title: tpl.title }),
                  )
                }
              >
                {tpl.title}
              </StudioButton>
            ))}
          </div>
        </div>
      )}
    </div>
  );
};

const WelcomeDocsCard: React.FC<{ guideURL: string }> = ({ guideURL }) => {
  const { s } = useTranslation();
  return (
    <button
      type="button"
      onClick={() => void StudioApi.openExternalURL(guideURL)}
      className="group flex w-full cursor-pointer items-center justify-between gap-3 rounded-2xl border border-[var(--md-sys-color-outline-variant)]/80 bg-[var(--md-sys-color-surface)] px-4 py-3 text-left transition-colors hover:border-[var(--md-sys-color-primary)]/45 hover:bg-[var(--md-sys-color-surface-container-low)]"
    >
      <div className="flex min-w-0 items-center gap-3">
        <span
          className="flex h-8 w-8 shrink-0 items-center justify-center rounded-xl"
          style={{
            backgroundColor: 'var(--md-sys-color-surface-container)',
            color: 'var(--md-sys-color-primary)',
          }}
        >
          <BookOpen size={16} />
        </span>
        <div className="min-w-0">
          <div className="text-[13px] font-semibold text-[var(--md-sys-color-on-surface)]">
            {s.welcomeDocsTitle}
          </div>
          <div className="mt-0.5 text-[11px] leading-snug text-[var(--md-sys-color-on-surface-variant)]">
            {s.welcomeDocsDesc}
          </div>
        </div>
      </div>
      <span className="inline-flex shrink-0 items-center gap-1 text-xs font-medium text-[var(--md-sys-color-primary)]">
        {s.welcomeDocsOpen}
        <ExternalLink size={12} />
      </span>
    </button>
  );
};

const WelcomeStarBanner: React.FC<{ repoURL: string }> = ({ repoURL }) => {
  const { s } = useTranslation();
  return (
    <div
      className="flex items-center justify-between gap-3 rounded-2xl border px-4 py-2.5"
      style={{
        borderColor: 'color-mix(in srgb, var(--md-sys-color-outline-variant) 70%, transparent)',
        backgroundColor: 'var(--md-sys-color-surface-container-low)',
      }}
    >
      <p className="text-[11.5px] leading-relaxed text-[var(--md-sys-color-on-surface-variant)]">
        {s.welcomeStarHint}
      </p>
      <StudioButton
        size="xs"
        variant="tonal"
        className="shrink-0"
        icon={<Star size={12} />}
        onClick={() => void StudioApi.openExternalURL(repoURL)}
      >
        {s.welcomeStarBtn}
      </StudioButton>
    </div>
  );
};
