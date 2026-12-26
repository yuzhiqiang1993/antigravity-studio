// 仅供旧版桌面对照构建和 Vite 使用。
export const DEV_SERVER = { host: "127.0.0.1", port: 9245 } as const;

export const WEBVIEW_CONFIG = {
  devUrl: `http://${DEV_SERVER.host}:${DEV_SERVER.port}`,
  devCommand: "bun run --cwd frontend dev",
  buildCommand: "bun run --cwd frontend build",
  frontendDist: "frontend/dist",
} as const;
