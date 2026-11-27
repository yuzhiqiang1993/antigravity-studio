#!/usr/bin/env node
import { lstat, readdir, readFile } from 'node:fs/promises';
import { extname, join, relative, resolve } from 'node:path';
import { fileURLToPath } from 'node:url';

const defaultDist = fileURLToPath(new URL('../dist/', import.meta.url));
const requireObfuscated = process.env.STUDIO_OBFUSCATE === '1';
const exposedAssetPrefixPattern = /^(?:App|Account|AddAccount|Claude|ManageAccount|QuotaRefresh|Studio|Tray|chartGeometry|usageNumber|useTheme|useTray|vendor-|dialogs?-|index-|rolldown-)/;
const plaintextLeakPatterns = [
  /(['"`])StudioService\.[A-Z]/,
  /(['"`])应用偏好与配置\1/,
  /(['"`])\[Events\] Failed to bind /,
  /\b(?:accountsWakeStep3RunningHint|claudeScreeningProgressOverview|composerHudStopHostBtn|settingsNetworkDiagTitle)\b/,
  /\/[^/\r\n]*invalid_grant\|token\s*\(\?:expired\|revoked\)/i,
];
const obfuscatedCodeMarkerPattern = /(?:_0x[0-9a-f]{4,}|0x[0-9a-f]+\*-?0x[0-9a-f]+|\(function\([A-Za-z_$][\w$]*,[A-Za-z_$][\w$]*\)\{(?:let|const|var) [A-Za-z_$][\w$]*=\{(?:[A-Za-z0-9_$]+:(?:\d+|['"`][^'"`]{4}['"`]),){3})/;
const forbiddenDirectories = new Set([
  '.git', '.svn', '.hg', 'node_modules', '__tests__', '__mocks__',
  '__snapshots__', 'coverage', '.nyc_output', 'test-results', 'playwright-report',
]);
const forbiddenFiles = [
  [/\.map$/i, 'source map'],
  [/^\.env(?:\..*)?$|^\.envrc$/i, 'environment file'],
  [/\.(?:pem|key|p12|pfx|jks|keystore)$/i, 'key material'],
  [/^id_(?:rsa|dsa|ecdsa|ed25519)$|^(?:credentials|secrets|service-account)\.json$/i, 'credentials'],
  [/\.(?:ts|tsx|jsx|vue|svelte|coffee)$/i, 'uncompiled source'],
  [/\.(?:bak|orig|rej|swp|swo)$|~$|^#.*#$|\.(?:js|mjs|cjs|css|html|ts|tsx|jsx)\.(?:old|backup)$/i, 'source backup'],
  [/\.(?:test|spec)\.(?:[cm]?js|jsx|ts|tsx)(?:\.map)?$|\.snap$|^lcov\.info$/i, 'test artifact'],
];

function hasSourceMapDirective(source, javascript) {
  // Match comments, skipping quoted literals rather than searching arbitrary text.
  // Regex literals are skipped too, so /["']/ does not start a quoted string.
  const tokens = javascript
    ? /"(?:\\[\s\S]|[^"\\])*"|'(?:\\[\s\S]|[^'\\])*'|`(?:\\[\s\S]|[^`\\])*`|(\/\/[^\r\n\u2028\u2029]*|\/\*[\s\S]*?\*\/)|\/(?![/*])(?:\\[^\r\n]|\[(?:\\[^\r\n]|[^\]\\\r\n])*\]|[^/\\\[\r\n])+\/(?![/*])[a-z]*/g
    : /"(?:\\[\s\S]|[^"\\])*"|'(?:\\[\s\S]|[^'\\])*'|(\/\*[\s\S]*?\*\/)/g;
  for (const match of source.matchAll(tokens)) {
    if (match[1] && /^\/[/\*]\s*[#@]\s*sourceMappingURL\s*=/.test(match[1])) {
      return true;
    }
  }
  return false;
}

function containsSourceMap(source, extension) {
  if (extension === '.html') {
    // Only executable/style content: not prose, licenses or SVG metadata.
    return [...source.matchAll(/<(script|style)\b[^>]*>([\s\S]*?)<\/\1\s*>/gi)]
      .some((match) => hasSourceMapDirective(match[2], match[1].toLowerCase() === 'script'));
  }
  return hasSourceMapDirective(source, extension !== '.css');
}

async function checkReleaseAssets(directory) {
  let files = 0;
  let bytes = 0;
  let hasObfuscatedMarkers = false;
  const failures = [];
  async function visit(path) {
    const label = relative(directory, path).replaceAll('\\', '/') || '.';
    const stat = await lstat(path);
    if (stat.isSymbolicLink()) {
      failures.push(`${label}: symlink is not allowed`);
      return;
    }
    if (stat.isDirectory()) {
      for (const name of await readdir(path)) {
        const child = join(path, name);
        // Check names at every depth, including directories named like files.
        const rule = forbiddenFiles.find(([pattern]) => pattern.test(name));
        if (forbiddenDirectories.has(name.toLowerCase()) || rule) {
          failures.push(`${relative(directory, child)}: ${rule?.[1] || 'development/test directory'}`);
        } else {
          await visit(child);
        }
      }
      return;
    }
    if (!stat.isFile()) {
      failures.push(`${label}: not a regular file`);
      return;
    }
    files += 1;
    bytes += stat.size;
    const extension = extname(path).toLowerCase();
    if (requireObfuscated && label.startsWith('assets/') && (extension === '.js' || extension === '.css')) {
      const base = label.slice('assets/'.length);
      if (exposedAssetPrefixPattern.test(base)) {
        failures.push(`${label}: release asset filename exposes module/component name`);
      }
    }
    if (['.js', '.mjs', '.cjs', '.css', '.html'].includes(extension)) {
      const content = await readFile(path, 'utf8');
      if (containsSourceMap(content, extension)) {
        failures.push(`${label}: sourceMappingURL directive (external or inline)`);
      }
      if (requireObfuscated && extension === '.js') {
        for (const pattern of plaintextLeakPatterns) {
          if (pattern.test(content)) {
            failures.push(`${label}: unobfuscated application literal leaked (${pattern})`);
            break;
          }
        }
        if (obfuscatedCodeMarkerPattern.test(content)) {
          hasObfuscatedMarkers = true;
        }
      }
    }
  }

  const root = await lstat(directory);
  if (root.isSymbolicLink() || !root.isDirectory()) {
    throw new Error('output must be a real directory, not a symlink or file');
  }
  await visit(directory);
  if (files === 0 || bytes === 0) failures.push('output is empty (no non-empty release files)');
  if (requireObfuscated && !hasObfuscatedMarkers) {
    failures.push('no obfuscated JavaScript chunks detected under STUDIO_OBFUSCATE=1');
  }
  if (failures.length) throw new Error(failures.join('\n'));
  console.log(`[release-assets] OK: ${files} files checked in ${directory}`);
}

try {
  if (process.argv.length > 3) throw new Error('usage: node check-release-assets.mjs [dist-directory]');
  await checkReleaseAssets(process.argv[2] ? resolve(process.argv[2]) : defaultDist);
} catch (error) {
  console.error(`[release-assets] FAILED: ${error.message}`);
  process.exitCode = 1;
}
