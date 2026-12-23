import React, { useState } from 'react';
import { Check, Copy, ExternalLink, RefreshCw, Star, X } from 'lucide-react';
import { isMyGo } from 'mygo-runtime';
import { useOverviewStore } from '../../stores/useOverviewStore';
import { HOST_DISPLAY_NAME, normalizeHostKey } from '../../domain/host/hostIdentity';
import { SORTED_HOST_KEYS } from '../../domain/topology/hostTraffic';
import { DEFAULT_GUIDE_URL, projectGuideURL } from '../../domain/update/projectLinks';
import { useCopyFeedback } from '../../hooks/useCopyFeedback';
import { useTranslation } from '../../i18n';
import { StudioApi } from '../../ipc/bindings';
import type { HostKey, LocalControlInfo } from '../../types';
import { copyTextToClipboard } from '../../utils/clipboard';
import { StudioBrandMark } from '../ui/StudioBrandMark';
import { StudioButton } from '../ui/StudioButton';
import { StudioDialogScaffold } from '../ui/StudioDialogScaffold';
import { StudioInlineAlert } from '../ui/StudioInlineAlert';
import { StudioSegmented } from '../ui/StudioSegmented';
import { LocalChecklist } from './LocalChecklist';
import { selectedTargets, useWelcomeGuide, type GuideDestination, type WelcomeState } from './useWelcomeGuide';

const panel = 'flex min-w-0 flex-col gap-3 rounded-2xl bg-[var(--md-sys-color-surface-container-low)] p-4';
const select = 'h-9 w-full min-w-0 cursor-pointer rounded-lg border border-[var(--md-sys-color-outline-variant)] bg-[var(--md-sys-color-surface)] px-2 text-[13px] text-[var(--md-sys-color-on-surface)] focus-visible:outline-[var(--md-sys-color-primary)]';
const hint = 'text-xs leading-relaxed text-[var(--md-sys-color-on-surface-variant)]';

export const WelcomeGuideDialog: React.FC<{ onDismiss: () => void; onNavigate: (tab: GuideDestination) => void }> = ({ onDismiss, onNavigate }) => {
  const { s } = useTranslation();
  const state = useWelcomeGuide();
  return (
    <StudioDialogScaffold
      bare title={s.welcomeGuideTitle} maxWidth={776} onDismiss={onDismiss}
      cardStyle={{ minWidth: 0, backgroundColor: 'var(--md-sys-color-surface)' }}
    >
      <div className="min-h-0 overflow-y-auto [overflow-wrap:anywhere]">
        <WelcomeHeader onDismiss={onDismiss} />
        <div className="grid grid-cols-1 gap-4 px-4 pt-1 pb-5 sm:px-7 md:grid-cols-[276px_minmax(0,1fr)]">
          <WelcomeInstallColumn {...state} />
          <WelcomeTasks {...state} onNavigate={onNavigate} />
        </div>
        <WelcomeFooter repoURL={state.repoURL} onDismiss={onDismiss} />
      </div>
    </StudioDialogScaffold>
  );
};

const WelcomeHeader: React.FC<{ onDismiss: () => void }> = ({ onDismiss }) => {
  const { s } = useTranslation();

  return (
    <header className="flex items-start justify-between gap-3 px-4 pt-5 pb-4 sm:px-7">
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

function WelcomeInstallColumn({ control, busy, assistant, selectAssistant, error, check, repoURL }: WelcomeState) {
  const { s, t } = useTranslation();
  const enabled = control?.enabled;
  const running = control?.running;
  const script = control?.cli_status;
  const targets = control?.skill_targets ?? [];
  const chosen = selectedTargets(targets, assistant);
  const protectedTarget = chosen.find((item) => item.status === 'custom' || item.status === 'blocked');
  const current = chosen.length > 0 && chosen.every((item) => item.status === 'current');
  const canInstall = chosen.some((item) => item.status === 'missing' || item.status === 'outdated');
  const guideStatus = !chosen.length ? s.welcomeChooseAssistant : current ? s.welcomeGuideCurrent
    : protectedTarget?.status === 'custom' ? s.welcomeCustom : protectedTarget ? s.welcomeProtected
    : chosen.some((item) => item.status === 'outdated') ? s.welcomeOutdated : s.welcomeMissing;
  const cliStatus = script === 'current' ? (control?.cli_in_path ? s.welcomeScriptCurrent : s.welcomeScriptPath)
    : script === 'missing' ? s.welcomeMissing : script === 'outdated' ? s.welcomeRepairNeeded : s.welcomeProtected;
  return (
    <section className={panel} aria-busy={!!busy}>
      <div className="flex flex-wrap items-center justify-between gap-1">
        <h3 className="text-[15px] font-bold">{s.welcomeStep1Title}</h3>
        <StudioButton size="xs" variant="text" icon={<RefreshCw size={13} />} disabled={!!busy || !isMyGo()}
          loading={busy === 'check'} onClick={() => void check()}>
          {error ? s.commonRetry : s.welcomeRecheck}
        </StudioButton>
      </div>
      {error && <StudioInlineAlert variant="error" compact>{t('welcomeAiActionFailed', { error })}</StudioInlineAlert>}
      {!control && busy && <span role="status" className={hint}>{s.hostStatusChecking}</span>}
      {control && <>
        <select className={select} aria-label={s.welcomeAssistant} disabled={!!busy} value={assistant}
          onChange={(e) => selectAssistant(e.target.value)}>
          <option value="">{s.welcomeChooseAssistant}</option>
          {targets.map((item) => <option key={item.id} value={item.id}>
            {item.id === 'agents' ? s.welcomeShared : item.name}
          </option>)}
          {targets.length > 0 && <option value="all">{s.welcomeBatch}</option>}
        </select>
        <ToolRow label={s.welcomeControl} ready={enabled && running}
          status={running ? (enabled ? s.welcomeRunning : s.welcomeStopping) : enabled ? s.welcomeStopped : s.welcomeOff}>
          {!running && <StudioButton size="sm" variant="tonal" disabled={!!busy} loading={busy === 'enable'}
            onClick={() => void check('enable')}>{enabled ? s.commonRetry : s.welcomeEnable}</StudioButton>}
        </ToolRow>
        <ToolRow label="studioctl" ready={script === 'current'} status={cliStatus}>
          {(script === 'missing' || script === 'outdated') &&
            <StudioButton size="sm" variant="tonal" disabled={!!busy} loading={busy === 'cli'}
              onClick={() => void check('cli')}>{script === 'missing' ? s.welcomeInstall : s.welcomeRepair}</StudioButton>}
        </ToolRow>
        {script !== 'current' && script !== 'missing' && script !== 'outdated' &&
          <p className={`${hint} select-text`}>{s.welcomeMoveAside} {control.cli_path}</p>}
        <ToolRow label={s.welcomeGuide} ready={current} status={guideStatus}>
          {canInstall && !protectedTarget && <StudioButton size="sm" variant="tonal" disabled={!!busy} loading={busy === 'guide'}
            onClick={() => void check('guide', chosen.map((item) => item.id))}>
            {assistant === 'all' ? s.welcomeInstallBatch : chosen[0].installed ? s.welcomeUpdate : s.welcomeInstall}
          </StudioButton>}
        </ToolRow>
        {protectedTarget && <p className={`${hint} select-text`}>{s.welcomeMoveAside} {protectedTarget.skill_file}</p>}
        {chosen.length > 0 && !protectedTarget && <p className={`${hint} select-text`}>
          {assistant === 'all' ? chosen.map((item) => item.name).join(' · ') : chosen[0].skill_file}
        </p>}
        {!targets.length && <p className={hint}>{s.welcomeNoDirectory}</p>}
      </>}
      <div className="mt-auto border-t border-[var(--md-sys-color-outline-variant)]/50 pt-2">
        <p className={hint}>{s.welcomeSafeNote}</p>
        <div className="mt-1 flex flex-wrap justify-between gap-1">
          <StudioButton variant="text" size="xs" icon={<ExternalLink size={12} />}
            onClick={() => void StudioApi.openExternalURL(projectGuideURL(repoURL, DEFAULT_GUIDE_URL))}>
            {s.welcomeDocsOpen}
          </StudioButton>
          {control?.mcp_config_json && <StudioButton variant="text" size="xs" icon={<Copy size={12} />}
            onClick={() => void copyTextToClipboard(control.mcp_config_json, s.welcomeAiMcpCopied)}>
            {s.welcomeAiCopyMcp}
          </StudioButton>}
        </div>
      </div>
    </section>
  );
}

function ToolRow({ label, status, ready, children }: React.PropsWithChildren<{ label: string; status: string; ready?: boolean }>) {
  return (
    <div className="flex flex-wrap items-center justify-between gap-2">
      <div className="min-w-0 flex-1 text-[13px] font-medium">
        {label}
        <div role="status" className={`${hint} flex items-center gap-1 font-normal`}>
          {ready && <Check aria-hidden size={14} className="shrink-0 text-[var(--studio-text-accent)]" />}
          {status}
        </div>
      </div>
      {children}
    </div>
  );
}

function WelcomeTasks(state: WelcomeState & { onNavigate: (tab: GuideDestination) => void }) {
  const { s } = useTranslation();
  const hosts = useOverviewStore((st) => st.hosts);
  const [selectedClient, setClient] = useState<HostKey | null>();
  const installed = hosts.filter((h) => h.is_installed);
  const running = installed.filter((h) => h.is_running);
  const only = running.length === 1 ? running[0] : installed.length === 1 ? installed[0] : null;
  const client = selectedClient === undefined ? normalizeHostKey(only?.type) : selectedClient;
  const [mode, setMode] = useState<'local' | 'prompt'>('local');
  return (
    <section className={`${panel} max-md:order-first`}>
      <h3 className="text-[15px] font-bold">{s.welcomeStep2Title}</h3>
      <select className={select} aria-label={s.welcomeClient} value={client ?? ''}
        onChange={(e) => setClient(SORTED_HOST_KEYS.find((key) => key === e.target.value) ?? null)}>
        <option value="">{s.welcomeChooseClient}</option>
        {SORTED_HOST_KEYS.map((key) => <option key={key} value={key}>{HOST_DISPLAY_NAME[key]}</option>)}
      </select>
      <StudioSegmented<'local' | 'prompt'> size="sm" equalWidth value={mode} onChange={setMode}
        aria-label={s.welcomeStep2Title} options={[
          { value: 'local', label: s.welcomeLocal }, { value: 'prompt', label: s.welcomeTasks },
        ]} />
      {mode === 'local' ? <LocalChecklist client={client} state={state} onNavigate={state.onNavigate} />
        : <WelcomePromptCard client={client} control={state.control} busy={!!state.busy} />}
    </section>
  );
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

function WelcomePromptCard({ client, control, busy }: { client: HostKey | null; control: LocalControlInfo | null; busy: boolean }) {
  const { s, t } = useTranslation();
  const [task, setTask] = useState('onboarding');
  const { copiedKey, triggerCopy } = useCopyFeedback();
  const templates = control?.prompt_templates ?? [];
  const selected = templates.find((item) => item.id === task) ?? templates[0];
  if (!selected) return <p className={hint}>{busy ? s.commonLoading : s.welcomeTasksUnavailable}</p>;
  const prefix = client ? t('welcomeClientScope', { client: HOST_DISPLAY_NAME[client] }) : '';
  const host = client === 'extension' ? 'vscode' : client;
  const prompt = host ? prefix + selected.prompt
    .replace(/(failure|usage|session list) --json/g, `$1 --host ${host} --json`)
    .replace('--host HOST', `--host ${host}`) : selected.prompt;
  const copied = copiedKey === prompt;
  const ready = control?.enabled && control.running;
  const hintText = !ready ? s.welcomeBeforeCopy : control?.cli_status === 'current' ? s.welcomeStep2Desc : s.welcomeMcpOnly;
  return (
    <>
      <select className={select} aria-label={s.welcomeTasks} value={selected.id} onChange={(e) => setTask(e.target.value)}>
        {templates.map((item) => <option key={item.id} value={item.id}>{item.title}</option>)}
      </select>
      <div className="rounded-xl bg-[var(--md-sys-color-surface)] px-4 py-3 text-[13px] leading-relaxed select-text">
        {renderPromptText(prompt)}
      </div>
      <div className="mt-auto flex flex-wrap items-center justify-between gap-2">
        <p className={`${hint} flex-1 basis-36`}>{hintText}</p>
        <StudioButton size="sm" disabled={!ready || busy} icon={copied ? <Check size={14} /> : <Copy size={14} />}
          onClick={() => void triggerCopy(prompt, prompt, s.welcomeAiPromptCopied)}>
          {copied ? s.welcomePromptCopiedBtn : s.welcomePromptCopy}
        </StudioButton>
      </div>
    </>
  );
}

interface WelcomeFooterProps {
  repoURL: string;
  onDismiss: () => void;
}

const WelcomeFooter: React.FC<WelcomeFooterProps> = ({ repoURL, onDismiss }) => {
  const { s } = useTranslation();

  return (
    <footer className="flex shrink-0 flex-wrap items-center justify-between gap-3 border-t border-[var(--md-sys-color-outline-variant)]/50 px-4 py-3 sm:px-7">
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
