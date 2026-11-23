#!/usr/bin/env node
/**
 * 混淆 Go 侧嵌入的宿主注入脚本。
 *
 * 仓库源文件保持可读以便 Go 单测执行静态契约断言；发布构建在编译期通过 overlay + 压缩加密嵌入
 * 替换为本脚本生成的混淆版本。复用 browser-no-eval 预设以确保满足宿主 IDE 的
 * 严格 CSP 与 Trusted Types（无 eval / new Function / innerHTML）。
 */

import { mkdirSync, readFileSync, writeFileSync } from 'node:fs';
import { dirname, resolve } from 'node:path';
import vm from 'node:vm';
import obfuscator from 'javascript-obfuscator';
import { createChunkObfuscationOptions, rewriteSensitiveRegExpLiterals } from './obfuscate-release.mjs';

const [, , inputArg, outputArg] = process.argv;
if (!inputArg || !outputArg) {
  console.error('usage: node obfuscate-hud.mjs <input.js> <output.js>');
  process.exit(1);
}

const inputPath = resolve(inputArg);
const outputPath = resolve(outputArg);
const source = readFileSync(inputPath, 'utf8');
const prepared = rewriteSensitiveRegExpLiterals(source, 'composer_hud.js');

const hudOptions = createChunkObfuscationOptions({
  // 独立 IIFE 注入脚本不含 ESM import，直接开启全脚本混淆。
  ignoreImports: false,
});

const code = obfuscator.obfuscate(prepared, hudOptions).getObfuscatedCode();

// 校验 1：不得引入受限 DOM 注入汇或动态代码执行，满足宿主 CSP/Trusted Types 红线。
for (const forbidden of ['innerHTML', 'outerHTML', 'document.write', 'new Function', 'eval(']) {
  if (code.includes(forbidden)) {
    throw new Error(`obfuscated composer_hud.js contains forbidden token: ${forbidden}`);
  }
}

// 校验 2：敏感锚点与内部辅助函数名必须已被转换，不得以明文留在产物中。
for (const plain of ['__studioBridge', 'data-studio-hud', 'readCollapsedPref', '实时生成与用量摘要']) {
  if (code.includes(plain)) {
    throw new Error(`obfuscated composer_hud.js still leaks plaintext token: ${plain}`);
  }
}

// 校验 3：语法解析检查，避免任何转换缺陷导致宿主 Runtime.evaluate 报 SyntaxError。
new vm.Script(code, { filename: 'composer_hud.obf.js' });

mkdirSync(dirname(outputPath), { recursive: true });
writeFileSync(outputPath, code, 'utf8');
console.log(`[obfuscation] composer_hud.js (${source.length}B -> ${code.length}B) -> ${outputPath}`);
