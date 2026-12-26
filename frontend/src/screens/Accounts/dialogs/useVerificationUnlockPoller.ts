import {
  useCallback,
  useEffect,
  useRef,
  useState,
  type Dispatch,
  type MutableRefObject,
  type SetStateAction,
} from 'react';
import type { AccountAvailabilityCheckResult } from '../../../types/ipc';

const POLL_INTERVAL_SECONDS = 6;
const MAX_POLL_ATTEMPTS = 20;

export type VerificationPollNotice = 'none' | 'timeout' | 'status_changed';

interface UseVerificationUnlockPollerOptions {
  accountId: string;
  enabled: boolean;
  onCheck: (accountId: string) => Promise<AccountAvailabilityCheckResult>;
  onUnlocked: () => void;
  onStoppedByStatus: () => void;
  onTimeout: () => void;
}

export interface VerificationUnlockPollerState {
  watching: boolean;
  checking: boolean;
  attempt: number;
  maxAttempts: number;
  secondsLeft: number;
  notice: VerificationPollNotice;
  startWatching: (runImmediately?: boolean) => void;
  stopWatching: () => void;
  checkNow: () => Promise<void>;
}

interface PollerRefs {
  mounted: boolean;
  watching: boolean;
  checking: boolean;
  attempt: number;
  generation: number;
  callbacks: Pick<UseVerificationUnlockPollerOptions, 'onCheck' | 'onUnlocked' | 'onStoppedByStatus' | 'onTimeout'>;
}

interface ProbeExecutionContext {
  accountId: string;
  enabled: boolean;
  fromWatcher: boolean;
  refs: MutableRefObject<PollerRefs>;
  stopWatching: () => void;
  setChecking: Dispatch<SetStateAction<boolean>>;
  setAttempt: Dispatch<SetStateAction<number>>;
  setNotice: Dispatch<SetStateAction<VerificationPollNotice>>;
  setSecondsLeft: Dispatch<SetStateAction<number>>;
}

async function executeVerificationProbe(ctx: ProbeExecutionContext) {
  const state = ctx.refs.current;
  if (!ctx.enabled || !ctx.accountId || state.checking) return;
  const gen = state.generation;
  state.checking = true;
  ctx.setChecking(true);
  ctx.setNotice('none');
  const nextAttempt = state.attempt + 1;
  state.attempt = nextAttempt;
  ctx.setAttempt(nextAttempt);

  let status: AccountAvailabilityCheckResult['status'] | null = null;
  try {
    status = (await state.callbacks.onCheck(ctx.accountId)).status;
  } catch {
    status = null;
  }
  if (!state.mounted || gen !== state.generation) return;

  if (status === 'available') {
    ctx.stopWatching();
    state.callbacks.onUnlocked();
  } else if (status === 'suspended' || status === 'expired' || status === 'restricted') {
    if (state.watching) {
      ctx.stopWatching();
      ctx.setNotice('status_changed');
      state.callbacks.onStoppedByStatus();
    }
  } else if (ctx.fromWatcher && state.watching && nextAttempt >= MAX_POLL_ATTEMPTS) {
    ctx.stopWatching();
    ctx.setNotice('timeout');
    state.callbacks.onTimeout();
  } else if (state.watching) {
    ctx.setSecondsLeft(POLL_INTERVAL_SECONDS);
  }
  state.checking = false;
  ctx.setChecking(false);
}

function usePollerCountdown(
  active: boolean,
  refs: MutableRefObject<PollerRefs>,
  setSecondsLeft: Dispatch<SetStateAction<number>>,
  onElapsed: () => void,
) {
  useEffect(() => {
    if (!active) return;
    const timer = window.setInterval(() => {
      if (!refs.current.watching || refs.current.checking) return;
      setSecondsLeft((prev) => {
        if (prev <= 1) {
          onElapsed();
          return POLL_INTERVAL_SECONDS;
        }
        return prev - 1;
      });
    }, 1000);
    return () => window.clearInterval(timer);
  }, [active, onElapsed, refs, setSecondsLeft]);
}

/**
 * 账号 403 验证解锁本地轮询控制器：
 * 在弹窗打开期间按固定间隔调用可用性复检，通过或状态变化即自动收口，卸载时严格清理定时器。
 */
export function useVerificationUnlockPoller({
  accountId,
  enabled,
  onCheck,
  onUnlocked,
  onStoppedByStatus,
  onTimeout,
}: UseVerificationUnlockPollerOptions): VerificationUnlockPollerState {
  const [watching, setWatching] = useState(false);
  const [checking, setChecking] = useState(false);
  const [attempt, setAttempt] = useState(0);
  const [secondsLeft, setSecondsLeft] = useState(POLL_INTERVAL_SECONDS);
  const [notice, setNotice] = useState<VerificationPollNotice>('none');

  const refs = useRef<PollerRefs>({
    mounted: true,
    watching: false,
    checking: false,
    attempt: 0,
    generation: 0,
    callbacks: { onCheck, onUnlocked, onStoppedByStatus, onTimeout },
  });
  refs.current.callbacks = { onCheck, onUnlocked, onStoppedByStatus, onTimeout };

  const stopWatching = useCallback(() => {
    refs.current.watching = false;
    setWatching(false);
    setSecondsLeft(POLL_INTERVAL_SECONDS);
  }, []);

  const runProbe = useCallback(
    (fromWatcher: boolean) =>
      executeVerificationProbe({
        accountId, enabled, fromWatcher, refs, stopWatching,
        setChecking, setAttempt, setNotice, setSecondsLeft,
      }),
    [accountId, enabled, stopWatching],
  );

  const startWatching = useCallback((runImmediately = false) => {
    if (!refs.current.mounted || !enabled || !accountId) return;
    if (refs.current.watching) {
      if (runImmediately) void runProbe(true);
      return;
    }
    refs.current.watching = true;
    refs.current.attempt = 0;
    setAttempt(0);
    setNotice('none');
    setWatching(true);
    setSecondsLeft(POLL_INTERVAL_SECONDS);
    if (runImmediately) void runProbe(true);
  }, [accountId, enabled, runProbe]);

  const checkNow = useCallback(() => runProbe(refs.current.watching), [runProbe]);
  const onElapsed = useCallback(() => { void runProbe(true); }, [runProbe]);

  usePollerCountdown(watching && enabled, refs, setSecondsLeft, onElapsed);

  useEffect(() => {
    const state = refs.current;
    state.mounted = true;
    state.generation += 1;
    state.watching = false;
    state.checking = false;
    state.attempt = 0;
    setWatching(false);
    setChecking(false);
    setAttempt(0);
    setSecondsLeft(POLL_INTERVAL_SECONDS);
    setNotice('none');
    return () => {
      state.mounted = false;
      state.watching = false;
      state.generation += 1;
    };
  }, [accountId, enabled]);

  return {
    watching, checking, attempt, maxAttempts: MAX_POLL_ATTEMPTS,
    secondsLeft, notice, startWatching, stopWatching, checkNow,
  };
}
