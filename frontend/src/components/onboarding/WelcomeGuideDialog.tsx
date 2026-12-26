import React from 'react';
import { Check, Copy, ExternalLink, RefreshCw, Sparkles, Star, X } from 'lucide-react';
import { isMyGo } from 'mygo-runtime';
import { DEFAULT_GUIDE_URL, projectGuideURL } from '../../domain/update/projectLinks';
import { useCopyFeedback } from '../../hooks/useCopyFeedback';
import { useTranslation } from '../../i18n';
import { StudioApi } from '../../ipc/bindings';
import { copyTextToClipboard } from '../../utils/clipboard';
import { StudioBrandMark } from '../ui/StudioBrandMark';
import { StudioButton } from '../ui/StudioButton';
import { StudioDialogScaffold } from '../ui/StudioDialogScaffold';
import { StudioInlineAlert } from '../ui/StudioInlineAlert';
import { autoSkillTargets, useWelcomeGuide, type WelcomeState } from './useWelcomeGuide';

function fallbackUniversalPrompt(isEnglish: boolean): string {
  if (isEnglish) {
    return 'I have Antigravity Studio installed locally. Start read-only with `studioctl status --json` and `studioctl --help` (or equivalent Studio MCP tools) to check the current setup and commands, tell me what is missing, then ask what I want to do next (connect a client, sign in or check quota, configure isolated multi-account browsers & proxies, add BYOK models, customize the sprite/theme, or troubleshoot) and handle it for me. Change only what I approve and verify the result; confirm restarts, overwrites, paid tests and public posts separately, and never request keys in chat.';
  }
  return '我本机装了 Antigravity Studio。请先只读运行 `studioctl status --json` 和 `studioctl --help`（也可用对应的 Studio MCP 工具）了解当前状态和可用命令，告诉我现在还缺什么，再问我想先做什么（如接入客户端、登录或排查账号额度、配置多账号独立浏览器与防关联代理、添加第三方模型、调整精灵/主题或排查报错）并帮我完成。只改我同意的范围，操作后复查；重启、覆盖、计费测试和公开发送前单独确认，不要索取密钥。';
}

function renderPromptText(text: string): React.ReactNode {
  return text.split(/(`[^`]+`)/g).map((part, index) => {
    if (part.startsWith('`') && part.endsWith('`') && part.length > 2) {
      return (
        <code
          key={index}
          className="whitespace-pre-wrap [overflow-wrap:anywhere] rounded-md px-1.5 py-0.5 font-mono text-[12.5px] font-medium"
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

export const WelcomeGuideDialog: React.FC<{ onDismiss: () => void }> = ({ onDismiss }) => {
  const { s, language } = useTranslation();
  const state = useWelcomeGuide();
  const templates = state.control?.prompt_templates ?? [];
  const prompt =
    templates.find((item) => item.id === 'universal')?.prompt ??
    templates[0]?.prompt ??
    fallbackUniversalPrompt(language === 'en-US');

  return (
    <StudioDialogScaffold
      bare
      title={s.welcomeGuideTitle}
      maxWidth={580}
      onDismiss={onDismiss}
      cardStyle={{ minWidth: 0, backgroundColor: 'var(--md-sys-color-surface)' }}
    >
      <div className="min-h-0 overflow-y-auto [overflow-wrap:anywhere]">
        <WelcomeHeader onDismiss={onDismiss} />
        <div className="flex flex-col gap-3.5 px-5 pt-1 pb-5 sm:px-7">
          <WelcomeSetupNotice state={state} />
          <WelcomePromptCard prompt={prompt} />
          <WelcomeStatusBar state={state} />
        </div>
        <WelcomeFooter repoURL={state.repoURL} onDismiss={onDismiss} />
      </div>
    </StudioDialogScaffold>
  );
};

const WelcomeHeader: React.FC<{ onDismiss: () => void }> = ({ onDismiss }) => {
  const { s } = useTranslation();

  return (
    <header className="flex items-start justify-between gap-3 px-5 pt-5 pb-3.5 sm:px-7">
      <div className="flex min-w-0 items-center gap-3">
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

function WelcomeSetupNotice({ state }: { state: WelcomeState }) {
  const { s, t } = useTranslation();
  const { control, busy, error, setup, refresh } = state;
  const running = Boolean(control?.enabled && control?.running);
  const cliStatus = control?.cli_status;
  const cliNeedsAction = cliStatus === 'missing' || cliStatus === 'outdated';
  const cliProtected = cliStatus === 'custom' || cliStatus === 'blocked';
  const needsCoreSetup = Boolean(control && (!running || cliNeedsAction));

  const setupMessage = !running && cliNeedsAction
    ? s.welcomeSetupNeedAll
    : !running
      ? s.welcomeSetupNeedControl
      : cliStatus === 'outdated'
        ? s.welcomeSetupNeedRepair
        : s.welcomeSetupNeedCli;
  const setupButton = !running && !cliNeedsAction
    ? s.welcomeEnableBtn
    : cliStatus === 'outdated' && running
      ? s.welcomeRepairBtn
      : s.welcomeSetupBtn;

  return (
    <>
      {error && (
        <StudioInlineAlert
          variant="error"
          compact
          action={
            <StudioButton
              size="xs"
              variant="text"
              icon={<RefreshCw size={12} />}
              disabled={!!busy || !isMyGo()}
              onClick={() => void refresh()}
            >
              {s.commonRetry}
            </StudioButton>
          }
        >
          {t('welcomeAiActionFailed', { error })}
        </StudioInlineAlert>
      )}
      {needsCoreSetup && (
        <div className="flex flex-wrap items-center justify-between gap-3 rounded-2xl border border-[var(--md-sys-color-outline-variant)]/60 bg-[var(--md-sys-color-surface-container-low)] px-4 py-3">
          <p className="min-w-0 flex-1 text-[13px] leading-snug text-[var(--md-sys-color-on-surface)]">
            {setupMessage}
          </p>
          <StudioButton
            size="sm"
            variant="tonal"
            icon={<Sparkles size={13} />}
            disabled={!!busy || !isMyGo()}
            loading={busy === 'setup'}
            onClick={() => void setup()}
          >
            {setupButton}
          </StudioButton>
        </div>
      )}
      {control && running && cliProtected && (
        <div className="flex flex-wrap items-center justify-between gap-3 rounded-2xl border border-[var(--md-sys-color-outline-variant)]/60 bg-[var(--md-sys-color-surface-container-low)] px-4 py-3">
          <p className="min-w-0 flex-1 text-xs leading-relaxed text-[var(--md-sys-color-on-surface-variant)] select-text">
            {s.welcomeCliProtected} {control.cli_path}
          </p>
          <StudioButton
            size="xs"
            variant="text"
            icon={<RefreshCw size={12} />}
            disabled={!!busy || !isMyGo()}
            loading={busy === 'check'}
            onClick={() => void refresh()}
          >
            {s.welcomeRecheck}
          </StudioButton>
        </div>
      )}
    </>
  );
}

const WelcomePromptCard: React.FC<{ prompt: string }> = ({ prompt }) => {
  const { s } = useTranslation();
  const { copiedKey, triggerCopy } = useCopyFeedback();
  const copied = copiedKey === prompt;

  return (
    <section className="flex flex-col gap-3.5 rounded-2xl bg-[var(--md-sys-color-surface-container-low)] p-4 sm:p-5">
      <div
        className="rounded-xl bg-[var(--md-sys-color-surface)] px-4 py-3.5 text-[13.5px] leading-[1.78] text-[var(--md-sys-color-on-surface)] select-text"
        style={{
          boxShadow: 'inset 0 0 0 1px color-mix(in srgb, var(--md-sys-color-outline-variant) 50%, transparent)',
        }}
      >
        {renderPromptText(prompt)}
      </div>

      <div className="flex flex-wrap items-center justify-between gap-3">
        <p className="min-w-0 flex-1 text-xs leading-relaxed text-[var(--md-sys-color-on-surface-variant)]">
          {s.welcomePromptHint}
        </p>
        <StudioButton
          size="sm"
          variant="primary"
          icon={copied ? <Check size={14} /> : <Copy size={14} />}
          onClick={() => void triggerCopy(prompt, prompt, s.welcomeAiPromptCopied)}
        >
          {copied ? s.welcomePromptCopiedBtn : s.welcomePromptCopy}
        </StudioButton>
      </div>
    </section>
  );
};

function WelcomeStatusBar({ state }: { state: WelcomeState }) {
  const { s } = useTranslation();
  const { control, busy, repoURL, syncSkills } = state;
  const coreReady = Boolean(control?.enabled && control?.running && control?.cli_status === 'current');
  const pendingSkills = autoSkillTargets(control?.skill_targets ?? []);
  const hasOutdatedSkill = pendingSkills.some((item) => item.status === 'outdated');

  return (
    <div className="flex flex-wrap items-center justify-between gap-x-3 gap-y-1.5 px-1 text-xs text-[var(--md-sys-color-on-surface-variant)]">
      <div className="flex min-w-0 flex-wrap items-center gap-2">
        {!control && busy === 'check' ? (
          <span role="status">{s.hostStatusChecking}</span>
        ) : coreReady ? (
          <>
            <span role="status" className="inline-flex items-center gap-1.5 font-medium text-[var(--md-sys-color-on-surface)]">
              <Check aria-hidden size={14} className="shrink-0 text-[var(--studio-text-accent)]" />
              {s.welcomeReadyStatus}
            </span>
            {pendingSkills.length > 0 && (
              <StudioButton
                variant="text"
                size="xs"
                disabled={!!busy || !isMyGo()}
                loading={busy === 'skills'}
                onClick={() => void syncSkills()}
              >
                {hasOutdatedSkill ? s.welcomeUpdateSkills : s.welcomeSyncSkills}
              </StudioButton>
            )}
          </>
        ) : (
          <span>{s.welcomeSafeNote}</span>
        )}
      </div>

      <div className="flex flex-wrap items-center gap-1">
        {control?.mcp_config_json && (
          <StudioButton
            variant="text"
            size="xs"
            icon={<Copy size={12} />}
            onClick={() => void copyTextToClipboard(control.mcp_config_json, s.welcomeAiMcpCopied)}
          >
            {s.welcomeAiCopyMcp}
          </StudioButton>
        )}
        <StudioButton
          variant="text"
          size="xs"
          icon={<ExternalLink size={12} />}
          onClick={() => void StudioApi.openExternalURL(projectGuideURL(repoURL, DEFAULT_GUIDE_URL))}
        >
          {s.welcomeDocsOpen}
        </StudioButton>
      </div>
    </div>
  );
}

interface WelcomeFooterProps {
  repoURL: string;
  onDismiss: () => void;
}

const WelcomeFooter: React.FC<WelcomeFooterProps> = ({ repoURL, onDismiss }) => {
  const { s } = useTranslation();

  return (
    <footer className="flex shrink-0 flex-wrap items-center justify-between gap-3 border-t border-[var(--md-sys-color-outline-variant)]/50 px-5 py-3 sm:px-7">
      <div className="flex min-w-0 flex-wrap items-center gap-x-2 gap-y-0.5 text-[13px] text-[var(--md-sys-color-on-surface-variant)]">
        <span className="inline-flex items-center gap-1.5 text-[var(--md-sys-color-on-surface)]">
          <Star size={14} className="shrink-0 text-[var(--md-sys-color-primary)]" fill="currentColor" />
          <span>{s.welcomeStarDesc}</span>
        </span>
        <span aria-hidden="true" className="opacity-40">·</span>
        <span className="text-[12.5px]">{s.welcomeFooterHint}</span>
      </div>

      <div className="flex flex-wrap items-center gap-2.5">
        <StudioButton
          variant="tonal"
          size="sm"
          className="studio-badge-active border hover:bg-[var(--studio-badge-active-hover-bg)]"
          icon={<Star size={13} fill="currentColor" />}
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
