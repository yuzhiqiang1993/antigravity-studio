#!/usr/bin/env node
/**
 * 将 pkg/host/hud/ 下的分片模块拼装为单一自包含的 pkg/host/composer_hud.js。
 *
 * Go 通过 //go:embed 原样嵌入该文件。宿主只加载这一段脚本，因此分片必须组装为自包含的 IIFE。
 */

import { readFileSync, writeFileSync } from 'node:fs';
import { dirname, resolve } from 'node:path';
import { fileURLToPath } from 'node:url';
import vm from 'node:vm';
import languages from '../../pkg/model/studio_languages.json' with { type: 'json' };

const __filename = fileURLToPath(import.meta.url);
const __dirname = dirname(__filename);

export const REPO_ROOT = resolve(__dirname, '../..');
export const HUD_DIR = resolve(REPO_ROOT, 'pkg/host/hud');
export const HUD_OUTPUT_PATH = resolve(REPO_ROOT, 'pkg/host/composer_hud.js');

// 注入脚本不依赖模块加载器，在构建时展开与主窗口共用的语言标签。
export const HUD_LANGUAGE_TAGS = Object.fromEntries(Object.entries(languages).flatMap(
  ([language, { aliases }]) => [language, ...aliases].map(tag => [tag.toLowerCase(), language]),
));

export const HUD_PART_FILES = [
  'hud_language.js',
  ...Object.keys(languages).map(tag => `hud_messages_${tag.toLowerCase().replaceAll('-', '_')}.js`),
  'core.js',
  'theme_adapt.js',
  'conversation.js',
  'hud_bridge.js',
  'styles.css',
  'styles_popovers.css',
  'styles_quota.css',
  'styles_pool_quota.css',
  'styles_file_actions.css',
  'octopus.css',
  'octopus_skin.js',
  'octopus_caption.js',
  'octopus.js',
  'popover_layout.js',
  'ui.js',
  'ui_footer.js',
  'fold_control.js',
  'ui_top_bar.js',
  'telemetry.js',
  'telemetry_status.js',
  'telemetry_subagents.js',
  'telemetry_context.js',
  'telemetry_quota.js',
  'pool_quota.js',
  'sidebar_panel.js',
  'display_settings_popover.js',
  'telemetry_routing.js',
  'telemetry_usage.js',
  'telemetry_latency.js',
  'telemetry_render.js',
  'lexical_editor.js',
  'lexical_serialize.js',
  'editable_selection.js',
  'lexical_writeback.js',
  'prompt_optimize_shortcut.js',
  'prompt_optimize_presets.js',
  'prompt_optimize.js',
  'prompt_prediction.js',
  'prompt_prediction_view.js',
  'file_actions_detect.js',
  'file_actions.js',
  'layout_measure.js',
  'layout_fit.js',
  'composer_mount.js',
  'observer.js',
  'lifecycle.js',
];

const FORBIDDEN_SINKS = ['innerHTML', 'outerHTML', 'document.write', 'new Function', 'eval('];

/**
 * 轻量无依赖 CSS 压缩：移除注释与多余空白，保持引号内文本及组合选择器空格完整。
 */
export function minifyHudCss(rawCss) {
  const src = String(rawCss || '').replace(/\r\n/g, '\n');
  let out = '';
  let quote = '';
  let pendingSpace = false;

  for (let i = 0; i < src.length; i += 1) {
    const ch = src[i];
    const next = src[i + 1];

    if (quote) {
      out += ch;
      if (ch === '\\' && i + 1 < src.length) {
        out += src[i + 1];
        i += 1;
        continue;
      }
      if (ch === quote) {
        quote = '';
      }
      continue;
    }

    if (ch === '/' && next === '*') {
      i += 2;
      while (i < src.length && !(src[i] === '*' && src[i + 1] === '/')) {
        i += 1;
      }
      i += 1;
      pendingSpace = out.length > 0 && !out.endsWith(' ');
      continue;
    }

    if (ch === '"' || ch === "'") {
      if (pendingSpace) {
        out += ' ';
        pendingSpace = false;
      }
      quote = ch;
      out += ch;
      continue;
    }

    if (/\s/.test(ch)) {
      if (out.length > 0) {
        pendingSpace = true;
      }
      continue;
    }

    if (ch === '{' || ch === '}' || ch === ';' || ch === ',') {
      if (ch === '}' && out.endsWith(';')) {
        out = out.slice(0, -1);
      }
      pendingSpace = false;
      out += ch;
      continue;
    }

    if (pendingSpace) {
      const prev = out[out.length - 1];
      // 保留选择器/属性值间必要空格；省略 `{` `}` `;` `,` `:` 紧随其后的空格
      if (prev !== '{' && prev !== '}' && prev !== ';' && prev !== ',' && prev !== ':') {
        out += ' ';
      }
      pendingSpace = false;
    }
    out += ch;
  }

  return out.trim();
}

function assertSafeJsChunk(code, label) {
  for (const forbidden of FORBIDDEN_SINKS) {
    if (code.includes(forbidden)) {
      throw new Error(`${label} contains forbidden sink token: ${forbidden}`);
    }
  }
  new vm.Script(code, { filename: label });
}

export function assembleHudSource() {
  const bodyChunks = [];
  const cssParts = [];
  let cssInsertIndex = -1;

  for (const filename of HUD_PART_FILES) {
    const fullPath = resolve(HUD_DIR, filename);
    const content = readFileSync(fullPath, 'utf8').replace(/\r\n/g, '\n');

    if (filename.endsWith('.css')) {
      if (cssInsertIndex < 0) {
        cssInsertIndex = bodyChunks.length;
        bodyChunks.push('');
      }
      // HUD 只随脚本交付，位图在构建时内联，宿主不需要加载本地路径或网络资源。
      const css = filename === 'octopus.css'
        ? content.replace('assets/octopus.png', `data:image/png;base64,${readFileSync(resolve(HUD_DIR, 'assets/octopus.png')).toString('base64')}`)
        : content;
      cssParts.push(minifyHudCss(css));
      continue;
    }

    assertSafeJsChunk(content, filename);
    bodyChunks.push(content.replace(/\s+$/, ''));
  }

  if (cssInsertIndex >= 0) {
    const cssDecl = `  var CSS_TEXT = ${JSON.stringify(cssParts.join(''))};`;
    assertSafeJsChunk(cssDecl, 'styles.css');
    bodyChunks[cssInsertIndex] = cssDecl;
  }

  const assembled = [
    '// Generated from pkg/host/hud/* by scripts/hud/build-hud.mjs. Edit pkg/host/hud/* instead.',
    '(function () {',
    '  "use strict";',
    '',
    `  var HUD_LANGUAGE_TAGS = ${JSON.stringify(HUD_LANGUAGE_TAGS)};`,
    ...bodyChunks.flatMap((chunk) => [chunk, '']),
    '})();',
    '',
  ].join('\n');

  assertSafeJsChunk(assembled, 'composer_hud.js');
  return assembled;
}

const isCliEntry = process.argv[1] && resolve(process.argv[1]) === __filename;
if (isCliEntry) {
  const checkOnly = process.argv.includes('--check');
  const nextSource = assembleHudSource();
  let currentSource = '';
  try {
    currentSource = readFileSync(HUD_OUTPUT_PATH, 'utf8');
  } catch (_) {
    currentSource = '';
  }

  if (checkOnly) {
    if (currentSource !== nextSource) {
      console.error(
        `[build-hud] pkg/host/composer_hud.js is out of sync with pkg/host/hud/*. Run: node scripts/hud/build-hud.mjs`
      );
      process.exit(1);
    }
    console.log(`[build-hud] OK (${HUD_PART_FILES.length} parts in sync, ${nextSource.length}B)`);
  } else {
    if (currentSource !== nextSource) {
      writeFileSync(HUD_OUTPUT_PATH, nextSource, 'utf8');
      console.log(
        `[build-hud] Built pkg/host/composer_hud.js from ${HUD_PART_FILES.length} parts (${currentSource.length}B -> ${nextSource.length}B)`
      );
    } else {
      console.log(`[build-hud] Up to date (${nextSource.length}B)`);
    }
  }
}
