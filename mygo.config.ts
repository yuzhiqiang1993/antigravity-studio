import { defineConfig } from "mygo-cli";

export default defineConfig({
  name: "Antigravity Studio",
  identifier: "com.yuzhiqiang.antigravity.studio.go",
  version: "1.28.0",
  copyright: "Copyright © 2026 yuzhiqiang. All rights reserved.",
  out: "build",
  icon: "build/appicon.png",
  macos: {
    icon: "build/AppIcon.icns",
  },
  windows: {
    installerInclude: "build/installer.nsh",
  },
  linux: {
    webview: false,
    comment: "Multi-account AI gateway & host manager for Antigravity",
    categories: ["Development", "Utility"],
    command: "antigravity-studio",
  },
});
