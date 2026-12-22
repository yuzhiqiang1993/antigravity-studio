import { afterEach, expect, mock, test } from 'bun:test';
import React from 'react';
import { renderToStaticMarkup } from 'react-dom/server';

const runtime = await import('mygo-runtime');
mock.module('mygo-runtime', () => ({ ...runtime, isMyGo: () => true }));
const { useThemeWorkbench } = await import('../src/screens/Customize/workbench/hooks/useThemeWorkbench');
const { useThemeWorkbenchStore: store } = await import('../src/stores/useThemeWorkbenchStore');
const { useNotificationStore: notices } = await import('../src/stores/useNotificationStore');
const { StudioApi } = await import('../src/ipc/bindings');
const original = { ...StudioApi };
const state = store.getState;
const pack = {
  pack_id: 'octo', source: 'community', read_only: true,
  manifest: { name: 'octo', display_name: '小章', uid: 'alice/octo', composerPet: { sprite: 'assets/pet.png' } },
  variants: ['light', 'dark'].map((mode) => ({ id: `octo-${mode}`, mode, label: '小章', seeds: {}, wallpapers: {} })),
  wallpaper_urls: { 'assets/home.svg': 'wallpaper' }, pet_sprite_urls: { 'assets/pet.png': 'sprite' },
};

function controller() {
  let actions;
  function Render() {
    actions = useThemeWorkbench();
    return null;
  }
  renderToStaticMarkup(React.createElement(Render));
  StudioApi.listThemes = async () => ({ packs: [] });
  return actions;
}

afterEach(() => {
  Object.assign(StudioApi, original);
  store.setState(store.getInitialState(), true);
  notices.getState().reset();
});

test('广场副本保留精灵图，应用失败后重试只激活已保存的包', async () => {
  const actions = controller();
  StudioApi.previewCommunityTheme = async () => pack;
  await actions.previewCommunityTheme({ id: 'octo', active_host_mode: 'dark' });
  expect(state().activeVariantIndex).toBe(1);
  actions.updateActiveVariant((v) => ({ ...v, seeds: { card: '#122344' } }));
  const copy = state().draft.packId;
  expect(copy).not.toBe('octo');
  expect(state().draft.manifest.uid).toBe(`local/${copy}`);
  const save = StudioApi.saveThemePackDraft = mock(async () => ({ pack_id: copy }));
  const activate = StudioApi.activateHostTheme = mock(async () => { throw new Error('busy'); });
  await actions.saveToHostPlugins(true);
  expect(save.mock.calls[0][0]).toMatchObject({
    pack_id: copy, source_pack_id: 'octo', apply: false,
    inline_wallpapers: { ...pack.wallpaper_urls, ...pack.pet_sprite_urls },
    manifest: { composerPet: pack.manifest.composerPet },
  });
  expect(activate).toHaveBeenCalledWith('antigravity_plugin', copy, 'dark');
  expect(notices.getState().notice.kind).toBe('WARNING');
  expect(state().dirty).toBe(false);
  expect(state().draft.readOnly).toBe(false);
  activate.mockResolvedValue({ display_name: '小章 · 副本' });
  await actions.saveToHostPlugins(true);
  expect(save).toHaveBeenCalledTimes(1);
  expect(activate).toHaveBeenCalledTimes(2);
  expect(notices.getState().notice.kind).toBe('SUCCESS');
});

test('已安装的原版只应用，编辑后仅保存副本，再次保存仍用同一 ID', async () => {
  const actions = controller();
  StudioApi.getEditableThemePack = async () => ({ ...pack, source: 'antigravity_plugin' });
  const activate = StudioApi.activateHostTheme = mock(async () => ({}));
  const save = StudioApi.saveThemePackDraft = mock(async (req) => ({ pack_id: req.pack_id }));
  await actions.openPackInWorkbench({ source: 'antigravity_plugin', pack_id: 'octo', active_host_mode: 'both' });
  await actions.saveToHostPlugins(true);
  expect(activate).toHaveBeenCalledWith('antigravity_plugin', 'octo', '');
  expect(save).not.toHaveBeenCalled();
  const edit = () => actions.updateActiveVariant((v) => ({ ...v, seeds: { card: '#f0f8ff' } }));
  edit();
  state().undo();
  expect(state().dirty).toBe(false);
  expect(state().draft.packId).toBe('octo');
  edit();
  const copy = state().draft.packId;
  await actions.saveToHostPlugins(false);
  expect(activate).toHaveBeenCalledTimes(1);
  expect(save.mock.calls[0][0].source_pack_id).toBe('octo');
  expect(copy).not.toBe('octo');
  edit();
  await actions.saveToHostPlugins(true);
  expect(save.mock.calls[1][0]).toMatchObject({ pack_id: copy, source_pack_id: copy });
  expect(activate).toHaveBeenLastCalledWith('antigravity_plugin', copy, '');
});

test('本地旧包仅在目录和来源都匹配时直接应用已安装版本', async () => {
  const actions = controller();
  const local = { source: 'pack', pack_id: 'octo', uid: 'alice/octo', installed_in_app: true };
  const installed = { ...local, source: 'antigravity_plugin' };
  StudioApi.getEditableThemePack = async () => ({ ...pack, source: 'pack' });
  const activate = StudioApi.activateHostTheme = mock(async () => ({}));
  const install = StudioApi.exportThemeToAntigravity = mock(async () => { throw new Error('目录已占用'); });
  store.setState({ catalog: { packs: [local, { ...installed, uid: 'bob/octo' }] } });
  await actions.openPackInWorkbench(local);
  await actions.saveToHostPlugins(true);
  expect(activate).not.toHaveBeenCalled();
  expect(install).toHaveBeenCalledTimes(1);
  store.setState({ catalog: { packs: [local, installed] } });
  await actions.saveToHostPlugins(true);
  expect(activate).toHaveBeenCalledWith('antigravity_plugin', 'octo', 'light');
  expect(install).toHaveBeenCalledTimes(1);
});

test('新建主题保存失败保留草稿，保存成功后按选中模式和返回的包 ID 应用', async () => {
  const actions = controller();
  actions.openBlankTheme('light');
  actions.addPairedVariant();
  const draft = state().draft;
  const activate = StudioApi.activateHostTheme = mock(async () => ({}));
  const save = StudioApi.saveThemePackDraft = mock(async () => { throw new Error('disk full'); });
  await actions.saveToHostPlugins(true);
  expect(state().draft).toBe(draft);
  expect(state().dirty).toBe(true);
  expect(notices.getState().notice.kind).toBe('ERROR');
  expect(activate).not.toHaveBeenCalled();
  save.mockResolvedValue({ pack_id: 'saved-id' });
  await Promise.all([actions.saveToHostPlugins(true), actions.saveToHostPlugins(true)]);
  expect(save).toHaveBeenCalledTimes(2);
  expect(activate).toHaveBeenCalledTimes(1);
  expect(activate).toHaveBeenCalledWith('antigravity_plugin', 'saved-id', 'dark');
});

test('编辑后产生可撤销记录，撤销回起点或保存后清空撤销栈与未保存标记', async () => {
  const actions = controller();
  StudioApi.getEditableThemePack = async () => ({ ...pack, source: 'antigravity_plugin', read_only: false });
  StudioApi.saveThemePackDraft = async (req) => ({ pack_id: req.pack_id });
  await actions.openPackInWorkbench({ source: 'antigravity_plugin', pack_id: 'octo' });
  expect(state().undoStack).toHaveLength(0);
  expect(state().dirty).toBe(false);
  actions.updateActiveVariant((v) => ({ ...v, seeds: { card: '#112233' } }));
  expect(state().undoStack).toHaveLength(1);
  expect(state().dirty).toBe(true);
  state().undo();
  expect(state().undoStack).toHaveLength(0);
  expect(state().dirty).toBe(false);
  actions.updateActiveVariant((v) => ({ ...v, seeds: { card: '#223344' } }));
  expect(state().undoStack).toHaveLength(1);
  await actions.saveToHostPlugins(false);
  expect(state().undoStack).toHaveLength(0);
  expect(state().dirty).toBe(false);
});
