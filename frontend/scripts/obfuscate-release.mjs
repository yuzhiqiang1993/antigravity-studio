import crypto from 'node:crypto';
import { readdirSync, readFileSync } from 'node:fs';
import { dirname, join, resolve } from 'node:path';
import { fileURLToPath } from 'node:url';
import ts from 'typescript';

// Run in renderChunk, not after writing dist: the bundler must hash the transformed
// code and update static/dynamic imports before MyGo embeds the frontend.
// Use browser-no-eval so neither the embedded WebView nor injected host contexts rely on eval/new Function.
export const obfuscationOptions = {
  target: 'browser-no-eval',
  compact: true,
  advertisement: false,
  seed: 0,
  // 使用打乱短标识符替代默认的 _0x 十六进制命名，消除自动反混淆工具（如 webcrack）的头号静态指纹。
  identifierNamesGenerator: 'mangled-shuffled',
  renameGlobals: false,
  renameProperties: false,
  ignoreImports: true,
  stringArray: true,
  stringArrayThreshold: 1,
  stringArrayEncoding: ['rc4', 'base64'],
  stringArrayCallsTransform: true,
  stringArrayCallsTransformThreshold: 0.85,
  stringArrayRotate: true,
  stringArrayShuffle: true,
  stringArrayIndexShift: true,
  stringArrayWrappersCount: 3,
  stringArrayWrappersChainedCalls: true,
  stringArrayWrappersParametersMaxCount: 5,
  stringArrayWrappersType: 'function',
  splitStrings: true,
  splitStringsChunkLength: 16,
  // transformObjectKeys 会把条件/短路表达式内对象字面量提前到块首求值，破坏 `ready && { top: coords.top }` 短路保护。
  transformObjectKeys: false,
  numbersToExpressions: true,
  simplify: true,
  controlFlowFlattening: true,
  controlFlowFlatteningThreshold: 0.45,
  deadCodeInjection: false,
  // 禁用 selfDefending/debugProtection，防止跨 WKWebView/WebKitGTK Function.toString() 差异引发 ReDoS 卡死；
  // 原生调试器已由 Go 侧 DevToolsDisabled + -tags mygo_noinspector,studio_release 硬锁死。
  selfDefending: false,
  debugProtection: false,
  disableConsoleOutput: false,
  sourceMap: false,
};

export function createChunkObfuscationOptions(overrides = {}) {
  return {
    ...obfuscationOptions,
    seed: crypto.randomInt(1, 0x7fffffff),
    ...overrides,
  };
}

/**
 * 将包含业务语义的正则表达式字面量（如 /invalid_grant|token expired/i）重写为
 * `new RegExp("...", "...")`，使正则模式串被纳入后续 javascript-obfuscator 的加密 stringArray，
 * 避免业务正则在打包产物中以明文裸露。纯符号短正则（如 /\s+/g）保持原样以兼顾热路径性能。
 */
export function rewriteSensitiveRegExpLiterals(code, filename = 'chunk.js') {
  const sf = ts.createSourceFile(filename, code, ts.ScriptTarget.Latest, true, ts.ScriptKind.JS);
  const edits = [];

  function visit(node) {
    if (node.kind === ts.SyntaxKind.RegularExpressionLiteral) {
      const raw = node.text;
      const lastSlash = raw.lastIndexOf('/');
      if (lastSlash > 1) {
        const body = raw.slice(1, lastSlash);
        const flags = raw.slice(lastSlash + 1);
        const hasSemanticToken = body.length >= 8 && (/[A-Za-z_]{3,}/.test(body) || /[^\x00-\x7f]/.test(body));
        if (hasSemanticToken) {
          const patternStr = body.replace(/(^|[^\\])(\\\\)*\\\//g, '$1$2/');
          edits.push({
            start: node.getStart(sf),
            end: node.getEnd(),
            replacement: `new RegExp(${JSON.stringify(patternStr)}, ${JSON.stringify(flags)})`,
          });
        }
      }
    }
    ts.forEachChild(node, visit);
  }
  visit(sf);

  if (edits.length === 0) return code;
  edits.sort((a, b) => b.start - a.start);
  let out = code;
  for (const edit of edits) {
    out = out.slice(0, edit.start) + edit.replacement + out.slice(edit.end);
  }
  return out;
}

function walkSourceFiles(dir, out = []) {
  for (const ent of readdirSync(dir, { withFileTypes: true })) {
    const full = join(dir, ent.name);
    if (ent.isDirectory()) {
      if (ent.name === '__tests__' || ent.name === 'node_modules') continue;
      walkSourceFiles(full, out);
    } else if (/\.(?:ts|tsx)$/.test(ent.name) && !/\.(?:test|spec)\.(?:ts|tsx)$/.test(ent.name)) {
      out.push(full);
    }
  }
  return out;
}

/**
 * 构建期扫描 frontend/src/i18n 全部词典键名，并自动排除在非 i18n 模块中作为普通属性或 IPC 事件名
 * 出现过的重名标识符，生成单次构建唯一的无语义短键映射表，彻底抹除全站近两千个高语义驼峰词条 Key。
 */
function buildI18nKeyMap(srcRoot) {
  const i18nDir = join(srcRoot, 'i18n');
  const allFiles = walkSourceFiles(srcRoot);
  const candidateKeys = new Set();

  for (const file of allFiles) {
    const norm = file.replaceAll('\\', '/');
    if (!norm.includes('/src/i18n/')) continue;
    const sf = ts.createSourceFile(file, readFileSync(file, 'utf8'), ts.ScriptTarget.Latest, true, ts.ScriptKind.TS);
    const collect = (node) => {
      if (ts.isPropertyAssignment(node) && (ts.isIdentifier(node.name) || ts.isStringLiteral(node.name))) {
        if (node.name.text.length >= 8) {
          candidateKeys.add(node.name.text);
        }
      }
      ts.forEachChild(node, collect);
    };
    collect(sf);
  }

  const excluded = new Set();
  for (const file of allFiles) {
    const norm = file.replaceAll('\\', '/');
    if (norm.includes('/src/i18n/')) continue;
    const isIpcOrBindings = norm.endsWith('/src/mygo.ts') || norm.includes('/src/ipc/');
    const sf = ts.createSourceFile(
      file,
      readFileSync(file, 'utf8'),
      ts.ScriptTarget.Latest,
      true,
      norm.endsWith('.tsx') ? ts.ScriptKind.TSX : ts.ScriptKind.TS
    );
    const check = (node) => {
      if (
        (ts.isPropertyAssignment(node) ||
          ts.isMethodDeclaration(node) ||
          ts.isPropertySignature(node) ||
          ts.isMethodSignature(node) ||
          ts.isGetAccessorDeclaration(node) ||
          ts.isSetAccessorDeclaration(node)) &&
        node.name &&
        (ts.isIdentifier(node.name) || ts.isStringLiteral(node.name)) &&
        candidateKeys.has(node.name.text)
      ) {
        excluded.add(node.name.text);
      } else if (ts.isShorthandPropertyAssignment(node) && candidateKeys.has(node.name.text)) {
        excluded.add(node.name.text);
      } else if (ts.isBindingElement(node)) {
        const prop = node.propertyName && ts.isIdentifier(node.propertyName)
          ? node.propertyName.text
          : ts.isIdentifier(node.name) ? node.name.text : '';
        if (prop && candidateKeys.has(prop)) excluded.add(prop);
      } else if (isIpcOrBindings && ts.isStringLiteral(node) && candidateKeys.has(node.text)) {
        excluded.add(node.text);
      }
      ts.forEachChild(node, check);
    };
    check(sf);
  }

  const salt = crypto.randomBytes(16);
  const used = new Set();
  const keyMap = new Map();
  for (const key of candidateKeys) {
    if (excluded.has(key)) continue;
    let attempt = 0;
    while (true) {
      const digest = crypto.createHmac('sha256', salt).update(`${key}:${attempt}`).digest('base64url');
      const short = 'k' + digest.replace(/[^A-Za-z0-9]/g, '').slice(0, 5);
      if (short.length === 6 && !used.has(short) && !candidateKeys.has(short)) {
        used.add(short);
        keyMap.set(key, short);
        break;
      }
      attempt += 1;
    }
  }
  return { i18nDir: i18nDir.replaceAll('\\', '/'), keyMap };
}

function rewriteCompiledI18nReferences(code, normId, keyMap) {
  if (!keyMap || keyMap.size === 0) return null;
  const isI18nModule = normId.includes('/src/i18n/');
  const sf = ts.createSourceFile(normId, code, ts.ScriptTarget.Latest, true, ts.ScriptKind.JS);
  const edits = [];

  function visit(node) {
    if (isI18nModule && ts.isPropertyAssignment(node) && (ts.isIdentifier(node.name) || ts.isStringLiteral(node.name))) {
      const mapped = keyMap.get(node.name.text);
      if (mapped) {
        edits.push({
          start: node.name.getStart(sf),
          end: node.name.getEnd(),
          replacement: `[${JSON.stringify(mapped)}]`,
        });
      }
    } else if (ts.isPropertyAccessExpression(node) && ts.isIdentifier(node.name)) {
      const mapped = keyMap.get(node.name.text);
      if (mapped) {
        if (node.questionDotToken) {
          edits.push({
            start: node.questionDotToken.getStart(sf),
            end: node.name.getEnd(),
            replacement: `?.[${JSON.stringify(mapped)}]`,
          });
        } else {
          edits.push({
            start: node.expression.getEnd(),
            end: node.name.getEnd(),
            replacement: `[${JSON.stringify(mapped)}]`,
          });
        }
      }
    } else if (ts.isStringLiteral(node) || ts.isNoSubstitutionTemplateLiteral(node)) {
      const parent = node.parent;
      const isModulePath =
        parent && (ts.isImportDeclaration(parent) || ts.isExportDeclaration(parent)) && parent.moduleSpecifier === node;
      const isHandledDictKey = isI18nModule && parent && ts.isPropertyAssignment(parent) && parent.name === node;
      if (!isModulePath && !isHandledDictKey) {
        const mapped = keyMap.get(node.text);
        if (mapped) {
          edits.push({
            start: node.getStart(sf),
            end: node.getEnd(),
            replacement: JSON.stringify(mapped),
          });
        }
      }
    }
    ts.forEachChild(node, visit);
  }
  visit(sf);

  if (edits.length === 0) return null;
  edits.sort((a, b) => b.start - a.start);
  let out = code;
  for (const edit of edits) {
    out = out.slice(0, edit.start) + edit.replacement + out.slice(edit.end);
  }
  return { code: out, map: null };
}

function containsAppSourceModule(chunk) {
  const ids = chunk.moduleIds ?? Object.keys(chunk.modules ?? {});
  return ids.some((id) => {
    const normalized = String(id).replaceAll('\\', '/');
    return normalized.includes('/frontend/src/') && !normalized.includes('/node_modules/');
  });
}

export function releaseObfuscation(enabled) {
  if (!enabled) return null;
  const scriptsDir = dirname(fileURLToPath(import.meta.url));
  const srcRoot = resolve(scriptsDir, '../src');
  let processed = 0;
  let processedEntries = 0;
  let i18nKeyMap = null;

  return {
    name: 'studio-release-obfuscation',
    apply: 'build',
    enforce: 'post',
    buildStart() {
      processed = 0;
      processedEntries = 0;
      const built = buildI18nKeyMap(srcRoot);
      i18nKeyMap = built.keyMap;
      console.log(`[obfuscation] mapped ${i18nKeyMap.size} i18n semantic keys to ephemeral tokens`);
    },
    transform(code, id) {
      const cleanId = id.split('?')[0].replaceAll('\\', '/');
      if (
        !cleanId.includes('/frontend/src/') ||
        cleanId.includes('/node_modules/') ||
        cleanId.endsWith('/src/mygo.ts') ||
        !/\.(?:ts|tsx)$/.test(cleanId)
      ) {
        return null;
      }
      return rewriteCompiledI18nReferences(code, cleanId, i18nKeyMap);
    },
    renderChunk: {
      order: 'post',
      async handler(code, chunk) {
        if (chunk.name.startsWith('vendor-') || chunk.name === 'rolldown-runtime') {
          if (containsAppSourceModule(chunk)) {
            this.error(`Vendor/runtime chunk "${chunk.name}" unexpectedly contains application source`);
          }
          return null;
        }
        const preparedCode = rewriteSensitiveRegExpLiterals(code, `${chunk.name}.js`);
        const { default: obfuscator } = await import('javascript-obfuscator');
        const result = obfuscator.obfuscate(preparedCode, createChunkObfuscationOptions());
        processed += 1;
        if (chunk.isEntry) processedEntries += 1;
        return { code: result.getObfuscatedCode(), map: null };
      },
    },
    generateBundle() {
      if (processed === 0 || processedEntries === 0) {
        this.error('Release build did not obfuscate application/entry chunks');
      }
      console.log(`[obfuscation] ${processed} application chunks (${processedEntries} entry) processed; vendor/runtime chunks skipped`);
    },
  };
}
