import React, { useCallback, useEffect, useState } from 'react';
import { Bot, Check, Copy, KeyRound, Sparkles, Terminal, Wand2 } from 'lucide-react';
import { isMyGo } from 'mygo-runtime';
import type { LocalControlInfo } from '../../../types/ipc';
import { StudioApi } from '../../../ipc/bindings';
import { useTranslation } from '../../../i18n';
import { notify } from '../../../stores/useNotificationStore';
import { copyTextToClipboard } from '../../../utils/clipboard';
import { readErrorMessage } from '../../../utils/errorMessage';
import { SettingRow, SettingsCard, SettingsDivider } from '../../../components/ui/SettingRow';
import { StudioButton } from '../../../components/ui/StudioButton';
import { StudioSwitch } from '../../../components/ui/StudioSwitch';

type BusyKey = '' | 'toggle' | 'rotate' | 'cli' | 'skill';

function useLocalControlState() {
  const { t, s, language } = useTranslation();
  const [info, setInfo] = useState<LocalControlInfo | null>(null);
  const [busy, setBusy] = useState<BusyKey>('');

  const refresh = useCallback(async () => {
    if (!isMyGo()) return;
    try {
      const next = await StudioApi.getLocalControlInfo();
      setInfo(next);
    } catch (err) {
      console.warn('[LocalControl] load failed:', err);
    }
  }, []);

  useEffect(() => {
    void refresh();
  }, [refresh, language]);

  const runAction = useCallback(
    async (key: BusyKey, task: () => Promise<LocalControlInfo>, successMsg?: string) => {
      setBusy(key);
      try {
        const next = await task();
        setInfo(next);
        if (successMsg) notify.success(successMsg);
      } catch (err) {
        notify.error(t('localControlActionFailed', { error: readErrorMessage(err) || String(err) }));
      } finally {
        setBusy('');
      }
    },
    [t],
  );

  return { info, busy, runAction, s, t };
}

export const LocalControlSettingsCard: React.FC = () => {
  const { info, busy, runAction, s, t } = useLocalControlState();

  const enabled = info?.enabled ?? true;
  const running = Boolean(info?.running && info?.port);

  return (
    <SettingsCard
      icon={<Bot size={18} />}
      title={s.localControlCardTitle}
      trailing={<LocalControlStatusBadge running={running} port={info?.port ?? 0} />}
    >
      <div className="py-1">
        <SettingRow
          icon={<KeyRound size={18} />}
          title={s.localControlEnableTitle}
          description={s.localControlEnableDesc}
        >
          <div className="flex items-center gap-2">
            {running && (
              <StudioButton
                size="xs"
                variant="outlined"
                loading={busy === 'rotate'}
                disabled={busy !== ''}
                onClick={() =>
                  void runAction(
                    'rotate',
                    () => StudioApi.rotateLocalControlToken(),
                    s.localControlRotateSuccess,
                  )
                }
              >
                {s.localControlRotateToken}
              </StudioButton>
            )}
            <StudioSwitch
              checked={enabled}
              disabled={busy !== '' || !isMyGo()}
              onChange={(checked) =>
                void runAction('toggle', () => StudioApi.setLocalControlEnabled(checked))
              }
            />
          </div>
        </SettingRow>
      </div>

      <SettingsDivider />

      <div className="py-1">
        <SettingRow
          icon={<Terminal size={18} />}
          title={s.localControlCliTitle}
          description={
            info?.cli_installed
              ? t('localControlCliInstalledDesc', { path: info.cli_path })
              : s.localControlCliMissingDesc
          }
        >
          <StudioButton
            size="xs"
            variant={info?.cli_installed ? 'outlined' : 'tonal'}
            loading={busy === 'cli'}
            disabled={busy !== '' || !isMyGo()}
            icon={info?.cli_installed ? <Check size={13} /> : <Terminal size={13} />}
            onClick={() =>
              void runAction(
                'cli',
                () => StudioApi.installLocalControlCLI(),
                s.localControlCliInstallSuccess,
              )
            }
          >
            {info?.cli_installed ? s.localControlCliReinstall : s.localControlCliInstall}
          </StudioButton>
        </SettingRow>
      </div>

      <SettingsDivider />

      <SkillInstallRow info={info} busy={busy} runAction={runAction} />

      <SettingsDivider />

      <PromptTemplateRow info={info} />
    </SettingsCard>
  );
};

const LocalControlStatusBadge: React.FC<{ running: boolean; port: number }> = ({ running, port }) => {
  const { s, t } = useTranslation();
  return (
    <span
      className="inline-flex items-center gap-1.5 rounded-full border px-2.5 py-0.5 text-[11px] font-medium"
      style={{
        borderColor: 'var(--md-sys-color-outline-variant)',
        backgroundColor: running
          ? 'color-mix(in srgb, var(--md-sys-color-primary) 12%, transparent)'
          : 'var(--md-sys-color-surface-container)',
        color: running ? 'var(--md-sys-color-primary)' : 'var(--md-sys-color-on-surface-variant)',
      }}
    >
      <span
        className="h-1.5 w-1.5 rounded-full"
        style={{
          backgroundColor: running
            ? 'var(--md-sys-color-primary)'
            : 'var(--md-sys-color-outline)',
        }}
      />
      {running
        ? t('localControlStatusRunning', { port })
        : s.localControlStatusStopped}
    </span>
  );
};

const SkillInstallRow: React.FC<{
  info: LocalControlInfo | null;
  busy: BusyKey;
  runAction: (key: BusyKey, task: () => Promise<LocalControlInfo>, successMsg?: string) => Promise<void>;
}> = ({ info, busy, runAction }) => {
  const { s, t } = useTranslation();
  const detectedTargets = (info?.skill_targets ?? []).filter((item) => item.detected || item.installed);
  const installedCount = detectedTargets.filter((item) => item.installed).length;
  const totalCount = Math.max(detectedTargets.length, 1);

  return (
    <div className="py-1">
      <SettingRow
        icon={<Sparkles size={18} />}
        title={s.localControlSkillTitle}
        description={t('localControlSkillDesc', { installed: installedCount, total: totalCount })}
      >
        <StudioButton
          size="xs"
          variant={installedCount > 0 ? 'outlined' : 'tonal'}
          loading={busy === 'skill'}
          disabled={busy !== '' || !isMyGo()}
          icon={<Sparkles size={13} />}
          onClick={() =>
            void runAction(
              'skill',
              () => StudioApi.installLocalControlSkills([]),
              s.localControlSkillInstallSuccess,
            )
          }
        >
          {s.localControlSkillInstall}
        </StudioButton>
      </SettingRow>
      {detectedTargets.length > 0 && (
        <div className="mt-2 flex flex-wrap gap-1.5 pl-[34px]">
          {detectedTargets.map((target) => (
            <span
              key={target.id}
              className="inline-flex items-center gap-1 rounded-full border border-[var(--md-sys-color-outline-variant)] bg-[var(--md-sys-color-surface-container)] px-2 py-0.5 text-[11px] text-[var(--md-sys-color-on-surface-variant)]"
            >
              {target.installed && <Check size={11} className="text-[var(--md-sys-color-primary)]" />}
              {target.name}
            </span>
          ))}
        </div>
      )}
    </div>
  );
};

const PromptTemplateRow: React.FC<{ info: LocalControlInfo | null }> = ({ info }) => {
  const { s, t } = useTranslation();
  const templates = info?.prompt_templates ?? [];

  return (
    <div className="py-1">
      <SettingRow
        icon={<Wand2 size={18} />}
        title={s.localControlPromptTitle}
        description={s.localControlPromptDesc}
      >
        <StudioButton
          size="xs"
          variant="outlined"
          icon={<Copy size={13} />}
          disabled={!info?.mcp_config_json}
          onClick={() => {
            if (info?.mcp_config_json) {
              void copyTextToClipboard(info.mcp_config_json, s.localControlMcpCopied);
            }
          }}
        >
          {s.localControlCopyMcp}
        </StudioButton>
      </SettingRow>
      {templates.length > 0 && (
        <div className="mt-2.5 flex flex-wrap gap-2 pl-[34px]">
          {templates.map((tpl) => (
            <StudioButton
              key={tpl.id}
              size="xs"
              variant="neutral"
              icon={<Copy size={12} />}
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
      )}
    </div>
  );
};
