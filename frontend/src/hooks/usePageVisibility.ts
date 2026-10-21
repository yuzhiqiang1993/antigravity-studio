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
}

/**
 * 仅在页面可见时运行的定时轮询。
 *
 * - 页面隐藏：立即清除定时器，不再产生后台请求；
 * - 页面恢复可见：先立即执行一次，再恢复定时器；
 * - intervalMs <= 0：只保留恢复可见时的一次刷新。
 */
export function useVisibilityAwarePolling(
  isVisible: boolean,
  poll: () => void | Promise<void>,
  intervalMs: number,
  options: VisibilityAwarePollingOptions = {}
): void {
  const { enabled = true, pollOnMount = false } = options;
  const active = enabled && isVisible;

  // 定时器始终调用最新回调，避免筛选条件/语言切换后持有旧闭包。
  const pollRef = useRef(poll);
  pollRef.current = poll;

  // 默认与当前激活状态一致，保证挂载时不会重复首刷。
  const wasActiveRef = useRef(pollOnMount ? false : active);

  useEffect(() => {
    if (!active || intervalMs <= 0) return;
    const timer = window.setInterval(() => {
      void pollRef.current();
    }, intervalMs);
    return () => window.clearInterval(timer);
  }, [active, intervalMs]);

  useEffect(() => {
    const wasActive = wasActiveRef.current;
    wasActiveRef.current = active;
    if (active && !wasActive) {
      void pollRef.current();
    }
  }, [active]);
}
