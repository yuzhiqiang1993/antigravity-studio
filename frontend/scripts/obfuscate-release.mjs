// Run in renderChunk, not after writing dist: the bundler must hash the transformed
// code and update static/dynamic imports before MyGo embeds the frontend.
// Use browser-no-eval so neither the embedded WebView nor injected host contexts rely on eval/new Function.
export const obfuscationOptions = {
  target: 'browser-no-eval',
  compact: true,
  advertisement: false,
  seed: 0,
  identifierNamesGenerator: 'hexadecimal',
  renameGlobals: false,
  renameProperties: false,
  ignoreImports: true,
  stringArray: true,
  stringArrayThreshold: 1,
  stringArrayEncoding: ['rc4'],
  stringArrayCallsTransform: true,
  stringArrayCallsTransformThreshold: 0.6,
  stringArrayRotate: true,
  stringArrayShuffle: true,
  stringArrayIndexShift: true,
  stringArrayWrappersCount: 1,
  stringArrayWrappersChainedCalls: true,
  stringArrayWrappersParametersMaxCount: 4,
  stringArrayWrappersType: 'function',
  splitStrings: true,
  splitStringsChunkLength: 24,
  // transformObjectKeys 会把条件/短路表达式内对象字面量提前到块首求值，破坏 `ready && { top: coords.top }` 短路保护。
  transformObjectKeys: false,
  numbersToExpressions: true,
  simplify: true,
  controlFlowFlattening: true,
  controlFlowFlatteningThreshold: 0.35,
  deadCodeInjection: false,
  // 禁用 selfDefending/debugProtection，防止跨 WKWebView/WebKitGTK Function.toString() 差异引发 ReDoS 卡死；
  // 原生调试器已由 Go 侧 -tags mygo_noinspector 禁用。
  selfDefending: false,
  debugProtection: false,
  disableConsoleOutput: false,
  sourceMap: false,
};

function containsAppSourceModule(chunk) {
  const ids = chunk.moduleIds ?? Object.keys(chunk.modules ?? {});
  return ids.some((id) => {
    const normalized = String(id).replaceAll('\\', '/');
    return normalized.includes('/frontend/src/') && !normalized.includes('/node_modules/');
  });
}

export function releaseObfuscation(enabled) {
  if (!enabled) return null;
  let processed = 0;
  let processedEntries = 0;
  return {
    name: 'studio-release-obfuscation',
    apply: 'build',
    enforce: 'post',
    buildStart() {
      processed = 0;
      processedEntries = 0;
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
        const { default: obfuscator } = await import('javascript-obfuscator');
        const result = obfuscator.obfuscate(code, obfuscationOptions);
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
