import { useCallback, useEffect, useLayoutEffect, useRef, useState, type RefObject } from 'react';
import { flushSync } from 'react-dom';
import { toStableLocalBounds, type Bounds, type HostKey, type Point } from '../../../domain/topology/types';
import { prefersReducedMotion } from '../../../hooks/useReducedMotion';

type MotionSyncRef = RefObject<((durationMs: number) => void) | null>;

function sameBounds(a?: Bounds | null, b?: Bounds | null) {
  return Boolean(a && b && a.x === b.x && a.y === b.y && a.width === b.width && a.height === b.height);
}

function measureElements<K extends string>(elements: Map<K, HTMLElement>, container: HTMLElement) {
  const bounds: Record<string, Bounds> = {};
  for (const [key, el] of elements) {
    if (el.isConnected) bounds[key] = toStableLocalBounds(el, container);
    else elements.delete(key);
  }
  return bounds;
}

function retainUnchanged(prev: Record<string, Bounds>, next: Record<string, Bounds>) {
  const keys = Object.keys(next);
  return keys.length === Object.keys(prev).length && keys.every((key) => sameBounds(prev[key], next[key])) ? prev : next;
}

function useMotionSync(syncAllBounds: () => void, motionSyncRef: MotionSyncRef, reducedMotion: boolean, isTickerCollapsed: boolean) {
  const motionUntilRef = useRef(0);
  const motionRafRef = useRef<number | null>(null);

  const requestMotionSync = useCallback(
    (durationMs: number) => {
      motionUntilRef.current = Math.max(
        motionUntilRef.current,
        performance.now() + (prefersReducedMotion() ? 0 : durationMs)
      );
      if (motionRafRef.current !== null) return;
      const step = () => {
        flushSync(syncAllBounds);
        if (performance.now() < motionUntilRef.current) {
          motionRafRef.current = requestAnimationFrame(step);
        } else {
          motionRafRef.current = null;
        }
      };
      motionRafRef.current = requestAnimationFrame(step);
    },
    [syncAllBounds]
  );

  useEffect(() => {
    if (reducedMotion) {
      if (motionRafRef.current !== null) cancelAnimationFrame(motionRafRef.current);
      motionRafRef.current = null;
      motionUntilRef.current = 0;
      syncAllBounds();
    }
    return () => {
      if (motionRafRef.current !== null) cancelAnimationFrame(motionRafRef.current);
      motionRafRef.current = null;
    };
  }, [reducedMotion, syncAllBounds]);

  useEffect(() => {
    motionSyncRef.current = requestMotionSync;
    return () => {
      if (motionSyncRef.current === requestMotionSync) {
        motionSyncRef.current = null;
      }
    };
  }, [motionSyncRef, requestMotionSync]);

  useEffect(() => {
    requestMotionSync(360);
  }, [isTickerCollapsed, reducedMotion, requestMotionSync]);

  return requestMotionSync;
}

export interface StageMeasurementOptions {
  containerRef: RefObject<HTMLDivElement | null>;
  motionSyncRef: MotionSyncRef;
  reducedMotion: boolean;
  isTickerCollapsed: boolean;
  activeHostKeysSig: string;
  targetCardsSig: string;
  sessionCount: number;
}

export function useTopologyMeasurements({
  containerRef, motionSyncRef, reducedMotion, isTickerCollapsed, activeHostKeysSig, targetCardsSig, sessionCount,
}: StageMeasurementOptions) {
  const hostColumnRef = useRef<HTMLDivElement | null>(null);
  const targetColumnRef = useRef<HTMLDivElement | null>(null);
  const gridRef = useRef<HTMLDivElement | null>(null);
  const [hostBounds, setHostBounds] = useState<Record<string, Bounds>>({});
  const [hubCenterBounds, setHubCenterBounds] = useState<Bounds | null>(null);
  const [targetCardBounds, setTargetCardBounds] = useState<Record<string, Bounds>>({});
  const [idleAnchor, setIdleAnchor] = useState<Point | null>(null);

  const hostElementsMap = useRef<Map<HostKey, HTMLElement>>(new Map());
  const targetCardElementsMap = useRef<Map<string, HTMLElement>>(new Map());
  const hubElementRef = useRef<HTMLElement | null>(null);
  const idleElementRef = useRef<HTMLElement | null>(null);

  const syncAllBounds = useCallback(() => {
    const container = containerRef.current;
    if (!container) return;

    const nextHosts = measureElements(hostElementsMap.current, container);
    const nextTargets = measureElements(targetCardElementsMap.current, container);
    setHostBounds((prev) => retainUnchanged(prev, nextHosts));
    setTargetCardBounds((prev) => retainUnchanged(prev, nextTargets));

    if (hubElementRef.current?.isConnected) {
      const nextHub = toStableLocalBounds(hubElementRef.current, container);
      setHubCenterBounds((prev) => (sameBounds(prev, nextHub) ? prev : nextHub));
    } else {
      hubElementRef.current = null;
      setHubCenterBounds(null);
    }

    if (idleElementRef.current?.isConnected) {
      const b = toStableLocalBounds(idleElementRef.current, container);
      const nextIdle = { x: b.x + 6, y: b.y };
      setIdleAnchor((prev) => (prev && prev.x === nextIdle.x && prev.y === nextIdle.y ? prev : nextIdle));
    } else {
      idleElementRef.current = null;
      setIdleAnchor(null);
    }
  }, [containerRef]);

  useLayoutEffect(() => {
    syncAllBounds();
  }, [activeHostKeysSig, targetCardsSig, sessionCount, syncAllBounds]);

  const requestMotionSync = useMotionSync(syncAllBounds, motionSyncRef, reducedMotion, isTickerCollapsed);
  useLayoutEffect(() => {
    const container = containerRef.current;
    if (!container) return undefined;
    const ro = new ResizeObserver(() => syncAllBounds());
    for (const element of [container, gridRef.current, hostColumnRef.current, targetColumnRef.current]) {
      if (element) ro.observe(element);
    }
    window.addEventListener('resize', syncAllBounds);
    document.addEventListener('visibilitychange', syncAllBounds);
    return () => {
      ro.disconnect();
      window.removeEventListener('resize', syncAllBounds);
      document.removeEventListener('visibilitychange', syncAllBounds);
    };
  }, [containerRef, syncAllBounds]);

  return {
    hostBounds, targetCardBounds, hubCenterBounds, idleAnchor, hostColumnRef, targetColumnRef, gridRef,
    hostElementsMap, targetCardElementsMap, hubElementRef, idleElementRef, syncAllBounds, requestMotionSync,
  };
}
