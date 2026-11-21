import { expect, test } from 'bun:test';
import { fileViolations } from './check-arch-boundaries.mjs';

function check(rel, text) {
  return [...fileViolations(rel, text)];
}

test('按原有分层规则检查重导出、副作用导入和嵌套动态导入', () => {
  for (const [rel, text, rule, target] of [
    ['utils/u.ts', "export * from '../screens/A/View'", 'reverseLayer', 'screens/A/View'],
    ['screens/A/a.ts', "export type { T } from '../B/model'", 'crossScreen', 'screens/B/model'],
    ['tray/t.ts', "import '../screens/A/init'", 'trayToScreen', 'screens/A/init'],
    ['tray/v.tsx', 'const v = <button onClick={() => import(`../screens/B/View`)} />', 'trayToScreen', 'screens/B/View'],
  ]) {
    expect(check(rel, text)).toEqual([[rule, `${rel} -> ${target}`]]);
  }
});

test('mygo 的纯类型边与混合、值依赖使用各自的许可范围', () => {
  for (const [text, rule] of [
    ["export type { T } from '../mygo'", 'directMygoType'],
    ["export { type T } from '../mygo'", 'directMygoType'],
    ["import { type T } from '../mygo'", 'directMygoType'],
    ["type T = import('../mygo').T", 'directMygoType'],
    ["import D, { type T } from '../mygo'", 'directMygoRuntime'],
    ["export { type T, value } from '../mygo'", 'directMygoRuntime'],
    ["const load = () => import('../mygo')", 'directMygoRuntime'],
  ]) {
    expect(check('domain/d.ts', text)).toEqual([[rule, 'domain/d.ts -> mygo']]);
    expect(check('types/t.ts', text)).toEqual(rule === 'directMygoType' ? [] : [[rule, 'types/t.ts -> mygo']]);
    expect(check('ipc/i.ts', text)).toEqual([]);
  }
});

test('不把注释、字符串、非字面量动态导入或合法依赖算作违规', () => {
  expect(check('screens/A/a.ts', `
    // import { T } from '../B/model'
    const example = "export * from '../B/model'";
    const load = (name: string) => import('../B/' + name);
    export * from './model';
    import 'some-package';
  `)).toEqual([]);
});
