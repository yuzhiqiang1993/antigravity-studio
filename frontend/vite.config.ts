import { defineConfig } from "vite";
import react from "@vitejs/plugin-react";
import tailwindcss from "@tailwindcss/vite";
import { releaseObfuscation } from "./scripts/obfuscate-release.mjs";

// 前端绑定统一由 mygo 生成到 src/mygo.ts（见 mygo.config.ts），
// 不再使用 wails 生成的 bindings 目录，故无需 @wailsio/runtime 的 vite 插件。
// https://vitejs.dev/config/
export default defineConfig(({ command, mode }) => ({
  server: {
    host: "127.0.0.1",
    port: Number(process.env.WAILS_VITE_PORT) || 9245,
    strictPort: true,
  },
  plugins: [
    react(),
    tailwindcss(),
    releaseObfuscation(command === 'build' && mode === 'production' && process.env.STUDIO_OBFUSCATE === '1'),
  ],
  build: {
    sourcemap: false,
    emptyOutDir: true,
    chunkSizeWarningLimit: 1000,
    rollupOptions: {
      output: {
        manualChunks(id: string) {
          if (id.includes('node_modules')) {
            if (id.includes('lucide-react')) {
              return 'vendor-icons';
            }
            if (id.includes('gsap')) {
              return 'vendor-gsap';
            }
            if (id.includes('/react/') || id.includes('/react-dom/') || id.includes('/scheduler/')) {
              return 'vendor-react';
            }
            return 'vendor-libs';
          }
          if (id.includes('/screens/Accounts/dialogs/AccountWake')) {
            return 'dialog-account-wake';
          }
          if (id.includes('/screens/Accounts/dialogs/ClaudeScreening')) {
            return 'dialog-claude-screening';
          }
          if (id.includes('/screens/Accounts/dialogs/')) {
            return 'dialogs-accounts-general';
          }
        },
      },
    },
  },
}));
