# 贡献指南

普通故障和功能建议请走 [README 的反馈入口](README.md#反馈与社区)；可能涉及凭据、用户数据或更新安全的问题，先看[安全报告说明](SECURITY.md)。代码变更向源码仓库提交 PR，发布安装包不属于贡献流程。

## 开始修改

- 按 [README 的构建说明](README.md#技术栈与本地构建)安装工具链和两份冻结锁文件中的依赖。包职责、调度规则及宿主边界见 [AGENTS.md](AGENTS.md)。
- 先找负责这项行为的包和已有用例。修改 RPC 时从 Go 契约开始，再运行 `task bindings` 并审查生成差异；不要直接编辑 `frontend/src/mygo.ts`。
- 测试使用一次性源码副本、独立的用户目录和共享数据目录。仅复制源码**不会**隔离本机账号、宿主配置或进程；需要验证切号、宿主启动或安装时，请用一次性虚拟机和测试数据，不要用日常账号。

## 选与改动对应的检查

下表命令从隔离副本的根目录执行。[CI 配置](.github/workflows/ci.yml)列出了完整门禁，[Taskfile.yml](Taskfile.yml) 提供本地入口。

| 改了什么 | 优先验证 |
| --- | --- |
| Go 业务逻辑 | 先跑受影响的包，例如 `go test ./pkg/pool -count=1 -timeout=180s`；跨包变更再跑 `task test`。 |
| 前端逻辑或页面 | `task frontend:verify` 检查逻辑、架构与绑定；`task frontend:build` 做类型检查、生产构建和资源检查。 |
| HUD 源分片 | `bun run --cwd frontend build:hud` 重新拼装，再用 `bun run --cwd frontend check:hud` 核对同步。 |

### 改动文件的格式门禁

在仓库根目录运行 `node scripts/check-format.mjs`，比较当前工作树与 `HEAD`；也可以运行 `node scripts/check-format.mjs <base>` 指定基点提交。比较的是磁盘上的最终内容，不是仅看暂存区：检查新增、修改、改名后的目标，以及未被 Git 忽略的未跟踪普通文件。删除项不检查，不沿符号链接读取文件。

- 仓库内所有改动的 `.go` 文件用 `gofmt -l` 检查整文件，不自动改写。
- `frontend/` 下的手写 `.ts`、`.tsx`、`.mts`、`.cts`、`.js`、`.jsx`、`.mjs`、`.cjs` 和 `.css`（包括 `frontend/scripts/`）检查整文件：行尾不能有空格或 tab，非空文件须以换行结束。LF、CRLF 和空文件均可；生成绑定 `frontend/src/mygo.ts` 除外。

CI 以深度 2 检出，在隔离源码副本中执行同一命令。PR 使用事件中的 `base.sha`，手动触发使用 `HEAD^1`；显式传入空值或无法解析到提交的基点都会失败，不回退到 `HEAD`。

PR 中写清原有行为、改动后的行为、实际运行的检查和未验证的平台。能用临时目录、保留域名或合成会话说明的问题，不要附真实账号导出、数据库或私有会话截图。引入第三方代码、字体或图标时说明来源，保留原许可和署名；项目的 [MIT 许可证](LICENSE) 不替代第三方许可。
