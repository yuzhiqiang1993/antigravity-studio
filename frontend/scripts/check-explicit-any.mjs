#!/usr/bin/env node
// noImplicitAny 不限制手写的显式 any；只检查类型节点，不匹配注释、属性名或字符串。
import { readFileSync } from 'node:fs';
import { relative, resolve } from 'node:path';
import { fileURLToPath } from 'node:url';
import ts from 'typescript';

const src = fileURLToPath(new URL('../src/', import.meta.url));
const generated = resolve(src, 'mygo.ts');
const files = ts.sys.readDirectory(src, ['.ts', '.tsx', '.mts', '.cts']).filter(file => file !== generated);
if (!files.length) throw new Error(`No handwritten TypeScript files found in ${src}`);

let violations = 0;
for (const file of files) {
  const source = ts.createSourceFile(file, readFileSync(file, 'utf8'), ts.ScriptTarget.Latest);
  function visit(node) {
    if (node.kind === ts.SyntaxKind.AnyKeyword) {
      const { line, character } = source.getLineAndCharacterOfPosition(node.getStart(source));
      console.error(`${relative(src, file)}:${line + 1}:${character + 1}: explicit any`);
      violations++;
    }
    ts.forEachChild(node, visit);
  }
  visit(source);
}
if (violations) process.exitCode = 1;
else console.log(`[check-explicit-any] OK: ${files.length} files`);
