import { basename } from "node:path";
import { defineConfig } from "vite";
import react from "@vitejs/plugin-react";
import tailwindcss from "@tailwindcss/vite";

// 前端绑定由 MyGo 生成到 src/mygo.ts（见 mygo.config.ts）。
export default defineConfig({
  server: {
    host: "127.0.0.1",
    port: Number(process.env.WAILS_VITE_PORT) || 9245,
    strictPort: true,
  },
  plugins: [react(), tailwindcss()],
  build: {
    minify: true,
    sourcemap: false,
    emptyOutDir: true,
    chunkSizeWarningLimit: 1000,
    rolldownOptions: {
      output: {
        codeSplitting: {
          groups: [
            { name: 'vendor-icons', test: /[/\\]node_modules[/\\]lucide-react[/\\]/ },
            { name: 'vendor-react', test: /[/\\]node_modules[/\\](react|react-dom|scheduler)[/\\]/ },
            { name: 'vendor-libs', test: /[/\\]node_modules[/\\]/ },
            { name: 'domain', test: /[/\\]src[/\\]domain[/\\]/, entriesAware: true },
            // 仅分包，不延迟切页。按入口区分共享依赖，托盘不会带入整页。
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
});
