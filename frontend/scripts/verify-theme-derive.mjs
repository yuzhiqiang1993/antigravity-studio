import { expect, test } from 'bun:test';
import { contrastRatioHex } from '../src/theme/colorMath';
import { deriveExternalTheme } from '../src/theme/deriveScheme';

test('deriveExternalTheme enforces WCAG AA contrast even for low-contrast author seeds', () => {
  const lowContrastDark = deriveExternalTheme(
    {
      id: 'muddy-dark',
      label: 'Muddy Dark',
      mode: 'dark',
      seeds: {
        background: '#1a1b26',
        foreground: '#3b3e52',
        primary: '#2d3748',
        primaryForeground: '#334155',
      },
      syntax: {},
      has_wallpaper: false,
    },
    false,
  );

  expect(lowContrastDark.isDark).toBe(true);
  expect(contrastRatioHex(lowContrastDark.scheme.onBackground, lowContrastDark.scheme.background)).toBeGreaterThanOrEqual(4.5);
  expect(contrastRatioHex(lowContrastDark.textColors.primary, lowContrastDark.scheme.surface)).toBeGreaterThanOrEqual(4.5);
  expect(contrastRatioHex(lowContrastDark.textColors.muted, lowContrastDark.scheme.surfaceContainer)).toBeGreaterThanOrEqual(4.5);
  expect(contrastRatioHex(lowContrastDark.accentHex, lowContrastDark.scheme.background)).toBeGreaterThanOrEqual(4.5);
  expect(contrastRatioHex(lowContrastDark.scheme.onPrimary, lowContrastDark.scheme.primary)).toBeGreaterThanOrEqual(4.5);
});

test('deriveExternalTheme derives complete light scheme and wallpaper surface tokens', () => {
  const light = deriveExternalTheme(
    {
      id: 'paper-light',
      label: 'Paper Light',
      mode: 'light',
      seeds: {
        background: '#f7f4ec',
        foreground: '#2b2a27',
        primary: '#b45309',
        sidebar: '#efeadd',
        success: '#15803d',
      },
      syntax: { keyword: '#7c3aed' },
      has_wallpaper: true,
      studio: { surfaceBlur: 'frosted', cardOpacity: 0.86, ambientGlow: false },
    },
    true,
  );

  expect(light.isDark).toBe(false);
  expect(light.ambientGlow).toBe(false);
  expect(light.extraVars['--studio-sidebar-bg']).toBe('#efeadd');
  expect(light.extraVars['--studio-surface-blur']).toBe('18px');
  expect(light.extraVars['--studio-card-opacity']).toBe('86');
  expect(light.extraVars['--studio-syntax-keyword']).toBe('#7c3aed');
  expect(contrastRatioHex(light.textColors.primary, light.scheme.surface)).toBeGreaterThanOrEqual(4.5);
  expect(contrastRatioHex(light.textColors.muted, light.scheme.surfaceContainerHigh)).toBeGreaterThanOrEqual(4.5);
});
