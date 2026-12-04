import { describe, expect, test } from 'bun:test';
import {
  HOST_EXPERIMENT_PRESETS,
  extractCustomFlagEntries,
  isPresetEnabled,
  normalizeHostExperimentsConfig,
  togglePresetOverride,
  validateCustomFlagKey,
} from '../src/screens/HostEnhance/hostExperimentCatalog.ts';

describe('hostExperimentCatalog', () => {
  test('grouped preset requires all flags matching applyValue and enables master switch on activation', () => {
    const forking = HOST_EXPERIMENT_PRESETS.find((p) => p.id === 'conversation_forking');
    expect(forking).toBeDefined();

    let cfg = normalizeHostExperimentsConfig({ enabled: false, overrides: {} });
    expect(isPresetEnabled(cfg.overrides, forking)).toBe(false);

    cfg = togglePresetOverride(cfg, forking, true);
    expect(cfg.enabled).toBe(true);
    expect(isPresetEnabled(cfg.overrides, forking)).toBe(true);
    expect(Object.keys(cfg.overrides)).toHaveLength(3);

    cfg = togglePresetOverride(cfg, forking, false);
    expect(cfg.enabled).toBe(true);
    expect(isPresetEnabled(cfg.overrides, forking)).toBe(false);
    expect(Object.keys(cfg.overrides)).toHaveLength(0);
  });

  test('cleanup presets apply false when enabled and remove key when disabled', () => {
    const hidePrompts = HOST_EXPERIMENT_PRESETS.find((p) => p.id === 'hide_upgrade_prompts');
    expect(hidePrompts).toBeDefined();
    expect(hidePrompts.applyValue).toBe(false);

    const onCfg = togglePresetOverride({ enabled: false, overrides: {} }, hidePrompts, true);
    expect(onCfg.overrides['enable-model-selector-upgrade-prompts']).toBe(false);
    expect(isPresetEnabled(onCfg.overrides, hidePrompts)).toBe(true);

    const offCfg = togglePresetOverride(onCfg, hidePrompts, false);
    expect('enable-model-selector-upgrade-prompts' in offCfg.overrides).toBe(false);
  });

  test('extractCustomFlagEntries excludes active preset flags and keeps custom or reverse overrides', () => {
    const entries = extractCustomFlagEntries({
      'enable-developer-mode': true,
      'enable-holiday-frost': true, // 反向值（preset 要求 false），应归入自定义区展示
      'enable-future-flag': true,
    });
    expect(entries).toEqual([
      { key: 'enable-future-flag', value: true },
      { key: 'enable-holiday-frost', value: true },
    ]);
  });

  test('catalog presets have unique ids and non-empty flag lists', () => {
    const ids = HOST_EXPERIMENT_PRESETS.map((p) => p.id);
    expect(new Set(ids).size).toBe(HOST_EXPERIMENT_PRESETS.length);
    for (const preset of HOST_EXPERIMENT_PRESETS) {
      expect(preset.flags.length).toBeGreaterThan(0);
    }
  });

  test('validateCustomFlagKey enforces valid format and trims whitespace', () => {
    expect(validateCustomFlagKey('   ')).toEqual({ ok: false, reason: 'empty' });
    expect(validateCustomFlagKey('bad flag!')).toEqual({ ok: false, reason: 'invalid' });
    expect(validateCustomFlagKey('-leading-dash')).toEqual({ ok: false, reason: 'invalid' });
    expect(validateCustomFlagKey('  enable-new_flag.v2  ')).toEqual({
      ok: true,
      key: 'enable-new_flag.v2',
    });
  });
});
