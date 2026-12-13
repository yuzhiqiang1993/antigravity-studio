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

  // 回调变更不重置计时，刷新完成后使用当前页面的间隔和可见性。
  const callbacks = useRef({ poll, getLastFinishedAt, onPollFinished });
  callbacks.current = { poll, getLastFinishedAt, onPollFinished };
  const internalLastFinished = useRef<number | null>(null);
  const wasActiveRef = useRef(!pollOnMount && active);
  const inFlight = useRef(false);
  const scheduleNext = useRef<(() => void) | null>(null);

  useEffect(() => {
    const wasActive = wasActiveRef.current;
    wasActiveRef.current = active;
    if (!active) return;

    let timer: number | null = null;
    const run = async () => {
      if (inFlight.current || !scheduleNext.current) return;
      inFlight.current = true;
      try {
        await callbacks.current.poll();
      } catch (error) {
        console.warn('[useVisibilityAwarePolling] poll failed:', error);
      } finally {
        inFlight.current = false;
        const finishedAt = Date.now();
        internalLastFinished.current = finishedAt;
        callbacks.current.onPollFinished?.(finishedAt);
        scheduleNext.current?.();
      }
    };
    const schedule = (delay: number) => {
      if (intervalMs > 0) timer = window.setTimeout(run, delay);
    };
    scheduleNext.current = () => schedule(intervalMs);

    // 上一轮仍在执行时，只接管完成后的调度，不再启动并行请求。
    if (!inFlight.current) {
      if (intervalMs <= 0) {
        if (!wasActive && pollOnMount) void run();
      } else {
        const readLast = callbacks.current.getLastFinishedAt;
        const last = readLast ? readLast() : internalLastFinished.current;
        const delay = last === null
          ? (wasActive ? intervalMs : 0)
          : intervalMs - (Date.now() - last);
        if (delay > 0) schedule(delay);
        else void run();
      }
    }

    return () => {
      scheduleNext.current = null;
      if (timer !== null) window.clearTimeout(timer);
    };
  }, [active, intervalMs]);
}
