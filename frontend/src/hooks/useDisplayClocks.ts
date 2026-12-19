import { createContext, useContext, useState } from 'react';

type FrameTask = (now: number) => void | boolean;
const MARQUEE_FRAME_INTERVAL_MS = 15;
const SECOND_MS = 1_000;

// 卡片边框持续绘制，限制为约 60 fps；数字过渡在抵达目标值时自行结束。
function createFrames(minInterval: number) {
  const tasks = new Set<FrameTask>();
  let raf: number | null = null;
  let last = -Infinity;
  const pauseWhenHidden = minInterval > 0;
  const hidden = () => pauseWhenHidden && document.hidden;

  function schedule() {
    if (raf === null && tasks.size && !hidden() && typeof requestAnimationFrame === 'function') {
      raf = requestAnimationFrame(paint);
    }
  }

  function paint(time: number) {
    raf = null;
    if (!tasks.size || hidden()) return;
    const now = Number.isFinite(time) ? time : performance.now();
    if (now - last >= minInterval) {
      last = now;
      for (const task of tasks) {
        if (task(now) === false) tasks.delete(task);
      }
    }
    if (!tasks.size && pauseWhenHidden) document.removeEventListener('visibilitychange', onVisibilityChange);
    schedule();
  }

  function cancel() {
    if (raf !== null) cancelAnimationFrame(raf);
    raf = null;
    last = -Infinity;
  }

  function onVisibilityChange() {
    cancel();
    if (!hidden()) paint(performance.now());
  }

  return (task: FrameTask) => {
    tasks.add(task);
    if (tasks.size === 1 && pauseWhenHidden) document.addEventListener('visibilitychange', onVisibilityChange);
    schedule();
    return () => {
      tasks.delete(task);
      if (tasks.size) return;
      cancel();
      if (pauseWhenHidden) document.removeEventListener('visibilitychange', onVisibilityChange);
    };
  };
}

function createSecondClock() {
  const listeners = new Set<() => void>();
  let now = Date.now();
  let timer: number | null = null;
  const tick = () => {
    now = Date.now();
    for (const listener of listeners) listener();
  };
  function stop() {
    if (timer !== null) window.clearInterval(timer);
    timer = null;
  }
  function start() {
    if (timer === null) {
      timer = window.setInterval(tick, SECOND_MS);
      tick();
    }
  }
  function onVisibility() {
    if (document.visibilityState === 'hidden') stop();
    else start();
  }
  return {
    now: () => now,
    subscribe(listener: () => void) {
      listeners.add(listener);
      if (listeners.size === 1) {
        document.addEventListener('visibilitychange', onVisibility);
        window.addEventListener('focus', start);
        onVisibility();
      }
      return () => {
        listeners.delete(listener);
        if (listeners.size) return;
        stop();
        document.removeEventListener('visibilitychange', onVisibility);
        window.removeEventListener('focus', start);
      };
    },
  };
}

// 每个窗口独立持有，只在存有订阅时启动定时器。
export function createDisplayClocks() {
  return {
    marquee: createFrames(MARQUEE_FRAME_INTERVAL_MS),
    counter: createFrames(0),
    second: createSecondClock(),
  };
}

export const DisplayClocks = createContext<ReturnType<typeof createDisplayClocks> | null>(null);

export function useDisplayClocks() {
  const shared = useContext(DisplayClocks);
  const [clock] = useState(() => shared ?? createDisplayClocks());
  return shared ?? clock;
}
