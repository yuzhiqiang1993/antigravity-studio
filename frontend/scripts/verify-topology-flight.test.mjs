import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import test from 'node:test';
import ts from 'typescript';

// Run the actual geometry, flight engine and canvas with a deterministic clock.
// The canvas double checks lifecycle/coordinates, not browser visual appearance.
const code = ['TopologyMotionLifecycle.ts', 'TopologyFlightPackets.ts', 'TopologyCanvas.tsx'].map((name) => {
  const file = new URL(`../src/screens/Overview/components/${name}`, import.meta.url);
  const source = ts.createSourceFile(file.pathname, readFileSync(file, 'utf8'), ts.ScriptTarget.Latest, true);
  const body = source.statements.filter((node) => !ts.isImportDeclaration(node) && !ts.isExportDeclaration(node))
    .map((node) => node.getText(source)).join('\n').replace(/^export /gm, '')
    .replaceAll('import.meta.env.DEV', 'false');
  return ts.transpileModule(body, { compilerOptions: { target: ts.ScriptTarget.ES2022, jsx: ts.JsxEmit.React } }).outputText;
}).join('\n');

function setup() {
  let now = 0;
  let frame;
  const cleanups = [];
  const effects = [];
  const arcs = [];
  const ctx = {
    save() {}, restore() {}, setTransform() {}, beginPath() {}, moveTo() {}, bezierCurveTo() {},
    stroke() {}, fill() {}, setLineDash() {},
    clearRect() { arcs.length = 0; },
    arc(x, y, radius) { arcs.push({ x, y, radius }); },
  };
  const canvas = {
    getContext: () => ctx, closest: () => null,
    getBoundingClientRect: () => ({ width: 800, height: 400 }),
  };
  const window = {
    devicePixelRatio: 1, matchMedia: () => ({ matches: false }),
    requestAnimationFrame(callback) { frame = callback; return 1; },
    cancelAnimationFrame() {}, addEventListener() {}, removeEventListener() {},
  };
  const Observer = class { observe() {} disconnect() {} };
  const dependencies = {
    React: { createElement: () => null },
    useRef: (value) => ({ current: value === null ? canvas : value }),
    useEffect: (fn) => { effects.push(fn); cleanups.push(fn()); },
    window, document: { documentElement: {} },
    getComputedStyle: () => ({ getPropertyValue: () => '#0284C7' }),
    MutationObserver: Observer, ResizeObserver: Observer,
    performance: { now: () => now }, Date: { now: () => now },
    ZERO_POINT: { x: 0, y: 0 },
    isZeroPoint: (point) => point.x === 0 && point.y === 0,
    isPhaseInFlight: (phase) => ['DISPATCHING', 'THINKING', 'STREAMING_BACK'].includes(phase),
    hostTopologyColors: () => ({ returnPipe: '#0284C7' }),
    lightenColor: (color) => color,
  };
  const api = new Function(...Object.keys(dependencies), `${code}\nreturn {
    TopologyFlightPackets, packetProgress, packetTravel, buildCablePath, positionOnCable, TopologyCanvas,
  };`)(...Object.values(dependencies));
  return {
    ...api, arcs,
    tick(ms) { now = ms; frame(); },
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
    sessions.map(() => track.hubLeft), sessions.map(() => track.hubRight), sessions.map(() => 'shared-slot'), now, animate);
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
  assert.deepEqual(engine.update(sessions, [], [], [], [], [], 0, true), []);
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
      sessions: [session('done', 'COMPLETED')], sessionSlotKeys: ['slot'],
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

test('canvas keeps rendering a retired request through its endpoint without cable alpha', () => {
  const api = setup();
  const sessions = [];
  api.TopologyCanvas({
    hostAnchors: [], hubLeftAnchors: [], hostTypes: [], activeHostIndices: new Set(),
    sessionHostAnchors: [track.from], sessionHubLeftAnchors: [track.hubLeft],
    hubRightAnchors: [track.hubRight], sessionAnchors: [track.to],
    sessions, sessionSlotKeys: ['slot'], idleSessionAnchor: null, isDark: false,
    sessionColors: new Map([['a', '#FF0000']]),
  });
  const head = () => api.arcs.find((arc) => arc.radius === 3.8);
  sessions.push(session('a', 'DISPATCHING'));
  api.tick(0);
  near(head().x, track.from.x, 0.001);
  api.tick(300);
  sessions.length = 0;
  api.tick(400);
  api.tick(800); // Cable retirement (260ms) has finished, but the packet has not.
  near(head().x, 330);
  api.tick(1517);
  near(head().x, track.to.x, 0.001);
  api.tick(1533);
  assert.equal(head(), undefined);
  api.dispose();
});
