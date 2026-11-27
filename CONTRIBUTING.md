# Contributing to Antigravity Studio

欢迎为 **Antigravity Studio** 提交 Issue、改进建议与 Pull Request！
Contributions, bug reports, and Pull Requests are welcome.

---

## 1. 开发环境要求 / Prerequisites

- **Go**: `1.27.3`（参见 [`go.mod`](./go.mod)）
- **Bun**: `1.3+`（用于安装依赖及构建前端，请勿提交 `package-lock.json` / `yarn.lock` / `pnpm-lock.yaml`）
- **MyGo**: 由根目录 `package.json` 锁定（`0.7.4`）
- **Task**（可选）: 可使用 `Taskfile.yml` 中的快捷命令

## 2. 本地启动与开发 / Local Development

```bash
# 安装根目录和前端依赖
bun install
bun install --cwd frontend

# 启动桌面开发模式（含热重载）
bunx mygo dev
```

### Google OAuth 桌面客户端凭据配置（可选）

出于安全与开源合规考虑，源码仓库中不包含硬编码的 Google OAuth Client Secret。

- 官方发布的安装包由发布流程在构建期通过 `-ldflags` 注入；
- 本地从源码运行或自行打包时，如需调试内置 Google OAuth 授权登录，可通过环境变量提供您自己的桌面应用 OAuth 凭据：

```bash
export ANTIGRAVITY_GOOGLE_CLIENT_ID="example.desktop.invalid"
export ANTIGRAVITY_GOOGLE_CLIENT_SECRET="your-client-secret"
```

> **注意**：请勿将任何真实凭据、`.env` 文件、个人邮箱、Refresh Token 或本机账号配置提交到仓库或粘贴到公开 Issue / PR 中。

## 3. 提交前验证门禁 / Verification Checks

在提交 Pull Request 之前，请确保本地通过以下检查：

```bash
# 前端类型检查、纯逻辑测试、i18n 与架构边界门禁、绑定一致性检查、HUD 拼装检查
./frontend/node_modules/.bin/tsc -p frontend/tsconfig.json --noEmit
bun run --cwd frontend verify
bun run --cwd frontend check:bindings
bun run --cwd frontend check:hud

# Go 静态检查、单元测试及生产源码体量门禁（单文件 <= 600 行，单函数 <= 120 行）
go vet ./...
go test ./... -count=1 -timeout=180s
```

如修改了 Go 侧对外 RPC 方法或结构体字段，请执行 `bunx mygo generate` 同步更新 `frontend/src/mygo.ts`，并在提交前检查生成的 diff。

## 4. 开源协议与贡献授权 / License & Contribution Terms

本项目采用 **GNU Affero General Public License v3.0 (AGPL-3.0)** 协议，并附带 [`NOTICE`](./NOTICE) 中的 AGPL-3.0 第 7 条署名与商标附加条款。

提交 Pull Request 即表示您确认：
1. 所提交的内容为您本人原创或您拥有合法授权进行开源分发；
2. 您同意您的贡献在 **GNU AGPL-3.0** 及 [`NOTICE`](./NOTICE) 条款下向本项目及社区授权。

By submitting a Pull Request, you confirm that your contribution is your original work (or you have the right to submit it) and agree to license it under the project's **GNU AGPL-3.0** license and [`NOTICE`](./NOTICE) terms.
