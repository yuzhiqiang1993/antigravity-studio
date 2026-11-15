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
      chunkSizeWarningLimit: 1000,
      rollupOptions: {
        output: {
          ...(obfuscate ? {
            // 发布混淆隐藏组件与页面模块名，避免 chunk 文件名与动态 import 表直接暴露源码结构。
            entryFileNames: 'assets/[hash].js',
            chunkFileNames: 'assets/[hash].js',
            assetFileNames: 'assets/[hash][extname]',
          } : {}),
          manualChunks(id: string) {
            const normalizedId = id.replaceAll('\\', '/');
            if (normalizedId.includes('node_modules')) {
              if (normalizedId.includes('lucide-react')) {
                return 'vendor-icons';
              }
              if (normalizedId.includes('gsap')) {
                return 'vendor-gsap';
              }
              if (normalizedId.includes('/react/') || normalizedId.includes('/react-dom/') || normalizedId.includes('/scheduler/')) {
                return 'vendor-react';
              }
              return 'vendor-libs';
            }
          },
        },
      },
    },
  };
});
