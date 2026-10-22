// Run in renderChunk, not after writing dist: the bundler must hash the transformed
// code and update static/dynamic imports before MyGo embeds the frontend.
export const obfuscationOptions = {
  target: 'browser',
  compact: true,
  advertisement: false,
  seed: 1,
  identifierNamesGenerator: 'hexadecimal',
  renameGlobals: false,
  renameProperties: false,
  ignoreImports: true,
  stringArray: true,
  stringArrayThreshold: 1,
  stringArrayEncoding: ['base64'],
  stringArrayCallsTransform: false,
  stringArrayRotate: true,
  stringArrayShuffle: true,
  transformObjectKeys: false,
  simplify: false,
  controlFlowFlattening: false,
  deadCodeInjection: false,
  selfDefending: false,
  debugProtection: false,
  disableConsoleOutput: false,
  sourceMap: false,
};

export function releaseObfuscation(enabled) {
  if (!enabled) return null;
  let processed = 0;
  return {
    name: 'studio-release-obfuscation',
    apply: 'build',
    enforce: 'post',
    buildStart() {
      processed = 0;
    },
    renderChunk: {
      order: 'post',
      async handler(code, chunk) {
        if (chunk.name.startsWith('vendor-') || chunk.name === 'rolldown-runtime') return null;
        const { default: obfuscator } = await import('javascript-obfuscator');
        const result = obfuscator.obfuscate(code, obfuscationOptions);
        processed += 1;
        return { code: result.getObfuscatedCode(), map: null };
      },
    },
    generateBundle() {
      if (processed === 0) this.error('Release build did not obfuscate any application chunks');
      console.log(`[obfuscation] ${processed} application chunks processed; vendor/runtime chunks skipped`);
    },
  };
}
