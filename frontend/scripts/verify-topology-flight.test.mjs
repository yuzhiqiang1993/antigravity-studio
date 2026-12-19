import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import test from 'node:test';
import ts from 'typescript';
import { Palettes } from '../src/theme/palettes.ts';
import { hostReturnColor } from '../src/screens/Overview/components/hostTheme.ts';
import { hasDeliveredReply, isPhaseInFlight, isZeroPoint, ZERO_POINT } from '../src/domain/topology/types.ts';

// Run the actual geometry, flight engine and canvas with a deterministic clock.
// The canvas double checks lifecycle/coordinates, not browser visual appearance.
const code = [
  'TopologyMotionLifecycle.ts',
  'TopologyFlightPackets.ts',
  'canvasColorUtils.ts',
  'topologyBezierMath.ts',
  'topologyCablePainter.ts',
  'TopologyCanvas.tsx',
  'HubCenterVisual.tsx',
  'StudioGatewayHub.tsx',
  'TopologyCardMotion.ts',
].map((name) => {
  const file = new URL(`../src/screens/Overview/components/${name}`, import.meta.url);
  const source = ts.createSourceFile(file.pathname, readFileSync(file, 'utf8'), ts.ScriptTarget.Latest, true);
  const body = source.statements.filter((node) => !ts.isImportDeclaration(node) && !ts.isExportDeclaration(node))
    .map((node) => node.getText(source)).join('\n').replace(/^export /gm, '')
    .replaceAll('import.meta.env.DEV', 'false');
  return ts.transpileModule(body, { compilerOptions: { target: ts.ScriptTarget.ES2022, jsx: ts.JsxEmit.React } }).outputText;
}).join('\n');

function setup(component = 'TopologyCanvas') {
  let now = 0;
  const frames = new Map();
  const timers = new Map();
  let frameId = 0;
  let timerId = 0;
  let focused = true;
  const visibilityListeners = new Set();
  const focusListeners = new Set();
  const blurListeners = new Set();
  const document = {
    documentElement: {}, hidden: false,
    hasFocus: () => focused,
    addEventListener(type, listener) { if (type === 'visibilitychange') visibilityListeners.add(listener); },
    removeEventListener(type, listener) { if (type === 'visibilitychange') visibilityListeners.delete(listener); },
  };
  const cleanups = [];
  const effects = [];
  const effectDeps = [];
  let effectIndex = 0;
  const states = [];
  let stateIndex = 0;
  let tree;
  const motionListeners = new Set();
  let appReducedMotion = false;
  let systemReducedMotion = false;
  const arcs = [];
  const strokes = [];
  const stats = { clears: 0, paths: 0, curves: 0, frames: 0 };
  const refs = [];
  let refIndex = 0;
  let mounted = false;
  let currentProps;
  let theme = '#0284C7';
  const media = {
    get matches() { return systemReducedMotion; },
    set matches(value) { systemReducedMotion = value; motionListeners.forEach((fn) => fn()); },
  };
  const tentacles = Array.from({ length: 4 }, () => ({ setAttribute(key, value) { this[key] = value; } }));
  const observers = [];
  class Path2D {
    commands = [];
    constructor() { stats.paths++; }
    moveTo(...args) { this.commands.push(['moveTo', ...args]); }
    bezierCurveTo(...args) { stats.curves++; this.commands.push(['bezierCurveTo', ...args]); }
  }
  const ctx = {
    save() {}, restore() {}, setTransform() {}, beginPath() {}, moveTo() {}, bezierCurveTo() {}, translate() {}, rotate() {},
    stroke(path) { strokes.push({ path, color: this.strokeStyle, width: this.lineWidth, dash: this.lineDashOffset }); },
    fill() {}, setLineDash() {},
    createRadialGradient: () => ({ addColorStop() {} }),
    clearRect() { stats.clears++; arcs.length = 0; strokes.length = 0; },
    arc(x, y, radius) { arcs.push({ x, y, radius }); },
  };
  const canvas = {
    getContext: () => ctx, closest: () => null, style: {},
    querySelectorAll: () => tentacles,
    getBoundingClientRect: () => ({ width: 800, height: 400 }),
  };
  const window = {
    devicePixelRatio: 1, matchMedia: () => media,
    requestAnimationFrame(callback) { stats.frames++; frames.set(++frameId, callback); return frameId; },
    cancelAnimationFrame(id) { frames.delete(id); },
    setTimeout(callback, delay = 0) {
      const id = ++timerId;
      timers.set(id, { callback, dueAt: now + Math.max(0, delay) });
      return id;
    },
    clearTimeout(id) { timers.delete(id); },
    addEventListener(type, listener) {
      if (type === 'focus') focusListeners.add(listener);
      if (type === 'blur') blurListeners.add(listener);
    },
    removeEventListener(type, listener) {
      if (type === 'focus') focusListeners.delete(listener);
      if (type === 'blur') blurListeners.delete(listener);
    },
  };
  const Observer = class {
    constructor(callback) { this.callback = callback; observers.push(this); }
    observe() {} disconnect() {}
  };
  const tweens = new Set();
  const targetsOf = (target) => Array.isArray(target) ? target : [target];
  const webMotion = {
    set(target, values) { targetsOf(target).forEach((element) => Object.assign(element, values)); },
    getProperty: (target, property) => target[property] ?? 0,
    to(target, values) {
      const tween = { targets: targetsOf(target), values, kill() { tweens.delete(this); values.onInterrupt?.(); } };
      tweens.add(tween);
      return tween;
    },
    fromTo(target, from, to) { this.set(target, from); return this.to(target, to); },
    killTweensOf(target, property) {
      for (const tween of tweens) {
        if (tween.targets.some((element) => targetsOf(target).includes(element)) && (!property || property in tween.values)) tween.kill();
      }
    },
  };
  const dependencies = {
    React: { createElement: (type, props, ...children) => ({ type, props, children }) },
    useRef: (value) => {
      const index = refIndex++;
      // Simulate only DOM refs being attached; callback refs must retain their initial null.
      const domRef = index === 0 || (component === 'HubCenterVisual' && index === 2);
      return refs[index] ??= { current: value === null && domRef ? canvas : value };
    },
    useEffect: (fn, deps) => {
      const index = effectIndex++;
      if (!mounted || !deps || deps.some((dep, i) => dep !== effectDeps[index]?.[i])) {
        cleanups[index]?.();
        effects[index] = fn;
        effectDeps[index] = deps;
        cleanups[index] = fn();
      }
    },
    webMotion,
    useReducedMotion: () => appReducedMotion || systemReducedMotion,
    useId: () => 'hub',
    useState: (value) => {
      const index = stateIndex++;
      if (!mounted) states[index] = value;
      return [states[index], (next) => { states[index] = next; render(currentProps); }];
    },
    prefersReducedMotion: () => appReducedMotion || systemReducedMotion,
    subscribeReducedMotion: (fn) => { motionListeners.add(fn); return () => motionListeners.delete(fn); },
    requestAnimationFrame: window.requestAnimationFrame,
    cancelAnimationFrame: window.cancelAnimationFrame,
    window, document,
    getComputedStyle: () => ({ getPropertyValue: () => theme }),
    MutationObserver: Observer, ResizeObserver: Observer, Path2D,
    performance: { now: () => now }, Date: { now: () => now },
    ZERO_POINT, isZeroPoint, isPhaseInFlight, hasDeliveredReply,
    hostReturnColor, Palettes,
    lightenColor: (color) => color,
  };
  dependencies.useLayoutEffect = dependencies.useEffect;
  const api = new Function(...Object.keys(dependencies), `${code}\nreturn {
    TopologyFlightPackets, packetProgress, packetTravel, positionOnCable, TopologyCanvas,
    createCablePaths, ...createCablePaths(), HubCenterVisual,
    CardMotion: ({ ref, options }) => useTopologyCardMotion(ref, options),
    ListFlip: ({ ref, layoutKey, onMotion }) => useTopologyListFlip(ref, layoutKey, onMotion),
  };`)(...Object.values(dependencies));
  const render = (props) => {
    currentProps = props;
    refIndex = 0;
    effectIndex = 0;
    stateIndex = 0;
    tree = api[component](props);
    mounted = true;
  };
  return {
    ...api, arcs, strokes, stats, media, window, canvas, tentacles, tweens,
    render,
    TopologyCanvas: render,
    HubCenterVisual: render,
    get pendingFrame() { return frames.size + timers.size > 0; },
    get pendingFrameCount() { return frames.size + timers.size; },
    get pendingRafCount() { return frames.size; },
    get pendingTimerCount() { return timers.size; },
    setHidden(hidden) { document.hidden = hidden; visibilityListeners.forEach((fn) => fn()); },
    setFocused(value) {
      focused = value;
      (value ? focusListeners : blurListeners).forEach((fn) => fn());
    },
    hover(value) { tree.props[value ? 'onMouseEnter' : 'onMouseLeave'](); },
    get subscriptions() { return motionListeners.size; },
    setReducedMotion(value) { appReducedMotion = value; motionListeners.forEach((fn) => fn()); },
    resize() { observers.forEach((observer) => observer.callback()); },
    rerender(patch) { render({ ...currentProps, ...patch }); },
    setTheme(color) { theme = color; observers[0].callback(); },
    tick(ms) {
      now = ms;
      for (const [id, callback] of [...frames]) {
        if (!frames.delete(id)) continue;
        callback(now);
      }
      for (const [id, timer] of [...timers]) {
        if (timer.dueAt > now) continue;
        if (!timers.delete(id)) continue;
        timer.callback();
      }
    },
    replayEffects() {
      cleanups.forEach((fn) => fn?.());
      cleanups.length = 0;
      effects.forEach((fn) => cleanups.push(fn()));
    },
    dispose() { cleanups.forEach((fn) => fn?.()); },
  };
}

const track = {
  from: { x: 10, y: 100 }, hubLeft: { x: 110, y: 100 },
  hubRight: { x: 410, y: 100 }, to: { x: 610, y: 100 },
};
const session = (requestId, phase = 'STREAMING_BACK', exitAlpha = 1) => ({ requestId, phase, exitAlpha, sourceHost: 'extension' });
function update(engine, sessions, now, animate = true) {
  return engine.update(sessions, sessions.map(() => track.from), sessions.map(() => track.to),
    sessions.map(() => track.hubLeft), sessions.map(() => track.hubRight), now, animate);
}
const near = (actual, expected, tolerance = 0.02) => assert.ok(Math.abs(actual - expected) < tolerance, `${actual} ≈ ${expected}`);

test('both directions traverse the hub width at the same arc-length speed', () => {
  const { buildCablePath, positionOnCable, packetTravel } = setup();
  const path = buildCablePath(track);
  near(path.length, 600);
  for (const forward of [true, false]) {
    for (let step = 0; step <= 60; step++) {
      const progress = step / 60;
      const travel = packetTravel(progress, forward, path.left.length, path.hub.length, path.right.length);
      const distance = (forward ? progress : 1 - progress) * path.length;
      near(positionOnCable(path, distance).x, 10 + distance);
      if (distance > 100 && distance < 400) assert.equal(travel.side, 'hub');
    }
  }
  // A tail can still be on the preceding segment when the head crosses a join.
  for (const join of [100, 400]) {
    near(positionOnCable(path, join + 2).x - positionOnCable(path, join - 9).x, 11);
  }
  const curved = buildCablePath({ ...track, from: { x: 10, y: 25 }, to: { x: 610, y: 260 } });
  assert.ok(curved.length > path.length);
  assert.deepEqual(positionOnCable(curved, 0), { x: 10, y: 25 });
  assert.deepEqual(positionOnCable(curved, curved.length), { x: 610, y: 260 });
  for (const join of [curved.left.length, curved.left.length + curved.hub.length]) {
    const before = positionOnCable(curved, join - 0.01);
    const after = positionOnCable(curved, join + 0.01);
    assert.ok(Math.hypot(after.x - before.x, after.y - before.y) < 0.03);
  }
});

test('new requests, shared slots, phase changes and retirement do not truncate flights', () => {
  const { TopologyFlightPackets, packetProgress } = setup();
  const engine = new TopologyFlightPackets();
  update(engine, [session('a', 'DISPATCHING')], 0);
  let packets = update(engine, [session('a'), session('b')], 300);
  assert.equal(packets.length, 4);
  near(packetProgress(packets.find((p) => p.requestId === 'a' && p.isForward), 300), 0.2);
  packets = update(engine, [session('a', 'FAILED', 0), session('b', 'COMPLETED')], 800);
  assert.equal(packets.length, 4);
  packets = update(engine, [], 1517);
  const outbound = packets.find((p) => p.requestId === 'a' && p.isForward);
  assert.equal(packetProgress(outbound, 1517), 1, 'deliver endpoint even when a frame overshoots');
  packets = update(engine, [], 1533);
  assert.ok(!packets.some((p) => p.requestId === 'a' && p.isForward));
  assert.equal(packets.length, 3);
  packets = update(engine, [], 1917);
  assert.ok(packets.every((p) => packetProgress(p, 1917) === 1));
  assert.equal(update(engine, [], 1933).length, 0);
});

test('late frames launch at the start, without backdating or replaying missed cycles', () => {
  const { TopologyFlightPackets, packetProgress } = setup();
  const engine = new TopologyFlightPackets();
  update(engine, [session('a')], 0);
  const packets = update(engine, [session('a')], 10000);
  const newReplies = packets.filter((p) => !p.isForward && p.startedAtMs > 0);
  assert.equal(newReplies.length, 1);
  assert.equal(packetProgress(newReplies[0], 10000), 0);
  assert.equal(update(engine, [session('a')], 10016, false).length, 0);
  engine.reset();
  assert.equal(update(engine, [], 10032).length, 0);
});

test('mount snapshot never replays requests or completed replies; live streaming resumes normally', () => {
  const { TopologyFlightPackets } = setup();
  const sessions = ['DISPATCHING', 'THINKING', 'STREAMING_BACK', 'COMPLETED', 'FAILED']
    .map((phase) => session(phase, phase));
  const engine = new TopologyFlightPackets();
  engine.initialize(sessions, 0);
  assert.deepEqual(update(engine, sessions, 0), []);
  assert.deepEqual(update(engine, sessions, 1599), []);
  const packets = update(engine, sessions, 1600);
  assert.deepEqual(packets.map((p) => [p.requestId, p.isForward, p.startedAtMs]), [['STREAMING_BACK', false, 1600]]);
  engine.initialize(sessions, 1700);
  assert.deepEqual(update(engine, sessions, 1700), [], 'remount resets flights, not historical events');
});

test('baseline survives missing anchors; new requests and subsequent replies still get full flights', () => {
  const { TopologyFlightPackets, packetProgress } = setup();
  const engine = new TopologyFlightPackets();
  const sessions = [session('old', 'THINKING'), session('done', 'COMPLETED')];
  engine.initialize(sessions, 0);
  assert.deepEqual(engine.update(sessions, [], [], [], [], 0, true), []);
  assert.deepEqual(update(engine, sessions, 100), []);
  sessions[0] = session('old', 'COMPLETED');
  sessions.push(session('new', 'DISPATCHING'));
  const packets = update(engine, sessions, 200);
  assert.deepEqual(packets.map((p) => [p.requestId, p.isForward]), [['old', false], ['new', true]]);
  assert.ok(packets.every((p) => packetProgress(p, 200) === 0));
  assert.equal(update(engine, sessions, 300).length, 2, 'polling does not replay either flight');
});

test('canvas re-entry and StrictMode effect replay do not launch historical balls', () => {
  for (let visit = 0; visit < 2; visit++) {
    const api = setup();
    api.TopologyCanvas({
      hostAnchors: [], hubLeftAnchors: [], hostTypes: [], activeHostIndices: new Set(),
      sessionHostAnchors: [track.from], sessionHubLeftAnchors: [track.hubLeft],
      hubRightAnchors: [track.hubRight], sessionAnchors: [track.to],
      sessions: [session('done', 'COMPLETED')],
      idleSessionAnchor: null, isDark: false, sessionColors: new Map([['done', '#FF0000']]),
    });
    const hasBall = () => api.arcs.some((arc) => arc.radius === 3.8);
    assert.equal(hasBall(), false);
    api.tick(300);
    assert.equal(hasBall(), false);
    api.replayEffects();
    api.tick(600);
    assert.equal(hasBall(), false);
    api.tick(2000);
    assert.equal(hasBall(), false);
    api.dispose();
  }
});

function mountScene(api, overrides = {}) {
  api.TopologyCanvas({
    hostAnchors: [], hubLeftAnchors: [], hostTypes: [], activeHostIndices: new Set(),
    sessionHostAnchors: [track.from], sessionHubLeftAnchors: [track.hubLeft],
    hubRightAnchors: [track.hubRight], sessionAnchors: [track.to],
    sessions: [session('a', 'THINKING')],
    idleSessionAnchor: null, isDark: false, sessionColors: new Map([['a', '#FF0000']]),
    ...overrides,
  });
}

test('native stroke paths keep the original curves, share geometry and bound layout-animation cache growth', () => {
  const api = setup();
  const path = api.buildStrokePath(track.from, track.hubLeft, track.hubRight, track.to);
  assert.deepEqual(path.commands, [
    ['moveTo', 10, 100], ['bezierCurveTo', 50, 100, 70, 100, 110, 100],
    ['moveTo', 410, 100], ['bezierCurveTo', 490, 100, 530, 100, 610, 100],
  ]);
  assert.equal(api.buildStrokePath({ ...track.from }, track.hubLeft, track.hubRight, track.to), path);
  assert.notEqual(api.buildStrokePath(track.from, track.hubLeft), path);
  for (let i = 0; i < 200; i++) api.buildStrokePath({ x: i, y: 10 }, track.to);
  const full = api.stats.paths;
  api.buildStrokePath({ x: 72, y: 10 }, track.to);
  assert.equal(api.stats.paths, full, 'the latest 128 paths remain cached');
  api.buildStrokePath({ x: 71, y: 10 }, track.to);
  assert.equal(api.stats.paths, full + 1, 'older geometry is evicted');
  const other = api.createCablePaths();
  assert.notEqual(other.buildStrokePath({ x: 71, y: 10 }, track.to), api.buildStrokePath({ x: 71, y: 10 }, track.to));
});

test('settled thinking cables sleep without polling, while hover, geometry, theme and DPR still invalidate', () => {
  const api = setup();
  mountScene(api);
  api.tick(340);
  const settledPaints = api.stats.clears;
  const paths = api.stats.paths;
  assert.equal(api.pendingFrame, false, 'settled thinking cable sleeps with zero pending RAF or timers');
  assert.ok(api.strokes.length > 1);
  assert.ok(api.strokes.every((stroke) => stroke.path === api.strokes[0].path));
  for (let i = 1; i <= 60; i++) api.tick(340 + i * 16);
  assert.equal(api.stats.clears, settledPaints, 'no repeated clear/stroke for an unchanged thinking frame');
  assert.equal(api.stats.paths, paths);
  api.rerender({ highlightedRequestId: 'a' });
  assert.equal(api.stats.clears, settledPaints + 1);
  api.rerender({ sessionAnchors: [{ x: 710, y: 180 }] });
  assert.equal(api.stats.paths, paths + 1);
  assert.deepEqual(api.strokes[0].path.commands.at(-1).slice(-2), [710, 180]);
  api.setTheme('#00FF00');
  api.window.devicePixelRatio = 2;
  api.resize();
  assert.equal(api.stats.clears, settledPaints + 4);
  api.dispose();
  api.tick(1500);
  assert.equal(api.stats.clears, settledPaints + 4, 'unmount cancels drawing');
});

test('idle dashes use low-frequency timer throttling, pause on blur, and paint only on invalidation in reduced motion', () => {
  const api = setup();
  mountScene(api, { sessions: [], hostAnchors: [track.from], hubLeftAnchors: [track.hubLeft], hostTypes: ['extension'] });
  const path = api.strokes[0].path;
  const firstDash = api.strokes[0].dash;
  const initialPaints = api.stats.clears;
  assert.equal(api.pendingRafCount, 0, 'idle dashes must not spin RAF every VSync');
  assert.equal(api.pendingTimerCount, 1);
  api.tick(16);
  api.tick(32);
  assert.equal(api.stats.clears, initialPaints, 'idle dashes skip intermediate sub-66ms ticks');
  api.tick(66);
  assert.equal(api.stats.clears, initialPaints + 1);
  assert.equal(api.strokes[0].path, path);
  assert.notEqual(api.strokes[0].dash, firstDash);
  api.setFocused(false);
  assert.equal(api.pendingFrame, false, 'blurred idle canvas pauses decorative dash timer');
  api.tick(200);
  assert.equal(api.stats.clears, initialPaints + 1);
  api.setFocused(true);
  assert.equal(api.pendingTimerCount, 1);
  api.media.matches = true;
  assert.equal(api.pendingFrame, false, 'reduced motion cancels all pending timers and RAF');
  api.tick(266);
  const staticPaints = api.stats.clears;
  api.tick(400);
  assert.equal(api.stats.clears, staticPaints);
  assert.equal(Math.abs(api.strokes[0].dash), 0);
  api.setTheme('#00FF00');
  assert.equal(api.stats.clears, staticPaints + 1);
  assert.equal(api.strokes[0].color, 'rgba(0, 255, 0, 0.34)');
  api.media.matches = false;
  assert.equal(api.pendingTimerCount, 1, 'normal motion restarts idle dash timer');
  assert.equal(api.stats.clears, staticPaints + 2);
  api.tick(466);
  assert.notEqual(api.strokes[0].dash, 0);
  api.dispose();
});

test('high-refresh active flights cap painting at 60fps without missing endpoint delivery', () => {
  const api = setup();
  mountScene(api, { sessions: [] });
  api.rerender({ sessions: [session('a', 'DISPATCHING')] });
  const startClears = api.stats.clears;
  // Simulate 144Hz ticks (~7ms): intermediate frames under 15ms should skip repainting.
  api.tick(7);
  api.tick(14);
  assert.equal(api.stats.clears, startClears, 'sub-15ms high-refresh ticks skip redundant repaints');
  api.tick(21);
  assert.equal(api.stats.clears, startClears + 1);
  api.tick(1517);
  assert.ok(api.arcs.some((arc) => arc.radius === 3.8), 'endpoint frame is still delivered');
  api.dispose();
});

test('reduced-motion paint skipping preserves reply scheduling and subsequent phase changes', () => {
  const api = setup();
  mountScene(api, { sessions: [session('a')], motionEnabled: false });
  assert.equal(api.pendingFrame, false);
  api.tick(1600); // No frames are run while paused; resuming consumes the missed reply cycle.
  api.rerender({ motionEnabled: true });
  api.tick(1700);
  assert.ok(!api.arcs.some((arc) => arc.radius === 3.8));
  api.tick(3200);
  assert.ok(api.arcs.some((arc) => arc.radius === 3.8));
  api.rerender({ sessions: [session('a', 'COMPLETED')] });
  api.tick(3300);
  assert.ok(api.arcs.some((arc) => arc.radius === 3.8), 'phase transition does not truncate a reply');
  api.tick(4800);
  api.tick(4816);
  assert.ok(!api.arcs.some((arc) => arc.radius === 3.8), 'last packet is cleared once');
  const settledPaints = api.stats.clears;
  api.tick(4832);
  assert.equal(api.stats.clears, settledPaints);
  api.dispose();
});

test('static canvas consumes live events and invalidations without resetting the flight baseline', () => {
  const api = setup();
  mountScene(api);
  api.rerender({ sessions: [session('new', 'DISPATCHING')] });
  assert.ok(api.arcs.some((arc) => arc.radius === 3.8));
  api.setReducedMotion(true);
  assert.equal(api.pendingFrame, false);
  assert.ok(!api.arcs.some((arc) => arc.radius === 3.8));
  const frames = api.stats.frames;
  const paints = api.stats.clears;
  api.tick(5000);
  assert.equal(api.stats.frames, frames);
  assert.equal(api.stats.clears, paints);
  api.rerender({ sessions: [session('new', 'COMPLETED')], highlightedRequestId: 'new' });
  assert.equal(api.stats.clears, paints + 1);
  api.rerender({ sessionAnchors: [{ x: 710, y: 180 }] });
  assert.deepEqual(api.strokes[0].path.commands.at(-1).slice(-2), [710, 180]);
  api.setTheme('#00FF00');
  api.window.devicePixelRatio = 2;
  api.resize();
  assert.equal(api.canvas.width, 1600);
  assert.equal(api.pendingFrame, false);
  assert.equal(api.stats.frames, frames);
  api.setReducedMotion(false);
  assert.equal(api.pendingFrame, false, 'settled completed cable sleeps without spinning');
  assert.ok(!api.arcs.some((arc) => arc.radius === 3.8), 'completed request is not replayed on resume');
  api.rerender({ sessions: [session('new', 'COMPLETED'), session('fresh', 'DISPATCHING')],
    sessionHostAnchors: [track.from, track.from], sessionAnchors: [track.to, track.to],
    sessionHubLeftAnchors: [track.hubLeft, track.hubLeft], hubRightAnchors: [track.hubRight, track.hubRight] });
  assert.equal(api.pendingFrame, true);
  assert.ok(api.arcs.some((arc) => arc.radius === 3.8), 'genuinely new requests still fly');
  api.dispose();
  assert.equal(api.subscriptions, 0);
  assert.equal(api.pendingFrame, false);
});

test('requests observed without anchors during reduced motion are not replayed after resume', () => {
  const { TopologyFlightPackets } = setup();
  const engine = new TopologyFlightPackets();
  engine.initialize([], 0);
  const sessions = [session('paused', 'COMPLETED')];
  engine.update(sessions, [], [], [], [], 100, false);
  assert.deepEqual(update(engine, sessions, 500, true), []);
});

test('hub stops RAF and settles SVG transforms immediately, then redraws static updates and resumes', () => {
  const api = setup('HubCenterVisual');
  const icon = { style: {} };
  api.HubCenterVisual({ iconRef: { current: icon }, primary: '#0284C7', isDark: false,
    isGatewayRunning: true, isWorking: true, totalRequestsToday: 1, motionEnabled: true });
  api.tick(100);
  assert.ok(api.tentacles.some((element) => !element.transform.includes('skewY(0)')));
  api.hover(true);
  api.tick(200);
  assert.notEqual(icon.style.transform, 'scale(1.0000)');
  api.setReducedMotion(true);
  assert.equal(api.pendingFrame, false);
  assert.ok(api.tentacles.every((element) => element.transform.includes('skewY(0)')));
  assert.equal(icon.style.transform, 'scale(1.0000)');
  assert.equal(api.arcs.length, 0, 'moving canvas decorations are cleared');
  const frames = api.stats.frames;
  const paints = api.stats.clears;
  api.tick(300);
  assert.equal(api.stats.clears, paints);
  api.rerender({ totalRequestsToday: 2, isWorking: false, primary: '#00FF00' });
  api.hover(false);
  api.window.devicePixelRatio = 2;
  api.resize();
  assert.equal(api.canvas.width, 180);
  assert.ok(api.stats.clears > paints);
  assert.equal(api.stats.frames, frames);
  assert.equal(api.pendingFrame, false);
  api.media.matches = true;
  api.setReducedMotion(false);
  assert.equal(api.pendingFrame, false, 'system preference still disables motion');
  api.media.matches = false;
  assert.equal(api.pendingFrame, true);
  api.tick(400);
  assert.ok(api.arcs.length > 0);
  api.dispose();
  const finalPaints = api.stats.clears;
  assert.equal(api.pendingFrame, false);
  assert.equal(api.subscriptions, 0);
  api.setReducedMotion(true);
  api.resize();
  api.tick(500);
  assert.equal(api.stats.clears, finalPaints, 'late callbacks cannot repaint an unmounted hub');
});

test('hidden canvas consumes reduced-motion events before restoring visibility and motion', () => {
  const api = setup();
  mountScene(api, { hostAnchors: [track.from], hubLeftAnchors: [track.hubLeft], hostTypes: ['cli'] });
  api.setHidden(true);
  api.setReducedMotion(true);
  api.rerender({ sessions: [session('hidden', 'COMPLETED')] });
  api.tick(100);
  api.setReducedMotion(false);
  assert.equal(api.pendingFrame, false);
  api.setHidden(false);
  assert.ok(!api.arcs.some((arc) => arc.radius === 3.8), 'hidden completed requests must not replay');
  assert.equal(api.pendingFrameCount, 1);
  api.replayEffects();
  assert.equal(api.pendingFrameCount, 1, 'StrictMode leaves only one loop');
  api.setReducedMotion(true);
  api.rerender({});
  api.resize();
  assert.equal(api.pendingFrameCount, 0);
  api.dispose();
});

test('hidden hub settles active transforms when reduced motion changes before visibility resumes', () => {
  const api = setup('HubCenterVisual');
  const icon = { style: {} };
  api.HubCenterVisual({ iconRef: { current: icon }, primary: '#0284C7', isDark: false,
    isGatewayRunning: true, isWorking: true, totalRequestsToday: 1, motionEnabled: true });
  api.tick(100);
  assert.ok(api.tentacles.some((element) => !element.transform.includes('skewY(0)')));
  api.setHidden(true);
  api.setReducedMotion(true);
  assert.equal(api.pendingFrameCount, 0);
  assert.ok(api.tentacles.every((element) => element.transform.includes('skewY(0)')));
  api.setReducedMotion(false);
  assert.equal(api.pendingFrameCount, 0);
  api.setHidden(false);
  assert.equal(api.pendingFrameCount, 1);
  api.replayEffects();
  assert.equal(api.pendingFrameCount, 1);
  api.dispose();
  assert.equal(api.pendingFrameCount, 0);
});

test('card motion live toggle cancels both tweens and settles alpha without replaying entry', () => {
  const api = setup('CardMotion');
  const element = {};
  let motionRequests = 0;
  api.render({ ref: { current: element }, options: { present: true, dataAlpha: 0.6, onMotion: () => motionRequests++ } });
  assert.equal(api.tweens.size, 2);
  assert.equal(element.y, 12);
  api.setReducedMotion(true);
  api.rerender({});
  assert.equal(api.tweens.size, 0);
  assert.equal(element.y, 0);
  assert.equal(element.autoAlpha, 0.6);
  assert.equal(motionRequests, 1);
  api.setReducedMotion(false);
  api.rerender({});
  assert.equal(element.y, 0, 'entry displacement is not replayed');
  assert.equal(motionRequests, 1);
  api.dispose();
  assert.equal(api.tweens.size, 0);
});

test('entry and FLIP tween callbacks refresh geometry after the wall-time motion window', () => {
  for (const component of ['CardMotion', 'ListFlip']) {
    const api = setup(component);
    const requests = [];
    const onMotion = (duration) => requests.push(duration);
    const child = { y: 0, offsetTop: 10, dataset: { topoMotionKey: 'card' } };
    if (component === 'CardMotion') {
      api.render({ ref: { current: child }, options: { present: true, onMotion } });
    } else {
      api.render({ ref: { current: { offsetTop: 0, children: [child] } }, layoutKey: 'first', onMotion });
      child.offsetTop = 30;
      api.rerender({ layoutKey: 'moved' });
    }
    const tween = [...api.tweens].find((item) => 'y' in item.values);
    assert.ok(tween, `${component} starts a displacement tween`);
    assert.ok(tween.values.duration > 0);
    assert.deepEqual(requests, [tween.values.duration * 1000], `${component} retains the initial motion window`);

    // A stalled wall clock can outlive the requested window while GSAP is still moving.
    api.tick(10_000);
    child.y /= 2;
    assert.equal(typeof tween.values.onUpdate, 'function', `${component} supplies an update refresh callback`);
    tween.values.onUpdate();
    assert.deepEqual(requests, [tween.values.duration * 1000, 0], `${component} refreshes during late movement`);
    api.tick(10_016);
    child.y = tween.values.y;
    assert.equal(typeof tween.values.onComplete, 'function', `${component} supplies a final refresh callback`);
    tween.values.onComplete();
    assert.deepEqual(requests, [tween.values.duration * 1000, 0, 0], `${component} refreshes the final position`);
    api.tweens.delete(tween);
    api.dispose();
  }
});

test('FLIP recenters the list without moving unchanged list-relative child slots', () => {
  const api = setup('ListFlip');
  const child = { y: 0, offsetTop: 16, dataset: { topoMotionKey: 'card' } };
  const list = { offsetTop: 120, children: [child] };
  api.render({ ref: { current: list }, layoutKey: 'first' });
  list.offsetTop = 80;
  api.rerender({ layoutKey: 'recentered' });
  assert.equal(api.tweens.size, 1, 'only the list should receive a displacement tween');
  assert.equal([...api.tweens][0].targets[0], list);
  assert.equal(list.y, 40);
  assert.equal(child.y, 0, 'list recentering must not be subtracted from the child slot');
  api.dispose();
});

test('positioned callbacks register their elements before refreshing all sibling bounds', () => {
  const file = new URL('../src/screens/Overview/components/OverviewTopologySection.tsx', import.meta.url);
  const source = ts.createSourceFile(file.pathname, readFileSync(file, 'utf8'), ts.ScriptTarget.Latest, true);
  const refs = {
    hostElementsMap: { current: new Map() },
    hubElementRef: { current: null },
    targetCardElementsMap: { current: new Map() },
    idleElementRef: { current: null },
  };
  const cases = [
    ['handleHostPositioned', ['cli'], () => refs.hostElementsMap.current.get('cli')],
    ['handleHubPositioned', [], () => refs.hubElementRef.current],
    ['handleTargetCardPositioned', ['target'], () => refs.targetCardElementsMap.current.get('target')],
    ['handleIdleAnchorPositioned', [], () => refs.idleElementRef.current],
  ];
  const callbacks = new Map();
  function visit(node) {
    if (ts.isVariableDeclaration(node) && cases.some(([name]) => node.name.getText(source) === name)) {
      assert.ok(node.initializer && ts.isCallExpression(node.initializer));
      callbacks.set(node.name.getText(source), node.initializer.arguments[0]);
    }
    ts.forEachChild(node, visit);
  }
  visit(source);
  for (const [name, args, registeredElement] of cases) {
    const callback = callbacks.get(name);
    assert.ok(callback && ts.isArrowFunction(callback), `${name} has an extractable callback`);
    const body = ts.transpileModule(`const callback = ${callback.getText(source)};`, {
      compilerOptions: { target: ts.ScriptTarget.ES2022 },
    }).outputText;
    const element = {};
    let syncs = 0;
    const dependencies = {
      ...refs,
      containerRef: { current: null }, // Legacy local measurement returns early without notifying siblings.
      syncAllBounds: () => {
        assert.equal(registeredElement(), element, `${name} registers before syncing`);
        syncs++;
      },
    };
    const positioned = new Function(...Object.keys(dependencies), `${body}\nreturn callback;`)(...Object.values(dependencies));
    positioned(...args, element);
    assert.equal(syncs, 1, `${name} refreshes siblings, not just its own bounds`);
  }
});

test('FLIP keeps in-progress movement across unrelated layout updates, but settles on reduced motion', () => {
  const api = setup('ListFlip');
  const child = { offsetTop: 10, dataset: { topoMotionKey: 'card' } };
  const list = { offsetTop: 0, children: [child] };
  const ref = { current: list };
  api.render({ ref, layoutKey: 'first' });
  child.offsetTop = 30;
  api.rerender({ layoutKey: 'moved' });
  assert.equal(api.tweens.size, 1);
  assert.equal(child.y, -20);
  api.rerender({ layoutKey: 'unchanged-position' });
  assert.equal(api.tweens.size, 1, 'data updates must not freeze a partially shifted card');
  api.setReducedMotion(true);
  api.rerender({});
  assert.equal(api.tweens.size, 0);
  assert.equal(child.y, 0);
  assert.equal(list.y, 0);
  api.setReducedMotion(false);
  api.rerender({});
  assert.equal(api.tweens.size, 0);
  child.offsetTop = 50;
  api.rerender({ layoutKey: 'new-movement' });
  assert.equal(api.tweens.size, 1);
  ref.current = null; // Reduced presence can remove the entire retiring list in the same commit.
  api.setReducedMotion(true);
  api.rerender({ layoutKey: 'empty' });
  assert.equal(api.tweens.size, 0, 'switching to the idle card cancels the detached list tween');
  api.dispose();
  assert.equal(api.tweens.size, 0);
});

test('canvas keeps rendering a retired request through its endpoint without cable alpha', () => {
  const api = setup();
  const sessions = [];
  api.TopologyCanvas({
    hostAnchors: [], hubLeftAnchors: [], hostTypes: [], activeHostIndices: new Set(),
    sessionHostAnchors: [track.from], sessionHubLeftAnchors: [track.hubLeft],
    hubRightAnchors: [track.hubRight], sessionAnchors: [track.to],
    sessions, idleSessionAnchor: null, isDark: false,
    sessionColors: new Map([['a', '#FF0000']]),
  });
  const head = () => api.arcs.find((arc) => arc.radius === 3.8);
  api.rerender({ sessions: [session('a', 'DISPATCHING')] });
  api.tick(0);
  near(head().x, track.from.x, 0.001);
  api.tick(300);
  api.rerender({ sessions: [] });
  api.tick(400);
  api.tick(800); // Cable retirement (260ms) has finished, but the packet has not.
  near(head().x, 330);
  api.tick(1517);
  near(head().x, track.to.x, 0.001);
  api.tick(1533);
  assert.equal(head(), undefined);
  api.dispose();
});

test('background_task sessions render active cables without launching HTTP flight packets', () => {
  const api = setup();
  const bgSession = { ...session('local_bg_1', 'STREAMING_BACK'), actionKind: 'background_task' };
  const localSessions = [bgSession, { ...session('local_tool_1'), actionKind: 'local_tool' }];
  const engine = new api.TopologyFlightPackets();
  engine.initialize(localSessions, 0);
  assert.deepEqual(update(engine, localSessions, 1700), [], 'reopening the stage must not start periodic HTTP replies');
  api.TopologyCanvas({
    hostAnchors: [], hubLeftAnchors: [], hostTypes: [], activeHostIndices: new Set(),
    sessionHostAnchors: [track.from], sessionHubLeftAnchors: [track.hubLeft],
    hubRightAnchors: [track.hubRight], sessionAnchors: [track.to],
    sessions: [bgSession], idleSessionAnchor: null, isDark: false,
    sessionColors: new Map([['local_bg_1', '#0284C7']]),
  });
  api.tick(0);
  api.tick(300);
  assert.ok(api.strokes.length > 0, 'background_task still paints active cable');
  assert.equal(api.arcs.length, 0, 'background_task does not launch HTTP flight packets');
  api.dispose();
});
