import { defineConfig } from "vite";
import react from "@vitejs/plugin-react";
import tailwindcss from "@tailwindcss/vite";

// 前端绑定统一由 mygo 生成到 src/mygo.ts（见 mygo.config.ts），
// 不再使用 wails 生成的 bindings 目录，故无需 @wailsio/runtime 的 vite 插件。
// https://vitejs.dev/config/
export default defineConfig({
  server: {
    host: "127.0.0.1",
    port: Number(process.env.WAILS_VITE_PORT) || 9245,
    strictPort: true,
  },
  plugins: [react(), tailwindcss()],
  build: {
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
          if (id.includes('/screens/Overview/')) {
            return 'screen-overview';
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
          if (id.includes('/screens/Accounts/')) {
            return 'screen-accounts';
          }
          if (id.includes('/screens/Models/')) {
            return 'screen-models';
          }
          if (id.includes('/screens/Sessions/')) {
            return 'screen-sessions';
          }
          if (id.includes('/screens/Usage/')) {
            return 'screen-usage';
          }
          if (id.includes('/screens/Activity/')) {
            return 'screen-activity';
          }
          if (id.includes('/screens/Settings/')) {
            return 'screen-settings';
          }
        },
      },
    },
  },
});
