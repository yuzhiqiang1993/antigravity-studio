import { useEffect, useLayoutEffect, useRef, type RefObject } from 'react';
import { isMyGo, onPreferences } from 'mygo-runtime';
import { StudioApi } from '../ipc/bindings';

export type TrayFlyoutKind = 'panel' | 'menu';

export interface TrayMeasuredSize {
  width: number;
  height: number;
}

export interface TrayFlyoutAutoSizeOptions {
  kind: TrayFlyoutKind;
  measure: () => TrayMeasuredSize | null;
  observeRefs?: Array<RefObject<HTMLElement | null>>;
  layoutKey?: string;
}

function readViewportWidth(): number {
  if (typeof window === 'undefined') return 0;
  const vvWidth = window.visualViewport?.width;
  if (typeof vvWidth === 'number' && Number.isFinite(vvWidth) && vvWidth > 0) {
    return vvWidth;
  }
  return window.innerWidth || 0;
}

function createTrayFlyoutSizeSyncer(
  kind: TrayFlyoutKind,
  measureRef: RefObject<() => TrayMeasuredSize | null>,
) {
  let disposed = false;
  let rafId: number | null = null;
  let inFlight = false;
  let dirty = false;
  let lastSent: { width: number; height: number; viewportWidth: number } | null = null;

  const schedule = () => {
    if (disposed || rafId !== null) return;
    rafId = window.requestAnimationFrame(flush);
  };

  const flush = () => {
    rafId = null;
    if (disposed) return;
    if (inFlight) {
      dirty = true;
      return;
    }

    const measured = measureRef.current();
    const viewportWidth = readViewportWidth();
    if (
      !measured ||
      !Number.isFinite(measured.width) ||
      !Number.isFinite(measured.height) ||
      measured.width < 100 ||
      measured.height < 80 ||
      viewportWidth < 100
    ) {
      return;
    }

    const width = Math.ceil(measured.width);
    const height = Math.ceil(measured.height);
    if (
      lastSent &&
      Math.abs(lastSent.width - width) < 0.5 &&
      Math.abs(lastSent.height - height) < 0.5 &&
      Math.abs(lastSent.viewportWidth - viewportWidth) < 0.5
    ) {
      return;
    }

    lastSent = { width, height, viewportWidth };
    inFlight = true;
    void StudioApi.syncTrayFlyoutSize(kind, width, height, viewportWidth).finally(() => {
      inFlight = false;
      if (!disposed && dirty) {
        dirty = false;
        schedule();
      }
    });
  };

  return {
    schedule,
    forceResync() {
      lastSent = null;
      schedule();
    },
    dispose() {
      disposed = true;
      if (rafId !== null) {
        window.cancelAnimationFrame(rafId);
        rafId = null;
      }
    },
  };
}

/**
 * 托盘浮窗尺寸与缩放同步 Hook：
 * 串行上报内容 CSS 尺寸与当前高精度视口宽度，由宿主结合真实窗口 DIP 宽反算有效倍率，
 * 避免 Windows 系统文本缩放（TextScaleFactor）或同源 WebView 缩放导致内容被裁切。
 */
export function useTrayFlyoutAutoSize({
  kind,
  measure,
  observeRefs,
  layoutKey,
}: TrayFlyoutAutoSizeOptions): void {
  const measureRef = useRef(measure);
  measureRef.current = measure;
  const scheduleRef = useRef<() => void>(() => {});

  useLayoutEffect(() => {
    if (typeof window === 'undefined' || !isMyGo()) return;
    const syncer = createTrayFlyoutSizeSyncer(kind, measureRef);
    scheduleRef.current = syncer.schedule;

    const observer =
      typeof ResizeObserver !== 'undefined' ? new ResizeObserver(syncer.schedule) : null;
    if (observer) {
      if (document.documentElement) observer.observe(document.documentElement);
      for (const ref of observeRefs ?? []) {
        if (ref.current) observer.observe(ref.current);
      }
    }

    const vv = window.visualViewport;
    window.addEventListener('resize', syncer.schedule);
    window.addEventListener('focus', syncer.forceResync);
    document.addEventListener('visibilitychange', syncer.forceResync);
    vv?.addEventListener('resize', syncer.schedule);

    let offPreferences: (() => void) | null = null;
    try {
      offPreferences = onPreferences(syncer.forceResync);
    } catch {
      // 非 MyGo 环境忽略
    }

    let alive = true;
    void document.fonts?.ready?.then(() => {
      if (alive) syncer.schedule();
    });
    syncer.schedule();

    return () => {
      alive = false;
      scheduleRef.current = () => {};
      syncer.dispose();
      observer?.disconnect();
      window.removeEventListener('resize', syncer.schedule);
      window.removeEventListener('focus', syncer.forceResync);
      document.removeEventListener('visibilitychange', syncer.forceResync);
      vv?.removeEventListener('resize', syncer.schedule);
      try {
        offPreferences?.();
      } catch {
        // 忽略解绑异常
      }
    };
  }, [kind]);

  useEffect(() => {
    scheduleRef.current();
  }, [layoutKey]);
}
