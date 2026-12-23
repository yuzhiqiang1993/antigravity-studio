import { useCallback, useEffect, useState } from 'react';
import { isMyGo } from 'mygo-runtime';
import { DEFAULT_REPO_URL } from '../../domain/update/projectLinks';
import { useTranslation } from '../../i18n';
import { StudioApi } from '../../ipc/bindings';
import type { LocalControlInfo, LocalControlSkillTarget } from '../../types/ipc';
import { formatErrorMessage } from '../../utils/errorMessage';
import { createLatestRequestGuard } from '../../utils/latestRequestGuard';

export function selectedTargets(targets: LocalControlSkillTarget[], id: string) {
  return targets.filter((target) => id === 'all' ? target.detected || target.id === 'agents' : target.id === id);
}

export type GuideDestination = 'overview' | 'accounts' | 'models' | 'network' | 'activity';

type Action = 'check' | 'enable' | 'cli' | 'guide';

export function useWelcomeGuide() {
  const { s, language } = useTranslation();
  const [guard] = useState(createLatestRequestGuard);
  const [control, setControl] = useState<LocalControlInfo | null>(null);
  const [repoURL, setRepoURL] = useState(DEFAULT_REPO_URL);
  const [gateway, setGateway] = useState<boolean>();
  const [credential, setCredential] = useState<boolean>();
  const [assistant, setAssistant] = useState('');
  const [busy, setBusy] = useState<Action | null>('check');
  const [error, setError] = useState('');

  // 本机检查独立于助手安装。客户端只读中枢快照，重新探测宿主可能触发在线版本检查。
  const check = useCallback(async (action: Action = 'check', ids: string[] = []) => {
    if (!isMyGo()) {
      setError(s.welcomeDesktopOnly);
      setBusy(null);
      return;
    }
    const request = guard.next();
    setBusy(action);
    setError('');
    let failure = '';
    try {
      if (action === 'enable') await StudioApi.setLocalControlEnabled(true);
      if (action === 'cli') await StudioApi.installLocalControlCLI();
      if (action === 'guide') {
        // 批量也只提交界面已列出的目录，避免检测期间新增的目录被意外写入。
        if (!ids.length) throw new Error(s.welcomeChooseAssistant);
        await StudioApi.installLocalControlSkills(ids);
      }
    } catch (err) {
      failure = formatErrorMessage(err, s.welcomeCheckFailed);
    }
    if (!guard.isCurrent(request)) return;
    const [info, app, accounts] = await Promise.allSettled([
      StudioApi.getLocalControlInfo(), StudioApi.getAppInfo(), StudioApi.getAccounts(),
    ]);
    if (!guard.isCurrent(request)) return;
    const next = info.status === 'fulfilled' ? info.value : null;
    setControl(next);
    if (app.status === 'fulfilled' && app.value?.repo_url) setRepoURL(app.value.repo_url);
    setGateway(app.status === 'fulfilled' ? app.value?.is_proxy_running : undefined);
    setCredential(accounts.status === 'fulfilled' ? accounts.value?.some((a) => a.has_usable_credential) : undefined);
    const verified = ids.every((id) => next?.skill_targets?.some((target) => target.id === id && target.status === 'current'));
    if (!next) {
      failure ||= info.status === 'rejected' ? formatErrorMessage(info.reason, s.welcomeCheckFailed) : s.welcomeCheckFailed;
    } else if (
      (action === 'enable' && !(next.enabled && next.running)) ||
      (action === 'cli' && next.cli_status !== 'current') ||
      (action === 'guide' && !verified)
    ) {
      failure ||= s.welcomeVerifyFailed;
    }
    setError(failure);
    setBusy(null);
  }, [guard, s]);

  useEffect(() => {
    void check();
    return () => { guard.invalidate(); };
  }, [check, guard, language]);

  return {
    control, repoURL, gateway, credential, assistant, busy, error, check,
    selectAssistant: (id: string) => { setAssistant(id); setError(''); },
  };
}

export type WelcomeState = ReturnType<typeof useWelcomeGuide>;
