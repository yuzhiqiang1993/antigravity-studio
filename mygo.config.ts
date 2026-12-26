import { defineConfig } from "mygo-cli";

// 与 Go 构建条件一致。只有显式选择旧版时才读取 Vite 的配置。
const tags = process.env.GOFLAGS?.match(/(?:^|\s)-{1,2}tags=([^\s]+)/)?.[1].split(",") ?? [];
const web = tags.includes("studio_webview") && !tags.includes("mygo_nowebview");
const frontend = web ? (await import("./frontend/devServer.ts")).WEBVIEW_CONFIG : {};

export default defineConfig({
  name: "Antigravity Studio",
  identifier: "com.yuzhiqiang.antigravity.studio.go",
  version: "1.28.0",
  copyright: "Copyright © 2026 yuzhiqiang. All rights reserved.",
  ...frontend,
  // MyGo 会自动识别旧前端的 mygo-runtime 依赖。原生构建只允许写入忽略目录。
  bindings: web || process.env.MYGO_CONFIG_COMMAND === "generate" ? "frontend/src/mygo.ts" : ".mygo/native-bindings.ts",
  out: "build",
  icon: "build/appicon.png",
  windows: {
    installerInclude: "build/installer.nsh",
  },
  linux: {
    webview: web,
    comment: "Multi-account AI gateway & host manager for Antigravity",
    categories: ["Development", "Utility"],
    command: "antigravity-studio",
  },
});
