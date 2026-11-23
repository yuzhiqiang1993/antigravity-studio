import { useLayoutEffect, useRef, useState } from 'react';
import type { AccountQuotaSnapshot, ModelQuotaInfo } from '../types';

const MAX_TIMEOUT_MS = 2_147_483_647;

/** Local snapshot-expiry clock, not quota refresh. Use once per accounts page. */
export function useQuotaResetClock(quotas: Record<string, AccountQuotaSnapshot>): number {
  const [, setTick] = useState(0);
  const snapshotRef = useRef({ quotas, nowSeconds: Date.now() / 1000 });
  if (snapshotRef.current.quotas !== quotas) {
    snapshotRef.current = { quotas, nowSeconds: Date.now() / 1000 };
  }

  useLayoutEffect(() => {
    const resets: number[] = [];
    const addReset = (bucket: ModelQuotaInfo) => {
      const seconds = Number.isFinite(bucket.resetTimeEpochSeconds) ? bucket.resetTimeEpochSeconds! :
        bucket.resetTimeIso ? Date.parse(bucket.resetTimeIso) / 1000 : NaN;
      const milliseconds = seconds * 1000;
      if (Number.isFinite(milliseconds)) resets.push(milliseconds);
    };
    Object.values(quotas).forEach((snapshot) => {
      snapshot.groups?.forEach((group) => group.buckets?.forEach(addReset));
      snapshot.models?.forEach(addReset);
    });

    let timer: ReturnType<typeof setTimeout> | undefined;
    let disposed = false;
    const commitNow = (nowMs: number) => {
      const nextSeconds = nowMs / 1000;
      if (snapshotRef.current.nowSeconds === nextSeconds) return;
      snapshotRef.current = { quotas: snapshotRef.current.quotas, nowSeconds: nextSeconds };
      setTick((v) => v + 1);
    };
    const schedule = (now: number) => {
      clearTimeout(timer);
      const next = resets.reduce((nearest, reset) => reset > now ? Math.min(nearest, reset) : nearest, Infinity);
      if (!Number.isFinite(next)) return;
      timer = setTimeout(() => {
        if (disposed) return;
        const current = Date.now();
        // Long waits and early timer delivery only re-arm; they do not render
        // before the boundary. A late wake skips all already-passed resets.
        if (current >= next) commitNow(current);
        schedule(current);
      }, Math.min(MAX_TIMEOUT_MS, Math.max(1, Math.ceil(next - now))));
    };
    const sync = () => {
      if (disposed) return;
      const now = Date.now();
      commitNow(now);
      schedule(now);
    };
    const onVisible = () => {
      if (document.visibilityState !== 'hidden') sync();
    };
    schedule(Date.now());
    window.addEventListener('focus', sync);
    document.addEventListener('visibilitychange', onVisible);
    return () => {
      disposed = true;
      clearTimeout(timer);
      window.removeEventListener('focus', sync);
      document.removeEventListener('visibilitychange', onVisible);
    };
  }, [quotas]);

  return snapshotRef.current.nowSeconds;
}
