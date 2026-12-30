#!/usr/bin/env node
/**
 * 将 pkg/host/hud/ 下的分片模块拼装为单一自包含的 pkg/host/composer_hud.js。
 *
 * Go 通过 //go:embed 原样嵌入该文件（核心仅内嵌 en-US 基线词典，其余 9 语词典按目标语言动态注入）。
 */

import { readFileSync, writeFileSync } from 'node:fs';
import { dirname, resolve } from 'node:path';
import { fileURLToPath } from 'node:url';
import vm from 'node:vm';
import ts from 'typescript';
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

export const HUD_MESSAGE_FILES = Object.keys(languages).map(
  tag => `hud_messages_${tag.toLowerCase().replaceAll('-', '_')}.js`,
);

export const HUD_EXTRA_MESSAGE_FILES = HUD_MESSAGE_FILES.filter(
  name => name !== 'hud_messages_en_us.js',
);

const HUD_BODY_FILES = [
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
  'octopus_interact.js',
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

// 核心拼装产物仅内嵌 en-US 基线词典；HUD_PART_FILES 保留完整 57 分片清单用于源码完整性对账。
export const HUD_CORE_PART_FILES = [
  'hud_language.js',
  'hud_messages_en_us.js',
  ...HUD_BODY_FILES,
];

export const HUD_PART_FILES = [
  'hud_language.js',
  ...HUD_MESSAGE_FILES,
  ...HUD_BODY_FILES,
];

const FORBIDDEN_SINKS = ['innerHTML', 'outerHTML', 'document.write', 'new Function', 'eval('];

const ALLOWED_BROWSER_GLOBALS = new Set([
  'undefined', 'NaN', 'Infinity', 'globalThis', 'window', 'document', 'navigator', 'location', 'history',
  'localStorage', 'sessionStorage', 'console', 'performance', 'crypto',
  'Object', 'Array', 'String', 'Number', 'Boolean', 'Symbol', 'BigInt', 'Math', 'Date', 'RegExp', 'JSON',
  'Map', 'Set', 'WeakMap', 'WeakSet', 'Promise', 'Proxy', 'Reflect', 'Intl',
  'Error', 'TypeError', 'RangeError', 'SyntaxError', 'URIError', 'ReferenceError',
  'ArrayBuffer', 'Uint8Array', 'Int32Array', 'Float64Array', 'DataView',
  'parseInt', 'parseFloat', 'isNaN', 'isFinite', 'encodeURI', 'encodeURIComponent', 'decodeURI', 'decodeURIComponent',
  'setTimeout', 'clearTimeout', 'setInterval', 'clearInterval', 'requestAnimationFrame', 'cancelAnimationFrame', 'queueMicrotask',
  'URL', 'URLSearchParams', 'TextEncoder', 'TextDecoder', 'AbortController',
  'Node', 'NodeFilter', 'Element', 'HTMLElement', 'SVGElement', 'DocumentFragment', 'ShadowRoot',
  'Event', 'CustomEvent', 'KeyboardEvent', 'MouseEvent', 'PointerEvent', 'InputEvent', 'FocusEvent', 'ClipboardEvent', 'DataTransfer',
  'MutationObserver', 'ResizeObserver', 'IntersectionObserver', 'CSS', 'CSSStyleSheet', 'getComputedStyle', 'matchMedia',
]);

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

function collectBindingNames(nameNode, targetSet) {
  if (!nameNode) return;
  if (ts.isIdentifier(nameNode)) {
    targetSet.add(nameNode.text);
    return;
  }
  if (ts.isObjectBindingPattern(nameNode) || ts.isArrayBindingPattern(nameNode)) {
    for (const el of nameNode.elements) {
      if (ts.isBindingElement(el)) {
        collectBindingNames(el.name, targetSet);
      }
    }
  }
}

/**
 * 使用 TypeScript AST 对拼装后的自包含 HUD 脚本执行词法作用域静态校验：
 * 1) 零语法诊断；2) 拦截任何跨分片未声明标识符（拼写错误、遗漏函数或删漏引用）。
 */
export function verifyHudStaticSemantics(code, label = 'composer_hud.js') {
  const sf = ts.createSourceFile(label, code, ts.ScriptTarget.Latest, true, ts.ScriptKind.JS);
  if (sf.parseDiagnostics?.length > 0) {
    const first = sf.parseDiagnostics[0];
    const pos = sf.getLineAndCharacterOfPosition(first.start || 0);
    throw new Error(`${label}:${pos.line + 1}:${pos.character + 1}: ${ts.flattenDiagnosticMessageText(first.messageText, '\n')}`);
  }

  const unresolved = [];

  function isReferenceIdentifier(id) {
    const parent = id.parent;
    if (!parent) return true;
    if (ts.isPropertyAccessExpression(parent) && parent.name === id) return false;
    if ((ts.isPropertyAssignment(parent) || ts.isShorthandPropertyAssignment(parent)) && parent.name === id) {
      return ts.isShorthandPropertyAssignment(parent);
    }
    if ((ts.isMethodDeclaration(parent) || ts.isGetAccessorDeclaration(parent) || ts.isSetAccessorDeclaration(parent) || ts.isPropertyDeclaration(parent)) && parent.name === id) return false;
    if ((ts.isFunctionDeclaration(parent) || ts.isFunctionExpression(parent) || ts.isClassDeclaration(parent) || ts.isClassExpression(parent)) && parent.name === id) return false;
    if (ts.isVariableDeclaration(parent) && parent.name === id) return false;
    if (ts.isParameter(parent) && parent.name === id) return false;
    if (ts.isBindingElement(parent) && (parent.name === id || parent.propertyName === id)) return false;
    if (ts.isCatchClause(parent)) return false;
    if ((ts.isLabeledStatement(parent) || ts.isBreakStatement(parent) || ts.isContinueStatement(parent)) && parent.label === id) return false;
    return true;
  }

  function collectHoistedVars(node, varSet) {
    if (ts.isFunctionLike(node)) return;
    if (ts.isVariableStatement(node)) {
      const flags = node.declarationList.flags;
      const isBlock = (flags & ts.NodeFlags.Let) !== 0 || (flags & ts.NodeFlags.Const) !== 0;
      if (!isBlock) {
        for (const decl of node.declarationList.declarations) {
          collectBindingNames(decl.name, varSet);
        }
      }
    } else if (ts.isForStatement(node) || ts.isForInStatement(node) || ts.isForOfStatement(node)) {
      const init = node.initializer;
      if (init && ts.isVariableDeclarationList(init)) {
        const isBlock = (init.flags & ts.NodeFlags.Let) !== 0 || (init.flags & ts.NodeFlags.Const) !== 0;
        if (!isBlock) {
          for (const decl of init.declarations) {
            collectBindingNames(decl.name, varSet);
          }
        }
      }
    } else if (ts.isFunctionDeclaration(node) && node.name) {
      varSet.add(node.name.text);
    }
    ts.forEachChild(node, child => collectHoistedVars(child, varSet));
  }

  function collectBlockDecls(statements, targetSet) {
    for (const stmt of statements) {
      if (ts.isVariableStatement(stmt)) {
        const flags = stmt.declarationList.flags;
        if ((flags & ts.NodeFlags.Let) !== 0 || (flags & ts.NodeFlags.Const) !== 0) {
          for (const decl of stmt.declarationList.declarations) {
            collectBindingNames(decl.name, targetSet);
          }
        }
      } else if ((ts.isClassDeclaration(stmt) || ts.isFunctionDeclaration(stmt)) && stmt.name) {
        targetSet.add(stmt.name.text);
      }
    }
  }

  function isDeclared(name, scopes) {
    if (ALLOWED_BROWSER_GLOBALS.has(name)) return true;
    for (let i = scopes.length - 1; i >= 0; i -= 1) {
      if (scopes[i].has(name)) return true;
    }
    return false;
  }

  function walk(node, scopes) {
    if (ts.isFunctionLike(node)) {
      const fnScope = new Set(['arguments']);
      if ((ts.isFunctionDeclaration(node) || ts.isFunctionExpression(node)) && node.name) {
        fnScope.add(node.name.text);
      }
      for (const param of node.parameters) {
        collectBindingNames(param.name, fnScope);
      }
      if (node.body) {
        collectHoistedVars(node.body, fnScope);
        if (ts.isBlock(node.body)) {
          collectBlockDecls(node.body.statements, fnScope);
        }
      }
      const nextScopes = [...scopes, fnScope];
      for (const param of node.parameters) {
        if (param.initializer) walk(param.initializer, nextScopes);
      }
      if (node.body) {
        if (ts.isBlock(node.body)) {
          for (const stmt of node.body.statements) walk(stmt, nextScopes);
        } else {
          walk(node.body, nextScopes);
        }
      }
      return;
    }

    if (ts.isBlock(node)) {
      const blockScope = new Set();
      collectBlockDecls(node.statements, blockScope);
      const nextScopes = blockScope.size > 0 ? [...scopes, blockScope] : scopes;
      for (const stmt of node.statements) walk(stmt, nextScopes);
      return;
    }

    if (ts.isForStatement(node) || ts.isForInStatement(node) || ts.isForOfStatement(node)) {
      const loopScope = new Set();
      const init = node.initializer;
      if (init && ts.isVariableDeclarationList(init)) {
        if ((init.flags & ts.NodeFlags.Let) !== 0 || (init.flags & ts.NodeFlags.Const) !== 0) {
          for (const decl of init.declarations) collectBindingNames(decl.name, loopScope);
        }
      }
      const nextScopes = loopScope.size > 0 ? [...scopes, loopScope] : scopes;
      ts.forEachChild(node, child => walk(child, nextScopes));
      return;
    }

    if (ts.isCatchClause(node)) {
      const catchScope = new Set();
      if (node.variableDeclaration) {
        collectBindingNames(node.variableDeclaration.name, catchScope);
      }
      const nextScopes = [...scopes, catchScope];
      walk(node.block, nextScopes);
      return;
    }

    if (ts.isIdentifier(node) && isReferenceIdentifier(node)) {
      if (!isDeclared(node.text, scopes)) {
        const pos = sf.getLineAndCharacterOfPosition(node.getStart(sf));
        unresolved.push(`${label}:${pos.line + 1}:${pos.character + 1}: undeclared identifier '${node.text}'`);
      }
      return;
    }

    ts.forEachChild(node, child => walk(child, scopes));
  }

  const rootScope = new Set();
  collectHoistedVars(sf, rootScope);
  collectBlockDecls(sf.statements, rootScope);
  for (const stmt of sf.statements) {
    walk(stmt, [rootScope]);
  }
  if (unresolved.length > 0) {
    throw new Error(`HUD static JS check failed (${unresolved.length} unresolved):\n  ${unresolved.slice(0, 15).join('\n  ')}`);
  }
}

export function assembleHudLocaleBootstrapSource(extraFiles = HUD_EXTRA_MESSAGE_FILES) {
  const chunks = [];
  for (const filename of extraFiles) {
    const fullPath = resolve(HUD_DIR, filename);
    const content = readFileSync(fullPath, 'utf8').replace(/\r\n/g, '\n');
    assertSafeJsChunk(content, filename);
    chunks.push(content.replace(/\s+$/, ''));
  }
  return [
    '(function () {',
    '  var HUD_I18N = {}, HUD_PLURALS = {};',
    ...chunks,
    '  var g = typeof window !== "undefined" ? window : globalThis;',
    '  g.__studioHudLocaleBundles = g.__studioHudLocaleBundles || {};',
    '  Object.keys(HUD_I18N).forEach(function (k) {',
    '    g.__studioHudLocaleBundles[k] = { messages: HUD_I18N[k], plurals: HUD_PLURALS[k] || null };',
    '    if (typeof g.__studioRegisterHudLocale === "function") g.__studioRegisterHudLocale(k, HUD_I18N[k], HUD_PLURALS[k] || null);',
    '  });',
    '})();',
  ].join('\n');
}

export function assembleHudSource(options = {}) {
  const includeAllLocales = Boolean(options.includeAllLocales);
  const partFiles = includeAllLocales ? HUD_PART_FILES : HUD_CORE_PART_FILES;
  const bodyChunks = [];
  const cssParts = [];
  let cssInsertIndex = -1;

  for (const filename of partFiles) {
    const fullPath = resolve(HUD_DIR, filename);
    const content = readFileSync(fullPath, 'utf8').replace(/\r\n/g, '\n');

    if (filename.endsWith('.css')) {
      if (cssInsertIndex < 0) {
        cssInsertIndex = bodyChunks.length;
        bodyChunks.push('');
      }
      const css = filename === 'octopus.css'
        ? content.replace('assets/octopus.png', `data:image/png;base64,${readFileSync(resolve(HUD_DIR, 'assets/octopus.png')).toString('base64')}`)
        : content;
      cssParts.push(minifyHudCss(css));
      continue;
    }

    assertSafeJsChunk(content, filename);
    bodyChunks.push(content.replace(/\s+$/, ''));
  }

  for (const extraLocaleFile of HUD_EXTRA_MESSAGE_FILES) {
    const content = readFileSync(resolve(HUD_DIR, extraLocaleFile), 'utf8').replace(/\r\n/g, '\n');
    assertSafeJsChunk(content, extraLocaleFile);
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
  verifyHudStaticSemantics(assembled, 'composer_hud.js');
  return assembled;
}

const isCliEntry = process.argv[1] && resolve(process.argv[1]) === __filename;
if (isCliEntry) {
  const checkOnly = process.argv.includes('--check');
  const nextSource = assembleHudSource();
  verifyHudStaticSemantics(assembleHudLocaleBootstrapSource(), 'hud_locale_bootstrap.js');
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
    console.log(`[build-hud] OK (${HUD_CORE_PART_FILES.length} core parts + ${HUD_EXTRA_MESSAGE_FILES.length} dynamic locales verified, ${nextSource.length}B)`);
  } else {
    if (currentSource !== nextSource) {
      writeFileSync(HUD_OUTPUT_PATH, nextSource, 'utf8');
      console.log(
        `[build-hud] Built pkg/host/composer_hud.js (${HUD_CORE_PART_FILES.length} core parts, ${currentSource.length}B -> ${nextSource.length}B)`
      );
    } else {
      console.log(`[build-hud] Up to date (${nextSource.length}B)`);
    }
  }
}
