import { useCallback, useEffect, useRef, useState } from 'react';
import { isMyGo } from 'mygo-runtime';
import { DEFAULT_REPO_URL } from '../../domain/update/projectLinks';
import { useTranslation } from '../../i18n';
import { StudioApi } from '../../ipc/bindings';
import { notify } from '../../stores/useNotificationStore';
import type { LocalControlInfo, LocalControlSkillTarget } from '../../types/ipc';
import { formatErrorMessage } from '../../utils/errorMessage';
import { createLatestRequestGuard } from '../../utils/latestRequestGuard';

export function autoSkillTargets(targets: LocalControlSkillTarget[]) {
  return targets.filter(
    (target) =>
      (target.detected || target.id === 'agents') &&
      (target.status === 'missing' || target.status === 'outdated'),
  );
}

type Action = 'check' | 'setup' | 'skills';

export function useWelcomeGuide() {
  const { s, language } = useTranslation();
  const [guard] = useState(createLatestRequestGuard);
  const [control, setControl] = useState<LocalControlInfo | null>(null);
  const controlRef = useRef<LocalControlInfo | null>(null);
  const [repoURL, setRepoURL] = useState(DEFAULT_REPO_URL);
  const [busy, setBusy] = useState<Action | null>('check');
  const [error, setError] = useState('');

  const run = useCallback(async (action: Action = 'check') => {
    if (!isMyGo()) {
      setError(action === 'check' ? '' : s.welcomeDesktopOnly);
      setBusy(null);
      return;
    }
    const request = guard.next();
    setBusy(action);
    setError('');
    let failure = '';
    let needEnable = false;
    let needCLI = false;
    let skillIDs: string[] = [];

    if (action === 'setup' || action === 'skills') {
      try {
        const snapshot = controlRef.current ?? await StudioApi.getLocalControlInfo();
        skillIDs = autoSkillTargets(snapshot.skill_targets ?? []).map((item) => item.id);
        if (action === 'setup') {
          needEnable = !(snapshot.enabled && snapshot.running);
          needCLI = snapshot.cli_status === 'missing' || snapshot.cli_status === 'outdated';
          if (needEnable) await StudioApi.setLocalControlEnabled(true);
          if (needCLI) await StudioApi.installLocalControlCLI();
        }
        if (skillIDs.length > 0) await StudioApi.installLocalControlSkills(skillIDs);
      } catch (err) {
        failure = formatErrorMessage(err, s.welcomeCheckFailed);
      }
    }

    if (!guard.isCurrent(request)) return;
    const [info, app] = await Promise.allSettled([
      StudioApi.getLocalControlInfo(),
      StudioApi.getAppInfo(),
    ]);
    if (!guard.isCurrent(request)) return;

    const next = info.status === 'fulfilled' ? info.value : null;
    controlRef.current = next;
    setControl(next);
    if (app.status === 'fulfilled' && app.value?.repo_url) setRepoURL(app.value.repo_url);

    const skillsVerified = skillIDs.every((id) =>
      next?.skill_targets?.some((target) => target.id === id && target.status === 'current'),
    );
    if (!next) {
      failure ||= info.status === 'rejected'
        ? formatErrorMessage(info.reason, s.welcomeCheckFailed)
        : s.welcomeCheckFailed;
    } else if (
      (needEnable && !(next.enabled && next.running)) ||
      (needCLI && next.cli_status !== 'current') ||
      (skillIDs.length > 0 && !skillsVerified)
    ) {
      failure ||= s.welcomeVerifyFailed;
    } else if (!failure && action !== 'check') {
      notify.success(action === 'skills' ? s.welcomeSkillsSynced : s.welcomeSetupSuccess);
    }
    setError(failure);
    setBusy(null);
  }, [guard, s]);

  useEffect(() => {
    void run('check');
    return () => { guard.invalidate(); };
  }, [guard, language, run]);

  return {
    control,
    repoURL,
    busy,
    error,
    refresh: () => run('check'),
    setup: () => run('setup'),
    syncSkills: () => run('skills'),
  };
}

export type WelcomeState = ReturnType<typeof useWelcomeGuide>;
