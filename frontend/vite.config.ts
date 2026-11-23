import { basename } from "node:path";
import { defineConfig } from "vite";
import react from "@vitejs/plugin-react";
import tailwindcss from "@tailwindcss/vite";
import { releaseObfuscation } from "./scripts/obfuscate-release.mjs";

// 前端绑定由 MyGo 生成到 src/mygo.ts（见 mygo.config.ts）。
// https://vitejs.dev/config/
export default defineConfig(({ command, mode }) => {
  const obfuscate = command === 'build' && mode === 'production' && process.env.STUDIO_OBFUSCATE === '1';
  return {
    server: {
      host: "127.0.0.1",
      port: Number(process.env.WAILS_VITE_PORT) || 9245,
      strictPort: true,
    },
    plugins: [
      react(),
      tailwindcss(),
      releaseObfuscation(obfuscate),
    ],
    build: {
      sourcemap: false,
      emptyOutDir: true,
      chunkSizeWarningLimit: obfuscate ? 1600 : 1000,
      rolldownOptions: {
        output: {
          ...(obfuscate ? {
            // 发布混淆隐藏组件与页面模块名，避免 chunk 文件名与动态 import 表直接暴露源码结构。
            entryFileNames: 'assets/[hash].js',
            chunkFileNames: 'assets/[hash].js',
            assetFileNames: 'assets/[hash][extname]',
          } : {}),
          codeSplitting: {
            groups: [
              { name: 'vendor-icons', test: /[/\\]node_modules[/\\]lucide-react[/\\]/ },
              { name: 'vendor-gsap', test: /[/\\]node_modules[/\\]gsap[/\\]/ },
              { name: 'vendor-react', test: /[/\\]node_modules[/\\](react|react-dom|scheduler)[/\\]/ },
              { name: 'vendor-libs', test: /[/\\]node_modules[/\\]/ },
              // 先分出跨页面的领域逻辑，避免它随某一页一起混淆后再次超限。
              { name: 'domain', test: /[/\\]src[/\\]domain[/\\]/, entriesAware: true },
              // 仅分包，不延迟切页（发布态输出名由 chunkFileNames 匿名化为 [hash].js）。按入口区分共享依赖，托盘不会带入整页。
              {
                debugName: 'screens',
                test: /[/\\]src[/\\]screens[/\\][^/\\]+[/\\][^/\\]+Screen\.tsx$/,
                name: (id: string) => basename(id, '.tsx'),
                entriesAware: true,
              },
            ],
          },
        },
      },
    },
  };
});
