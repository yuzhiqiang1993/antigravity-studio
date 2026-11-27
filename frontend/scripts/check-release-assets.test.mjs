import assert from 'node:assert/strict';
import { mkdtemp, mkdir, rm, symlink, writeFile } from 'node:fs/promises';
import { tmpdir } from 'node:os';
import { dirname, join } from 'node:path';
import { spawnSync } from 'node:child_process';
import { fileURLToPath } from 'node:url';
import test from 'node:test';

const checker = fileURLToPath(new URL('./check-release-assets.mjs', import.meta.url));

async function fixture(t, entries = { 'index.html': '<!doctype html><div id="root"></div>' }) {
  const root = await mkdtemp(join(tmpdir(), 'release-assets-test-'));
  t.after(() => rm(root, { recursive: true, force: true }));
  const dist = join(root, 'dist');
  await mkdir(dist);
  for (const [name, content] of Object.entries(entries)) {
    await put(dist, name, content);
  }
  return { root, dist };
}

async function put(dist, name, content) {
  const path = join(dist, name);
  await mkdir(dirname(path), { recursive: true });
  await writeFile(path, content);
}

function defaultEnv() {
  const env = { ...process.env };
  delete env.STUDIO_OBFUSCATE;
  return env;
}

function run(dist, env = defaultEnv()) {
  const result = spawnSync(process.execPath, [checker, dist], {
    encoding: 'utf8',
    timeout: 10_000,
    cwd: tmpdir(),
    env,
  });
  assert.ifError(result.error);
  assert.equal(result.signal, null);
  return result;
}

function rejects(dist, message, env = process.env) {
  const result = run(dist, env);
  assert.equal(result.status, 1, result.stdout + result.stderr);
  assert.match(result.stderr, /\[release-assets\] FAILED:/);
  assert.match(result.stderr, message);
}

test('accepts normal nested release assets, literals, licenses and SVG', async (t) => {
  const { dist } = await fixture(t, {
    'index.html': '<!doctype html><script type="module" src="/assets/app.js"></script>',
    'assets/app.js': [
      'const label = "sourceMappingURL=data:application/json;base64,e30=";',
      'const line = "//# sourceMappingURL=example.map";',
      "const block = '/*# sourceMappingURL=example.map */';",
      'const escaped = "quote\\\" //# sourceMappingURL=example.map";',
      'const template = `//# sourceMappingURL=example.map`;',
      'const pattern = /["\']/g;',
      '/* license mentions sourceMappingURL, .env and private keys */',
    ].join('\n'),
    'assets/app.css': 'a::after { content: "/*# sourceMappingURL=example.map */" }',
    'assets/key-icon.svg': '<svg><text>sourceMappingURL .env PRIVATE KEY</text></svg>',
    'Inter Font License.txt': 'License example: //# sourceMappingURL=example.map',
    'react-useanimations-LICENSE.txt': 'Permission is hereby granted...',
    'assets/environment.js': 'export const label = "test coverage secrets";',
    'assets/latest.js': 'console.log("not a test file");',
    'Inter-Medium.ttf': Buffer.from([0, 1, 0, 0]),
    'bg-desktop.jpg': Buffer.from([0xff, 0xd8, 0xff, 0xd9]),
  });
  const result = run(dist);
  assert.equal(result.status, 0, result.stderr);
  assert.match(result.stdout, /OK: 10 files checked/);
});

for (const name of [
  'assets/app.js.map', 'nested/APP.MAP', '.env', '.env.production', 'nested/.env.local', '.envrc',
  'server.pem', 'server.key', 'certificate.p12', 'certificate.pfx', 'release.jks', 'release.keystore',
  'id_rsa', 'nested/id_ed25519', 'credentials.json', 'secrets.json', 'service-account.json',
  'src/main.ts', 'src/main.tsx', 'src/main.jsx', 'src/App.vue', 'src/App.svelte',
  'app.js.bak', 'app.js.orig', 'app.js.rej', '.app.js.swp', 'app.js~', '#app.js#', 'app.js.old', 'app.ts.backup',
  'assets/app.test.js', 'app.spec.mjs', 'app.spec.cjs', 'component.snap', 'lcov.info',
  '__tests__/fixture.json', '__mocks__/fixture.json', '__snapshots__/fixture.json',
  'coverage/index.html', '.nyc_output/report.json', 'test-results/results.json', 'playwright-report/index.html',
  '.git/config', 'node_modules/package/index.js',
]) {
  test(`rejects forbidden artifact: ${name}`, async (t) => {
    const { dist } = await fixture(t);
    await put(dist, name, 'not for release');
    rejects(dist, /source map|environment file|key material|credentials|uncompiled source|source backup|test artifact|development\/test directory/);
  });
}

for (const [name, content] of [
  ['assets/app.js', 'console.log(1);\n//# sourceMappingURL=app.js.map'],
  ['assets/app.mjs', '//# sourceMappingURL=data:application/json;base64,e30='],
  ['assets/app.cjs', '//@ sourceMappingURL=data:application/json,%7B%7D'],
  ['assets/app.js', 'const ratio = total / count; //# sourceMappingURL=data:application/json;base64,e30='],
  ['assets/app.js', 'const ratio = total / count; /*# sourceMappingURL=app.js.map */'],
  ['assets/app.js', 'const pattern = /["\']/g;\n//# sourceMappingURL=app.js.map'],
  ['assets/app.js', '/*# sourceMappingURL=data:application/json;base64,e30= */\nconsole.log(1);'],
  ['assets/app.css', 'body { color: red; }\n/*# sourceMappingURL=app.css.map */'],
  ['assets/app.css', '/*\n# sourceMappingURL=data:application/json;base64,e30= */'],
  ['index.html', '<script>console.log(1);\n//# sourceMappingURL=data:application/json;base64,e30=\n</script>'],
  ['index.html', '<STYLE>/*# sourceMappingURL=inline.css.map */</STYLE>'],
]) {
  test(`rejects source map directive in ${name}: ${content.slice(0, 55)}`, async (t) => {
    const { dist } = await fixture(t);
    await put(dist, name, content);
    rejects(dist, /sourceMappingURL directive/);
  });
}

test('rejects missing output', async (t) => {
  const { root } = await fixture(t);
  rejects(join(root, 'missing'), /ENOENT/);
});

test('rejects empty output, empty directory trees and zero-byte files', async (t) => {
  const { dist } = await fixture(t, {});
  rejects(dist, /output is empty/);
  await mkdir(join(dist, 'assets'));
  rejects(dist, /output is empty/);
  await put(dist, 'index.html', '');
  rejects(dist, /output is empty/);
});

test('rejects a regular file as output directory', async (t) => {
  const { dist } = await fixture(t);
  rejects(join(dist, 'index.html'), /real directory/);
});

for (const kind of ['file', 'directory', 'dangling', 'cycle', 'root']) {
  test(`rejects ${kind} symlink without traversing it`, async (t) => {
    const { root, dist } = await fixture(t);
    const target = kind === 'file' ? join(dist, 'index.html')
      : kind === 'dangling' ? join(root, 'missing') : dist;
    const link = kind === 'root' ? join(root, 'linked-dist') : join(dist, 'assets', 'link');
    await mkdir(dirname(link), { recursive: true });
    await symlink(target, link, kind === 'file' ? 'file' : 'dir');
    rejects(kind === 'root' ? link : dist, /symlink/);
  });
}

test('STUDIO_OBFUSCATE=1 enforces anonymized asset names and obfuscated chunks', async (t) => {
  const obfEnv = { ...process.env, STUDIO_OBFUSCATE: '1' };

  const { dist: okDist } = await fixture(t, {
    'index.html': '<!doctype html><script type="module" src="/assets/BUnJYbT_.js"></script>',
    'assets/BUnJYbT_.js': 'function a(b){return b-(0x142e*-0x1+0x2f3e);} console.log(a(1));',
    'assets/DSNiWBz1.css': 'body{margin:0}',
  });
  const okResult = run(okDist, obfEnv);
  assert.equal(okResult.status, 0, okResult.stderr);

  const { dist: i18nKeyLeakDist } = await fixture(t, {
    'index.html': '<!doctype html>',
    'assets/BUnJYbT_.js': 'const x = 0x1a*-0x2; const dict = { accountsWakeStep3RunningHint: 1 };',
  });
  rejects(i18nKeyLeakDist, /unobfuscated application literal leaked/, obfEnv);

  const { dist: regexLeakDist } = await fixture(t, {
    'index.html': '<!doctype html>',
    'assets/BUnJYbT_.js': 'const x = 0x1a*-0x2; const re = /401|invalid_grant|token (?:expired|revoked)/i;',
  });
  rejects(regexLeakDist, /unobfuscated application literal leaked/, obfEnv);

  const { dist: namedDist } = await fixture(t, {
    'index.html': '<!doctype html>',
    'assets/AccountSwitchDialog-1234abcd.js': 'const _0x1a2b3c = 1;',
  });
  rejects(namedDist, /exposes module\/component name/, obfEnv);

  const { dist: leakDist } = await fixture(t, {
    'index.html': '<!doctype html>',
    'assets/BUnJYbT_.js': 'const _0x1a2b3c = 1; call("StudioService.GetSummary");',
  });
  rejects(leakDist, /unobfuscated application literal leaked/, obfEnv);

  const { dist: i18nLeakDist } = await fixture(t, {
    'index.html': '<!doctype html>',
    'assets/BUnJYbT_.js': 'const _0x1a2b3c = 1; const title = "应用偏好与配置";',
  });
  rejects(i18nLeakDist, /unobfuscated application literal leaked/, obfEnv);

  const { dist: plainDist } = await fixture(t, {
    'index.html': '<!doctype html>',
    'assets/BUnJYbT_.js': 'export const plain = 1;',
  });
  rejects(plainDist, /no obfuscated JavaScript chunks detected/, obfEnv);
});
