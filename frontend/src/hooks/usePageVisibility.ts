import { useEffect, useRef, useState } from 'react';

function readDocumentVisible(): boolean {
  if (typeof document === 'undefined') return true;
  return document.visibilityState !== 'hidden';
}

/**
 * 订阅页面可见性。
 *
 * 窗口最小化、隐藏到系统托盘或页面进入后台时返回 false；
 * 桌面端 WebView 与浏览器共用 document.visibilityState 语义。
 */
export function usePageVisibility(): boolean {
  const [isVisible, setIsVisible] = useState(readDocumentVisible);

  useEffect(() => {
    const sync = () => setIsVisible(readDocumentVisible());
    // 桌面 WebView 从托盘恢复时不一定派发 visibilitychange，焦点恢复作为兜底。
    const handleFocus = () => setIsVisible(true);
    document.addEventListener('visibilitychange', sync);
    window.addEventListener('focus', handleFocus);
    return () => {
      document.removeEventListener('visibilitychange', sync);
      window.removeEventListener('focus', handleFocus);
    };
  }, []);

  return isVisible;
}

export interface VisibilityAwarePollingOptions {
  /** 为 false 时彻底停用轮询与可见性恢复刷新。 */
  enabled?: boolean;
  /** 挂载且页面可见时是否立即执行一次；默认由调用方负责首刷。 */
  pollOnMount?: boolean;
  /** 获取上次执行完成的时间戳（毫秒），用于跨挂载周期智能计算剩余冷却 */
  getLastFinishedAt?: () => number | null;
  /** 当一轮异步轮询执行完成（无论成功或异常）时回调更新时间戳 */
  onPollFinished?: (finishedAt: number) => void;
}

/**
 * 仅在页面可见时运行的定时轮询。
 *
 * - 页面隐藏：立即清除定时器，不再产生后台请求；
 * - 页面恢复可见：
 *   - 上次刷新完成距今 >= intervalMs：立即执行一次刷新，并在完成后开启轮询；
 *   - 上次刷新完成距今 < intervalMs：计算剩余时间并延迟到对应时间点刷新，随后正常开启轮询；
 * - 间隔计算：严格从上一轮刷新完成（Promise settle）后再开始计时，而不是从刷新开始时计算；
 * - intervalMs <= 0：关闭定时轮询。
 */
export function useVisibilityAwarePolling(
  isVisible: boolean,
  poll: () => void | Promise<void>,
  intervalMs: number,
  options: VisibilityAwarePollingOptions = {}
): void {
  const { enabled = true, pollOnMount = false, getLastFinishedAt, onPollFinished } = options;
  const active = enabled && isVisible;

  // 定时器始终调用最新回调，避免筛选条件/语言切换后持有旧闭包。
  const pollRef = useRef(poll);
  pollRef.current = poll;

  const getLastFinishedAtRef = useRef(getLastFinishedAt);
  getLastFinishedAtRef.current = getLastFinishedAt;

  const onPollFinishedRef = useRef(onPollFinished);
  onPollFinishedRef.current = onPollFinished;

  const internalLastFinishedRef = useRef<number | null>(null);

  // 默认与当前激活状态一致，保证挂载时不会重复首刷。
  const wasActiveRef = useRef(pollOnMount ? false : active);

  useEffect(() => {
    if (!active) {
      wasActiveRef.current = false;
      return;
    }

    let timer: number | null = null;
    let cancelled = false;

    const schedule = (delayMs: number) => {
      if (cancelled || intervalMs <= 0) return;
      timer = window.setTimeout(async () => {
        try {
          await pollRef.current();
        } finally {
          const finishedAt = Date.now();
          internalLastFinishedRef.current = finishedAt;
          onPollFinishedRef.current?.(finishedAt);
          if (!cancelled) {
            schedule(intervalMs);
          }
        }
      }, delayMs);
    };

    const runRestoreOrSchedule = async () => {
      const wasActive = wasActiveRef.current;
      wasActiveRef.current = true;

      if (intervalMs <= 0) {
        if (!wasActive && pollOnMount) {
          try {
            await pollRef.current();
          } finally {
            const finishedAt = Date.now();
            internalLastFinishedRef.current = finishedAt;
            onPollFinishedRef.current?.(finishedAt);
          }
        }
        return;
      }

      const last = getLastFinishedAtRef.current
        ? getLastFinishedAtRef.current()
        : internalLastFinishedRef.current;

      if (last !== null) {
        const elapsed = Date.now() - last;
        if (elapsed < intervalMs) {
          // 距离上次刷新结束未达到间隔时间：计算出下次刷新的时间点并开始刷新
          const remaining = Math.max(0, intervalMs - elapsed);
          schedule(remaining);
          return;
        }
      }

      // 距离上次结束已超过间隔时间，或尚无刷新记录（且处于恢复激活态）
      if (!wasActive || last !== null) {
        try {
          await pollRef.current();
        } finally {
          const finishedAt = Date.now();
          internalLastFinishedRef.current = finishedAt;
          onPollFinishedRef.current?.(finishedAt);
          if (!cancelled) {
            schedule(intervalMs);
          }
        }
      } else {
        // 挂载初次调度（非恢复激活，且无历史完成记录）
        schedule(intervalMs);
      }
    };

    void runRestoreOrSchedule();

    return () => {
      cancelled = true;
      if (timer !== null) {
        window.clearTimeout(timer);
      }
    };
  }, [active, intervalMs]);
}
