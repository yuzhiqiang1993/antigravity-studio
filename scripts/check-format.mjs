import { execFileSync } from 'node:child_process';
import { lstatSync, readFileSync } from 'node:fs';

function git(...args) {
  const bytes = execFileSync('git', args, { maxBuffer: 64 * 1024 * 1024 });
  // Never turn an undecodable Git path into the name of a different file.
  return new TextDecoder('utf-8', { fatal: true, ignoreBOM: true }).decode(bytes);
}

function isRegularFile(file) {
  const parts = file.split('/');
  let path = '.';
  for (const [index, part] of parts.entries()) {
    if (!part || part === '.' || part === '..' || (process.platform === 'win32' && /[:\\]/.test(part))) {
      throw new Error(`unsafe Git path: ${JSON.stringify(file)}`);
    }
    path += `/${part}`;
    // Checking only the leaf would follow a symlink in a parent directory.
    const stat = lstatSync(path, { throwIfNoEntry: false });
    if (index === parts.length - 1) return stat?.isFile();
    if (!stat?.isDirectory()) return false;
  }
}

function report(location, message) {
  console.error(`${location}: ${message}`);
  process.exitCode = 1;
}

function checkFrontend(file, label) {
  const text = readFileSync(file, 'utf8');
  const lines = text.split('\n');
  for (const [i, line] of lines.entries()) {
    if (/[ \t]\r?$/.test(line)) report(`${label}:${i + 1}`, 'trailing whitespace');
  }
  if (text && !text.endsWith('\n')) report(`${label}:${lines.length}`, 'missing final newline');
}

function main(args) {
  if (args.length > 1 || args[0] === '') throw new Error('usage: node scripts/check-format.mjs [base]');
  if (git('rev-parse', '--show-prefix').trimEnd()) throw new Error('run from the repository root');
  const base = git('rev-parse', '--verify', '--end-of-options', `${args[0] ?? 'HEAD'}^{commit}`).trim();
  // Without rename detection a rename is D + A; only its destination is needed.
  const tracked = git('diff', '--no-renames', '--name-only', '-z', '--diff-filter=AMT', base, '--');
  const untracked = git('ls-files', '--others', '--exclude-standard', '-z', '--');
  for (const file of new Set((tracked + untracked).split('\0'))) {
    const go = file.endsWith('.go');
    if (!go && !(file.startsWith('frontend/') && /\.(?:[jt]sx?|[cm][jt]s|css)$/.test(file))) continue;
    if (file === 'frontend/src/mygo.ts' || !isRegularFile(file)) continue;
    const label = JSON.stringify(file);
    if (go) {
      if (execFileSync('gofmt', ['-l', `./${file}`]).length) report(label, 'not formatted with gofmt');
    } else {
      checkFrontend(file, label);
    }
  }
}

try {
  main(process.argv.slice(2));
} catch (error) {
  report('check-format', error.message);
}
