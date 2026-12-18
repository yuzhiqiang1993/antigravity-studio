import React, { useCallback, useEffect, useRef, useState } from 'react';
import { Check, Copy, ExternalLink, Sparkles, Star, X } from 'lucide-react';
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
}

interface CapabilityItem {
  id: string;
  title: string;
  desc: string;
  ready: boolean;
}

function deriveGuideURL(repoURL: string): string {
  const trimmed = repoURL.trim().replace(/\/+$/, '');
  const match = trimmed.match(/^https?:\/\/github\.com\/([^/]+)\/([^/]+)$/i);
  if (match) {
    return `https://${match[1].toLowerCase()}.github.io/${match[2]}/`;
  }
  return DEFAULT_GUIDE_URL;
}

function fallbackUniversalPrompt(isEnglish: boolean): string {
  if (isEnglish) {
    return 'I have Antigravity Studio installed locally. Run `studioctl --help` and `studioctl status --json` first to learn its commands and current state, then ask what I want to do (sign in, connect hosts, enable HUD, add BYOK models, or troubleshoot) and handle it for me. Ask before restarting any editor.';
  }
  return '我本机装了 Antigravity Studio。请先运行 `studioctl --help` 和 `studioctl status --json` 熟悉命令与当前状态，再问我想做什么（登录账号、接入客户端、开界面增强、加第三方模型或排查报错等），按我的需求直接帮我操作；涉及重启编辑器前先问我。';
}

function renderPromptText(text: string): React.ReactNode {
  return text.split(/(`[^`]+`)/g).map((part, index) => {
    if (part.startsWith('`') && part.endsWith('`') && part.length > 2) {
      return (
        <code
          key={index}
          className="inline-block whitespace-nowrap rounded-md px-1.5 py-0.5 font-mono text-[12.5px] font-medium"
          style={{
            backgroundColor: 'var(--md-sys-color-primary-container)',
            color: 'var(--md-sys-color-on-primary-container)',
          }}
        >
          {part.slice(1, -1)}
        </code>
      );
    }
    return <React.Fragment key={index}>{part}</React.Fragment>;
  });
}

function useWelcomeGuideState() {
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
      // 本地控制默认常开，若旧配置曾手动关闭过，在此自动恢复开启，免去用户手动勾选。
      if (ctrl && !ctrl.enabled) {
        const enabledCtrl = await StudioApi.setLocalControlEnabled(true);
        setControlInfo(enabledCtrl);
      } else {
        setControlInfo(ctrl);
      }
      if (appInfo?.repo_url) setRepoURL(appInfo.repo_url);
    } catch (err) {
      console.warn('[WelcomeGuide] load failed:', err);
    }
  }, []);

  useEffect(() => {
    void load();
  }, [load, language]);

  const handleOneClickInstall = useCallback(async () => {
    if (!isMyGo() || installing) return;
    setInstalling(true);
    try {
      await StudioApi.installLocalControlCLI();
      const next = await StudioApi.installLocalControlSkills([]);
      setControlInfo(next);
      notify.success(s.welcomeAiSetupSuccess);
    } catch (err) {
      notify.error(t('welcomeAiActionFailed', { error: readErrorMessage(err) || String(err) }));
    } finally {
      setInstalling(false);
    }
  }, [installing, s.welcomeAiSetupSuccess, t]);

  const targets = controlInfo?.skill_targets ?? [];
  const cliInstalled = Boolean(controlInfo?.cli_installed);
  const skillInstalled = targets.some((item) => item.installed);
  const capabilities: CapabilityItem[] = [
    {
      id: 'cli',
      title: s.welcomeCapCliTitle,
      desc: s.welcomeCapCliDesc,
      ready: cliInstalled,
    },
    {
      id: 'mcp',
      title: s.welcomeCapMcpTitle,
      desc: s.welcomeCapMcpDesc,
      ready: cliInstalled,
    },
    {
      id: 'skill',
      title: s.welcomeCapSkillTitle,
      desc: s.welcomeCapSkillDesc,
      ready: skillInstalled,
    },
  ];
  const isReady = cliInstalled && skillInstalled;
  const universalTemplate =
    controlInfo?.prompt_templates?.find((item) => item.id === 'universal') ??
    controlInfo?.prompt_templates?.[0];
  const universalPrompt = universalTemplate?.prompt || fallbackUniversalPrompt(language === 'en-US');

  return {
    controlInfo,
    repoURL,
    guideURL: deriveGuideURL(repoURL),
    installing,
    isReady,
    capabilities,
    universalPrompt,
    handleOneClickInstall,
  };
}

export const WelcomeGuideDialog: React.FC<WelcomeGuideDialogProps> = ({ onDismiss }) => {
  const { s } = useTranslation();
  const state = useWelcomeGuideState();

  return (
    <StudioDialogScaffold
      bare
      title={s.welcomeGuideTitle}
      maxWidth={776}
      onDismiss={onDismiss}
      cardStyle={{ backgroundColor: 'var(--md-sys-color-surface)' }}
    >
      <WelcomeHeader onDismiss={onDismiss} />

      <div className="grid grid-cols-1 gap-5 px-8 pt-2 pb-6 sm:grid-cols-[276px_1fr]">
        <WelcomeInstallColumn
          isReady={state.isReady}
          installing={state.installing}
          capabilities={state.capabilities}
          mcpConfigJSON={state.controlInfo?.mcp_config_json ?? ''}
          guideURL={state.guideURL}
          onInstall={() => void state.handleOneClickInstall()}
        />
        <WelcomePromptCard prompt={state.universalPrompt} />
      </div>

      <WelcomeFooter repoURL={state.repoURL} onDismiss={onDismiss} />
    </StudioDialogScaffold>
  );
};

const WelcomeHeader: React.FC<{ onDismiss: () => void }> = ({ onDismiss }) => {
  const { s } = useTranslation();

  return (
    <header className="flex items-start justify-between gap-4 px-8 pt-6 pb-4">
      <div className="flex items-center gap-3.5">
        <StudioBrandMark className="h-9 w-9 shrink-0" ariaLabel="Antigravity Studio" />
        <div className="min-w-0">
          <h2 className="text-[19px] font-bold tracking-[-0.02em] leading-snug text-[var(--md-sys-color-on-surface)]">
            {s.welcomeGuideTitle}
          </h2>
          <p className="mt-0.5 text-[13px] leading-snug text-[var(--md-sys-color-on-surface-variant)]">
            {s.welcomeGuideTag}
          </p>
        </div>
      </div>

      <button
        type="button"
        onClick={onDismiss}
        aria-label={s.commonClose}
        className="-mr-1.5 -mt-0.5 flex h-8 w-8 shrink-0 cursor-pointer items-center justify-center rounded-full text-[var(--md-sys-color-on-surface-variant)] transition-colors hover:bg-[var(--md-sys-color-surface-container)] hover:text-[var(--md-sys-color-on-surface)]"
      >
        <X size={17} />
      </button>
    </header>
  );
};

interface WelcomeInstallColumnProps {
  isReady: boolean;
  installing: boolean;
  capabilities: CapabilityItem[];
  mcpConfigJSON: string;
  guideURL: string;
  onInstall: () => void;
}

const WelcomeInstallColumn: React.FC<WelcomeInstallColumnProps> = ({
  isReady,
  installing,
  capabilities,
  mcpConfigJSON,
  guideURL,
  onInstall,
}) => {
  const { s } = useTranslation();

  return (
    <section
      className="flex flex-col justify-between gap-4 rounded-2xl p-5"
      style={{ backgroundColor: 'var(--md-sys-color-surface-container-low)' }}
    >
      <div>
        <div className="flex items-center gap-2">
          <StepBadge index={1} done={isReady} />
          <h3 className="text-[15.5px] font-bold leading-snug text-[var(--md-sys-color-on-surface)]">
            {s.welcomeStep1Title}
          </h3>
        </div>

        <p className="mt-1.5 text-[13px] leading-relaxed text-[var(--md-sys-color-on-surface-variant)]">
          {s.welcomeStep1Desc}
        </p>

        <div className="mt-3.5 space-y-2.5">
          {capabilities.map((cap) => (
            <div key={cap.id} className="flex items-start gap-2">
              {cap.ready ? (
                <Check
                  size={13.5}
                  className="mt-0.5 shrink-0 text-[var(--studio-text-accent)]"
                />
              ) : (
                <span
                  aria-hidden="true"
                  className="mx-1 mt-[7px] h-1.5 w-1.5 shrink-0 rounded-full bg-[var(--md-sys-color-outline)]/65"
                />
              )}
              <div className="min-w-0 leading-snug">
                <div className="text-[13px] font-medium text-[var(--md-sys-color-on-surface)]">
                  {cap.title}
                </div>
                <div className="mt-0.5 text-[12px] text-[var(--md-sys-color-on-surface-variant)]">
                  {cap.desc}
                </div>
              </div>
            </div>
          ))}
        </div>

        <div className="mt-4 flex flex-wrap items-center justify-between gap-2 border-t border-[var(--md-sys-color-outline-variant)]/45 pt-3.5 text-[12.5px]">
          <button
            type="button"
            onClick={() => void StudioApi.openExternalURL(guideURL)}
            className="inline-flex cursor-pointer items-center gap-1.5 font-medium text-[var(--studio-text-accent)] transition-opacity hover:opacity-75"
          >
            <ExternalLink size={12.5} className="shrink-0" />
            <span>{s.welcomeDocsOpen}</span>
          </button>

          {mcpConfigJSON && (
            <button
              type="button"
              onClick={() => void copyTextToClipboard(mcpConfigJSON, s.welcomeAiMcpCopied)}
              className="inline-flex cursor-pointer items-center gap-1.5 font-medium text-[var(--studio-text-accent)] transition-opacity hover:opacity-75"
            >
              <Copy size={12.5} className="shrink-0" />
              <span>{s.welcomeAiCopyMcp}</span>
            </button>
          )}
        </div>
      </div>

      <div className="flex items-center">
        <StudioButton
          className="w-full"
          size="sm"
          variant={isReady ? 'tonal' : 'primary'}
          loading={installing}
          disabled={!isMyGo()}
          icon={isReady ? <Check size={14} /> : <Sparkles size={14} />}
          onClick={onInstall}
        >
          {isReady ? s.welcomeAiSetupReady : s.welcomeAiSetupBtn}
        </StudioButton>
      </div>
    </section>
  );
};

const WelcomePromptCard: React.FC<{ prompt: string }> = ({ prompt }) => {
  const { s } = useTranslation();
  const [copied, setCopied] = useState(false);
  const timerRef = useRef<number | null>(null);

  useEffect(
    () => () => {
      if (timerRef.current !== null) window.clearTimeout(timerRef.current);
    },
    [],
  );

  const handleCopy = useCallback(async () => {
    const ok = await copyTextToClipboard(prompt, s.welcomeAiPromptCopied);
    if (ok) {
      setCopied(true);
      if (timerRef.current !== null) window.clearTimeout(timerRef.current);
      timerRef.current = window.setTimeout(() => {
        setCopied(false);
        timerRef.current = null;
      }, 1800);
    }
  }, [prompt, s.welcomeAiPromptCopied]);

  return (
    <section
      className="flex min-w-0 flex-col justify-between gap-5 rounded-2xl p-5"
      style={{
        backgroundColor: 'var(--md-sys-color-surface-container-low)',
      }}
    >
      <div>
        <div className="flex items-center gap-2">
          <StepBadge index={2} done={false} />
          <h3 className="text-[15.5px] font-bold leading-snug text-[var(--md-sys-color-on-surface)]">
            {s.welcomeStep2Title}
          </h3>
        </div>

        <p className="mt-1.5 text-[13px] leading-relaxed text-[var(--md-sys-color-on-surface-variant)]">
          {s.welcomeStep2Desc}
        </p>

        <div
          className="mt-4 rounded-xl px-4 py-3.5 text-[13.5px] leading-[1.78] text-[var(--md-sys-color-on-surface)] select-text"
          style={{
            backgroundColor: 'var(--md-sys-color-surface)',
            boxShadow: 'inset 0 0 0 1px color-mix(in srgb, var(--md-sys-color-outline-variant) 50%, transparent)',
          }}
        >
          {renderPromptText(prompt)}
        </div>
      </div>

      <div className="flex items-center justify-between gap-3">
        <span className="text-[12px] text-[var(--md-sys-color-on-surface-variant)]">
          {s.welcomeSafeNote}
        </span>
        <StudioButton
          size="sm"
          variant="primary"
          icon={copied ? <Check size={14} /> : <Copy size={14} />}
          onClick={() => void handleCopy()}
        >
          {copied ? s.welcomePromptCopiedBtn : s.welcomePromptCopy}
        </StudioButton>
      </div>
    </section>
  );
};

const StepBadge: React.FC<{ index: number; done: boolean }> = ({ index, done }) => (
  <span
    className="flex h-5.5 w-5.5 shrink-0 items-center justify-center rounded-full text-[12px] font-bold tabular-nums"
    style={{
      backgroundColor: done
        ? 'var(--md-sys-color-primary)'
        : 'var(--md-sys-color-primary-container)',
      color: done
        ? 'var(--md-sys-color-on-primary)'
        : 'var(--md-sys-color-on-primary-container)',
    }}
  >
    {done ? <Check size={12} /> : index}
  </span>
);

interface WelcomeFooterProps {
  repoURL: string;
  onDismiss: () => void;
}

const WelcomeFooter: React.FC<WelcomeFooterProps> = ({ repoURL, onDismiss }) => {
  const { s } = useTranslation();

  return (
    <footer className="flex shrink-0 flex-wrap items-center justify-between gap-3 border-t border-[var(--md-sys-color-outline-variant)]/50 px-8 py-4">
      <div className="flex min-w-0 flex-wrap items-center gap-x-2 gap-y-0.5 text-[13px] text-[var(--md-sys-color-on-surface-variant)]">
        <span className="inline-flex items-center gap-1.5 text-[var(--md-sys-color-on-surface)]">
          <Star size={14} className="shrink-0 text-amber-500" fill="currentColor" />
          <span>{s.welcomeStarDesc}</span>
        </span>
        <span aria-hidden="true" className="opacity-40">·</span>
        <span className="text-[12.5px]">{s.welcomeFooterHint}</span>
      </div>

      <div className="flex shrink-0 items-center gap-2.5">
        <StudioButton
          variant="outlined"
          size="sm"
          icon={<Star size={13} className="text-amber-500" fill="currentColor" />}
          onClick={() => void StudioApi.openExternalURL(repoURL)}
        >
          {s.welcomeStarBtn}
        </StudioButton>

        <StudioButton variant="neutral" size="sm" onClick={onDismiss}>
          {s.welcomeStartBtn}
        </StudioButton>
      </div>
    </footer>
  );
};
