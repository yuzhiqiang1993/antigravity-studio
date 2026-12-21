import { defineConfig } from "mygo-cli";
import { DEV_SERVER } from "./frontend/devServer";

export default defineConfig({
  name: "Antigravity Studio",
  identifier: "com.yuzhiqiang.antigravity.studio.go",
  version: "1.25.0",
  copyright: "Copyright © 2026 yuzhiqiang. All rights reserved.",
  devUrl: `http://${DEV_SERVER.host}:${DEV_SERVER.port}`,
  devCommand: "bun run --cwd frontend dev",
  buildCommand: "bun run --cwd frontend build",
  frontendDist: "frontend/dist",
  bindings: "frontend/src/mygo.ts",
  out: "build",
  icon: "build/appicon.png",
  windows: {
    installerInclude: "build/installer.nsh",
  },
  linux: {
    comment: "Multi-account AI gateway & host manager for Antigravity",
    categories: ["Development", "Utility"],
    depends: ["libayatana-appindicator3-1"],
    command: "antigravity-studio",
  },
});
