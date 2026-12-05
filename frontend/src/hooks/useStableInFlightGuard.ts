import { useEffect, useRef, useState } from 'react';
import { useInFlightSessionStore } from '../stores/useInFlightSessionStore';
import { countLiveInFlightSessions } from '../domain/update/updatePresentation';

/** 网关在途计数从 >0 归零后的空闲稳定防抖窗口（规避 Agent 多轮工具调用间隙 1→0→1 抖动）。 */
export const IN_FLIGHT_IDLE_STABLE_MS = 2000;

export interface StableInFlightGuard {
  /** 过滤 is_retiring 后的实时在途会话数 */
  liveCount: number;
  /** 刚从活跃降到 0、正处于 2 秒稳定观察期 */
  isSettling: boolean;
  /** 是否已达到稳定空闲，可安全重启升级 */
  isIdleStable: boolean;
}

/**
 * 监听本地网关真实在途会话并输出带防抖的稳定空闲态。
 * - 初始若 liveCount === 0，直接认定稳定空闲（不空等 2 秒）；
 * - 一旦出现 liveCount > 0，立即置为非空闲；
 * - 从 >0 回到 0 时进入 2 秒稳定观察期，期满仍为 0 才切回稳定空闲。
 */
/**
 * 点击安装的最后一刻再读真实在途会话。
 * 仍有未退场的会话时只打开更新弹窗，空闲时才执行自动安装。
 */
export async function installReadyUpdateWhenIdle(
  openUpdateDialog: () => void,
  autoInstall: () => Promise<void>,
): Promise<void> {
  const currentLive = countLiveInFlightSessions(
    useInFlightSessionStore.getState().activeSessions,
  );
  if (currentLive > 0) {
    openUpdateDialog();
    return;
  }
  await autoInstall();
}

export function useStableInFlightGuard(): StableInFlightGuard {
  const liveCount = useInFlightSessionStore((state) =>
    countLiveInFlightSessions(state.activeSessions),
  );
  const [isSettling, setIsSettling] = useState(false);
  const [isIdleStable, setIsIdleStable] = useState(() => liveCount === 0);
  const hadActiveRef = useRef(liveCount > 0);
  const timerRef = useRef<ReturnType<typeof setTimeout> | null>(null);

  useEffect(() => {
    if (timerRef.current !== null) {
      clearTimeout(timerRef.current);
      timerRef.current = null;
    }

    if (liveCount > 0) {
      hadActiveRef.current = true;
      setIsSettling(false);
      setIsIdleStable(false);
      return;
    }

    if (!hadActiveRef.current) {
      setIsSettling(false);
      setIsIdleStable(true);
      return;
    }

    setIsSettling(true);
    setIsIdleStable(false);
    timerRef.current = setTimeout(() => {
      timerRef.current = null;
      hadActiveRef.current = false;
      setIsSettling(false);
      setIsIdleStable(true);
    }, IN_FLIGHT_IDLE_STABLE_MS);

    return () => {
      if (timerRef.current !== null) {
        clearTimeout(timerRef.current);
        timerRef.current = null;
      }
    };
  }, [liveCount]);

  // 同步派生：当 liveCount > 0 时在同一渲染帧立即置为非空闲，防止 effect 延迟一帧误放行就绪浮笺
  return {
    liveCount,
    isSettling: liveCount === 0 && isSettling,
    isIdleStable: liveCount === 0 && isIdleStable,
  };
}
