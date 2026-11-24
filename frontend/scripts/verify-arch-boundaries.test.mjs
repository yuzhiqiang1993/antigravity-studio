import { expect, test } from 'bun:test';
import { detectModuleCycles, fileViolations } from './check-arch-boundaries.mjs';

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

test('区分运行时循环依赖与纯类型循环依赖', () => {
  expect(
    detectModuleCycles([
      ['domain/a.ts', "import { b } from './b'; export const a = b;"],
      ['domain/b.ts', "export * from './a'; export const b = 1;"],
      ['screens/X/View.tsx', "import { useX } from './useX'; export interface ViewProps { n: number }"],
      ['screens/X/useX.ts', "import type { ViewProps } from './View'; export const useX = (p: ViewProps) => p.n;"],
    ]),
  ).toEqual({
    runtimeCycle: ['domain/a.ts <-> domain/b.ts'],
    typeCycle: ['screens/X/View.tsx <-> screens/X/useX.ts'],
  });
});

test('强化分层守卫拦截跨层越界并放行既有合法边界', () => {
  for (const [rel, text, rule, target] of [
    ['stores/s.ts', "import { helper } from '../components/helper';", 'storeToComponent', 'components/helper'],
    ['theme/applyTheme.ts', "import { StudioApi } from '../ipc/bindings';", 'themeLayer', 'ipc/bindings'],
    ['theme/applyTheme.ts', "import { useThemeStore } from '../stores/useThemeStore';", 'themeLayer', 'stores/useThemeStore'],
    ['theme/applyTheme.ts', "import { Box } from '../components/Box';", 'themeLayer', 'components/Box'],
    ['theme/applyTheme.ts', "import { useFoo } from '../hooks/useFoo';", 'themeLayer', 'hooks/useFoo'],
    ['theme/applyTheme.ts', "import { x } from '../domain/x';", 'themeLayer', 'domain/x'],
    ['theme/applyTheme.ts', "import { t } from '../tray/t';", 'themeLayer', 'tray/t'],
    ['domain/d.ts', "import { useStore } from '../stores/useStore';", 'domainBoundary', 'stores/useStore'],
    ['domain/d.ts', "import { StudioApi } from '../ipc/bindings';", 'domainBoundary', 'ipc/bindings'],
    ['domain/d.ts', "import { useHook } from '../hooks/useHook';", 'domainBoundary', 'hooks/useHook'],
    ['domain/d.ts', "import { trayHelper } from '../tray/helper';", 'domainBoundary', 'tray/helper'],
    ['domain/d.ts', "import { Badge } from '../components/StatusBadge';", 'domainBoundary', 'components/StatusBadge'],
    ['utils/u.ts', "import { Badge } from '../components/StatusBadge';", 'utilBoundary', 'components/StatusBadge'],
    ['utils/u.ts', "import { StudioApi } from '../ipc/bindings';", 'utilBoundary', 'ipc/bindings'],
    ['utils/u.ts', "import { useHook } from '../hooks/useHook';", 'utilBoundary', 'hooks/useHook'],
    ['utils/u.ts', "import { trayHelper } from '../tray/helper';", 'utilBoundary', 'tray/helper'],
    ['types/index.ts', "import type { HostKey } from '../domain/topology/types';", 'typeLayerBoundary', 'domain/topology/types'],
    ['types/index.ts', "import { x } from '../utils/x';", 'typeLayerBoundary', 'utils/x'],
  ]) {
    expect(check(rel, text)).toEqual([[rule, `${rel} -> ${target}`]]);
  }

  // 允许既有合法边界：domain -> components (type-only)、utils -> stores、types -> types/mygo (type-only)
  expect(check('domain/activity/activityDetailHelpers.ts', "import type { StatusBadgeVariant } from '../../components/StatusBadge';")).toEqual([]);
  expect(check('utils/clipboard.ts', "import { notify } from '../stores/useNotificationStore';")).toEqual([]);
  expect(check('types/index.ts', "import type { ContextBreakdown } from './ipc'; export type * from '../mygo';")).toEqual([]);
});
