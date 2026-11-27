/**
 * 基于浏览器原生 Web Animations API (WAAPI) 的轻量动效内核。
 *
 * 仅覆盖应用所需的轻量 UI 补间（transform、opacity/autoAlpha、width/height、交错延迟与循环悬浮），
 * 零第三方依赖、完全兼容 AGPL-3.0，并支持进行中动画的无缝打断与当前值接力。
 */

export type MotionTarget =
  | Element
  | null
  | undefined
  | ReadonlyArray<Element | null | undefined>;

export interface MotionVars {
  x?: number;
  y?: number;
  scale?: number;
  rotation?: number;
  opacity?: number;
  autoAlpha?: number;
  width?: number | string;
  height?: number | string;
  display?: string;
  overflow?: string;
  transformOrigin?: string;
  duration?: number;
  delay?: number;
  ease?: string;
  stagger?: number | { amount: number };
  repeat?: number;
  yoyo?: boolean;
  overwrite?: 'auto' | boolean;
  clearProps?: string;
  onUpdate?: () => void;
  onComplete?: () => void;
  onInterrupt?: () => void;
}

export interface MotionHandle {
  kill: () => void;
}

interface TransformState {
  x: number;
  y: number;
  scale: number;
  rotation: number;
}

interface ElementMotionState extends TransformState {
  opacity?: number;
  width?: number | string;
  height?: number | string;
}

interface ActiveTrack {
  props: Set<string>;
  from: Partial<ElementMotionState>;
  to: Partial<ElementMotionState>;
  animation: Animation | null;
  rafId: number | null;
  stop: (interrupted: boolean) => void;
}

const EASE_MAP: Record<string, string> = {
  linear: 'linear',
  'power1.in': 'cubic-bezier(0.32, 0, 0.67, 0)',
  'power1.out': 'cubic-bezier(0.33, 1, 0.68, 1)',
  'power2.in': 'cubic-bezier(0.55, 0.085, 0.68, 0.53)',
  'power2.out': 'cubic-bezier(0.22, 1, 0.36, 1)',
  'power3.out': 'cubic-bezier(0.16, 1, 0.3, 1)',
  'power3.inOut': 'cubic-bezier(0.645, 0.045, 0.355, 1)',
  'sine.out': 'cubic-bezier(0.61, 1, 0.88, 1)',
  'sine.inOut': 'cubic-bezier(0.37, 0, 0.63, 1)',
  'back.out(1.8)': 'cubic-bezier(0.34, 1.56, 0.64, 1)',
};

const ANIMATABLE_KEYS = ['x', 'y', 'scale', 'rotation', 'opacity', 'autoAlpha', 'width', 'height'] as const;
const elementStates = new WeakMap<Element, ElementMotionState>();
const activeTracks = new WeakMap<Element, Set<ActiveTrack>>();

function resolveTargets(target: MotionTarget): HTMLElement[] {
  if (!target) return [];
  const raw = Array.isArray(target) ? target : [target];
  return raw.filter((item): item is HTMLElement => Boolean(item));
}

function getState(el: HTMLElement): ElementMotionState {
  let state = elementStates.get(el);
  if (!state) {
    state = { x: 0, y: 0, scale: 1, rotation: 0 };
    elementStates.set(el, state);
  }
  return state;
}

function getTracks(el: HTMLElement): Set<ActiveTrack> {
  let set = activeTracks.get(el);
  if (!set) {
    set = new Set();
    activeTracks.set(el, set);
  }
  return set;
}

function formatTransform(state: TransformState): string {
  const parts: string[] = [];
  if (state.x !== 0 || state.y !== 0) parts.push(`translate3d(${state.x}px, ${state.y}px, 0)`);
  if (state.scale !== 1) parts.push(`scale(${state.scale})`);
  if (state.rotation !== 0) parts.push(`rotate(${state.rotation}deg)`);
  return parts.length > 0 ? parts.join(' ') : 'none';
}

function toSizeValue(val: number | string): string {
  return typeof val === 'number' ? `${val}px` : val;
}

function readOpacity(el: HTMLElement, state: ElementMotionState): number {
  if (state.opacity !== undefined) return state.opacity;
  const inline = el.style?.opacity;
  if (inline !== undefined && inline !== '') {
    const parsed = Number(inline);
    if (!Number.isNaN(parsed)) return parsed;
  }
  if (typeof window !== 'undefined' && typeof window.getComputedStyle === 'function') {
    try {
      const computed = Number(window.getComputedStyle(el).opacity);
      if (!Number.isNaN(computed)) return computed;
    } catch {
      // ignore non-DOM test doubles
    }
  }
  return 1;
}

function clearElementProps(el: HTMLElement, clearProps: string) {
  const state = getState(el);
  for (const raw of clearProps.split(',')) {
    const prop = raw.trim().toLowerCase();
    if (!prop) continue;
    if (prop === 'all') {
      el.style?.removeProperty?.('transform');
      el.style?.removeProperty?.('opacity');
      el.style?.removeProperty?.('visibility');
      state.x = 0;
      state.y = 0;
      state.scale = 1;
      state.rotation = 0;
      state.opacity = undefined;
      continue;
    }
    if (prop === 'transform') {
      if (el.style) el.style.transform = '';
      state.x = 0;
      state.y = 0;
      state.scale = 1;
      state.rotation = 0;
    } else if (prop === 'opacity') {
      if (el.style) el.style.opacity = '';
      state.opacity = undefined;
    } else if (prop === 'visibility') {
      if (el.style) el.style.visibility = '';
    } else if (prop === 'width') {
      if (el.style) el.style.width = '';
      state.width = undefined;
    } else if (prop === 'height') {
      if (el.style) el.style.height = '';
      state.height = undefined;
    }
  }
}

function applyStaticVars(el: HTMLElement, vars: MotionVars) {
  const state = getState(el);
  if (vars.display !== undefined && el.style) el.style.display = vars.display;
  if (vars.overflow !== undefined && el.style) el.style.overflow = vars.overflow;
  if (vars.transformOrigin !== undefined && el.style) el.style.transformOrigin = vars.transformOrigin;

  let touchedTransform = false;
  if (vars.x !== undefined) { state.x = vars.x; touchedTransform = true; }
  if (vars.y !== undefined) { state.y = vars.y; touchedTransform = true; }
  if (vars.scale !== undefined) { state.scale = vars.scale; touchedTransform = true; }
  if (vars.rotation !== undefined) { state.rotation = vars.rotation; touchedTransform = true; }
  if (touchedTransform && el.style) {
    el.style.transform = formatTransform(state);
  }

  const alpha = vars.autoAlpha !== undefined ? vars.autoAlpha : vars.opacity;
  if (alpha !== undefined) {
    state.opacity = alpha;
    if (el.style) {
      el.style.opacity = String(alpha);
      if (vars.autoAlpha !== undefined) {
        el.style.visibility = alpha === 0 ? 'hidden' : 'visible';
      }
    }
  }

  if (vars.width !== undefined) {
    state.width = vars.width;
    if (el.style) el.style.width = toSizeValue(vars.width);
  }
  if (vars.height !== undefined) {
    state.height = vars.height;
    if (el.style) el.style.height = toSizeValue(vars.height);
  }
  if (vars.clearProps) {
    clearElementProps(el, vars.clearProps);
  }
}

function sampleProgress(track: ActiveTrack): number {
  const timing = track.animation?.effect?.getComputedTiming?.();
  if (typeof timing?.progress === 'number' && !Number.isNaN(timing.progress)) {
    return timing.progress;
  }
  return 0;
}

function syncInterruptedTrack(el: HTMLElement, track: ActiveTrack) {
  const progress = sampleProgress(track);
  const state = getState(el);
  const lerp = (fromVal: number | undefined, toVal: number | undefined): number | undefined => {
    if (fromVal === undefined || toVal === undefined) return undefined;
    return fromVal + (toVal - fromVal) * progress;
  };
  const nextX = lerp(track.from.x, track.to.x);
  const nextY = lerp(track.from.y, track.to.y);
  const nextScale = lerp(track.from.scale, track.to.scale);
  const nextRotation = lerp(track.from.rotation, track.to.rotation);
  const nextOpacity = lerp(track.from.opacity, track.to.opacity);
  if (nextX !== undefined) state.x = nextX;
  if (nextY !== undefined) state.y = nextY;
  if (nextScale !== undefined) state.scale = nextScale;
  if (nextRotation !== undefined) state.rotation = nextRotation;
  if (nextOpacity !== undefined) state.opacity = nextOpacity;
}

function collectAnimatedProps(vars: MotionVars): Set<string> {
  const props = new Set<string>();
  for (const key of ANIMATABLE_KEYS) {
    if (vars[key] !== undefined) props.add(key);
  }
  return props;
}

function stopMatchingTracks(el: HTMLElement, props?: Set<string>) {
  const set = activeTracks.get(el);
  if (!set || set.size === 0) return;
  for (const track of Array.from(set)) {
    if (!props) {
      track.stop(true);
      continue;
    }
    for (const p of props) {
      if (
        track.props.has(p) ||
        ((p === 'opacity' || p === 'autoAlpha') && (track.props.has('opacity') || track.props.has('autoAlpha')))
      ) {
        track.stop(true);
        break;
      }
    }
  }
}

function resolveDelayMs(vars: MotionVars, index: number, total: number): number {
  const base = (vars.delay ?? 0) * 1000;
  if (!vars.stagger || total <= 1) return base;
  if (typeof vars.stagger === 'number') return base + vars.stagger * 1000 * index;
  return base + (vars.stagger.amount * 1000 * index) / (total - 1);
}

function buildKeyframes(el: HTMLElement, state: ElementMotionState, toVars: MotionVars): {
  fromFrame: Keyframe;
  toFrame: Keyframe;
  fromSnap: Partial<ElementMotionState>;
  toSnap: Partial<ElementMotionState>;
} {
  const fromFrame: Keyframe = {};
  const toFrame: Keyframe = {};
  const fromSnap: Partial<ElementMotionState> = {};
  const toSnap: Partial<ElementMotionState> = {};

  const hasTransform =
    toVars.x !== undefined ||
    toVars.y !== undefined ||
    toVars.scale !== undefined ||
    toVars.rotation !== undefined;

  if (hasTransform) {
    const startT: TransformState = { x: state.x, y: state.y, scale: state.scale, rotation: state.rotation };
    const endT: TransformState = {
      x: toVars.x ?? state.x,
      y: toVars.y ?? state.y,
      scale: toVars.scale ?? state.scale,
      rotation: toVars.rotation ?? state.rotation,
    };
    fromFrame.transform = formatTransform(startT);
    toFrame.transform = formatTransform(endT);
    Object.assign(fromSnap, startT);
    Object.assign(toSnap, endT);
  }

  const targetAlpha = toVars.autoAlpha !== undefined ? toVars.autoAlpha : toVars.opacity;
  if (targetAlpha !== undefined) {
    const startAlpha = readOpacity(el, state);
    fromFrame.opacity = startAlpha;
    toFrame.opacity = targetAlpha;
    fromSnap.opacity = startAlpha;
    toSnap.opacity = targetAlpha;
  }

  if (toVars.width !== undefined) {
    const startW = state.width !== undefined ? toSizeValue(state.width) : `${el.offsetWidth}px`;
    fromFrame.width = startW;
    toFrame.width = toSizeValue(toVars.width);
  }
  if (toVars.height !== undefined) {
    const startH = state.height !== undefined ? toSizeValue(state.height) : `${el.offsetHeight}px`;
    fromFrame.height = startH;
    toFrame.height = toSizeValue(toVars.height);
  }
  return { fromFrame, toFrame, fromSnap, toSnap };
}

function startElementAnimation(
  el: HTMLElement,
  toVars: MotionVars,
  delayMs: number,
  onDone: () => void,
): ActiveTrack {
  const props = collectAnimatedProps(toVars);
  if (toVars.overwrite) stopMatchingTracks(el, props);
  if (toVars.display !== undefined && el.style) el.style.display = toVars.display;
  if (toVars.overflow !== undefined && el.style) el.style.overflow = toVars.overflow;
  if (toVars.transformOrigin !== undefined && el.style) el.style.transformOrigin = toVars.transformOrigin;
  if (toVars.autoAlpha !== undefined && toVars.autoAlpha > 0 && el.style) {
    el.style.visibility = 'visible';
  }

  const state = getState(el);
  const { fromFrame, toFrame, fromSnap, toSnap } = buildKeyframes(el, state, toVars);
  const durationMs = Math.max(0, (toVars.duration ?? 0.3) * 1000);
  const easing = EASE_MAP[toVars.ease ?? 'power2.out'] ?? toVars.ease ?? 'cubic-bezier(0.22, 1, 0.36, 1)';
  const infinite = toVars.repeat === -1;
  const iterations = infinite ? Infinity : toVars.repeat ? toVars.repeat + 1 : 1;
  const direction: PlaybackDirection = toVars.yoyo ? 'alternate' : 'normal';
  const tracks = getTracks(el);

  let settled = false;
  const track: ActiveTrack = {
    props,
    from: fromSnap,
    to: toSnap,
    animation: null,
    rafId: null,
    stop: (interrupted: boolean) => {
      if (settled) return;
      settled = true;
      tracks.delete(track);
      if (track.rafId !== null && typeof cancelAnimationFrame === 'function') {
        cancelAnimationFrame(track.rafId);
        track.rafId = null;
      }
      if (interrupted) {
        syncInterruptedTrack(el, track);
        track.animation?.cancel();
        toVars.onInterrupt?.();
      } else {
        track.animation?.cancel();
      }
    },
  };

  if (typeof el.animate !== 'function' || (durationMs === 0 && delayMs === 0)) {
    applyStaticVars(el, toVars);
    onDone();
    return track;
  }

  const animation = el.animate([fromFrame, toFrame], {
    duration: Math.max(1, durationMs),
    delay: delayMs,
    easing,
    iterations,
    direction,
    fill: infinite ? 'none' : 'both',
  });
  track.animation = animation;
  tracks.add(track);

  if (toVars.onUpdate && typeof requestAnimationFrame === 'function') {
    const step = () => {
      if (settled) return;
      toVars.onUpdate?.();
      track.rafId = requestAnimationFrame(step);
    };
    track.rafId = requestAnimationFrame(step);
  }

  animation.onfinish = () => {
    if (settled) return;
    settled = true;
    tracks.delete(track);
    if (track.rafId !== null && typeof cancelAnimationFrame === 'function') {
      cancelAnimationFrame(track.rafId);
      track.rafId = null;
    }
    applyStaticVars(el, toVars);
    animation.cancel();
    onDone();
  };

  return track;
}

function animateTargets(target: MotionTarget, fromVars: MotionVars | null, toVars: MotionVars): MotionHandle {
  const elements = resolveTargets(target);
  if (elements.length === 0) return { kill: () => {} };

  if (fromVars) {
    const props = collectAnimatedProps(fromVars);
    for (const el of elements) {
      stopMatchingTracks(el, props);
      applyStaticVars(el, fromVars);
    }
  }

  let remaining = elements.length;
  let killed = false;
  const finishOne = () => {
    if (killed) return;
    remaining -= 1;
    if (remaining === 0) toVars.onComplete?.();
  };

  const started = elements.map((el, idx) =>
    startElementAnimation(el, toVars, resolveDelayMs(toVars, idx, elements.length), finishOne),
  );

  return {
    kill: () => {
      killed = true;
      for (const track of started) track.stop(true);
    },
  };
}

export const webMotion = {
  set(target: MotionTarget, vars: MotionVars): void {
    for (const el of resolveTargets(target)) {
      applyStaticVars(el, vars);
    }
  },
  to(target: MotionTarget, vars: MotionVars): MotionHandle {
    return animateTargets(target, null, vars);
  },
  fromTo(target: MotionTarget, fromVars: MotionVars, toVars: MotionVars): MotionHandle {
    return animateTargets(target, fromVars, toVars);
  },
  killTweensOf(target: MotionTarget, property?: string): void {
    const props = property ? new Set([property]) : undefined;
    for (const el of resolveTargets(target)) {
      stopMatchingTracks(el, props);
    }
  },
  isTweening(target: Element | null | undefined): boolean {
    if (!target) return false;
    return (activeTracks.get(target)?.size ?? 0) > 0;
  },
  getProperty(target: Element | null | undefined, property: 'x' | 'y' | 'scale' | 'rotation' | 'opacity' | 'autoAlpha'): number {
    if (!target) return 0;
    const el = target as HTMLElement;
    const state = getState(el);
    const tracks = activeTracks.get(el);
    if (tracks) {
      for (const track of tracks) {
        const key = property === 'autoAlpha' ? 'opacity' : property;
        if (track.props.has(property) || track.props.has(key)) {
          const fromVal = track.from[key];
          const toVal = track.to[key];
          if (fromVal !== undefined && toVal !== undefined) {
            return fromVal + (toVal - fromVal) * sampleProgress(track);
          }
        }
      }
    }
    if (property === 'opacity' || property === 'autoAlpha') {
      return readOpacity(el, state);
    }
    return state[property];
  },
};
