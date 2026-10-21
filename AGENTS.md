# Antigravity Studio Core - 项目指南与开发记忆

## 1. 项目定位与技术栈演进

`Antigravity Studio Core` 是专为 AI 辅助编程生态设计的高性能桌面级智能调度网关、多账号管理与会话管理中枢。

> [!IMPORTANT]
> **技术栈演进说明**：
> 本项目已全面完成从 **Kotlin / Compose Multiplatform (CMP)** 到 **Go + React 19** 的架构迁移。
> 原 CMP 架构已归档，当前工程**完全基于 Go 栈**开发与维护，禁止引入 Kotlin / Gradle / CMP 相关代码或依赖。

---

## 2. 现行核心技术栈

| 模块分层 | 选型与框架 | 说明 |
| :--- | :--- | :--- |
| **后端运行时** | **Go (1.24+)** | 静态二进制、低内存开销（常驻 25~35MB）、高并发原生 I/O |
| **桌面运行时宿主** | **MyGo** | 原生 Webview 桌面宿主，支持 macOS 毛玻璃无缝标题栏、系统托盘、全局单例锁 |
| **前端框架** | **React 19 + TypeScript + Vite** | SPA 单页应用，Material Design 3 设计风格 |
| **样式与动效** | **Tailwind CSS v4 + GSAP / SVG** | 贝塞尔光缆与拓扑流光粒子、暗黑模式色彩令牌 |
| **前端状态管理** | **Zustand** | 11 大专职领域 Store（Account, Activity, Model, Overview, Theme 等） |
| **跨端通信 (IPC)** | **MyGo IPC Bridge** | 131 个强类型 RPC 方法 + 16 个全双工事件广播通道 |
| **网络与反向代理** | **`net/http` + `httputil`** | 本地透明代理（默认 8321）、零拷贝 SSE 流式直通、三态断路器与智能换号 |
| **数据持久化** | **`modernc.org/sqlite` + JSON** | **纯 Go 实现免 CGO**（SQLite WAL 模式存储调用日志，JSON 原子写入配置） |

---

## 3. 核心目录结构

```text
├── main.go               # 应用程序主入口，桌面宿主生命周期管理
├── mygo.config.ts        # MyGo 桌面运行时配置
├── Taskfile.yml          # 构建、打包与开发任务编排
├── go.mod / go.sum       # Go 依赖清单
├── pkg/                  # Go 后端业务核心
│   ├── proxy/            # 本地反向代理引擎、SSE 解析与环回控制
│   ├── pool/             # 多账号池调度、故障转移、粘性会话与配额快照
│   ├── host/             # IDE 宿主探测（VS Code、Cursor、Windsurf、AGY 等）与无感接管
│   ├── service/          # 跨端 IPC RPC 业务服务与事件广播派发
│   ├── store/            # 纯 Go SQLite 持久化与 JSON 原子写入
│   └── auth/             # OAuth 本地回调与令牌自动续签
├── frontend/             # React 19 前端工程
│   ├── src/              # 前端源码（components, stores, screens, mygo 接口）
│   └── package.json      # 前端依赖配置
└── docs/                 # 架构全景文档与设计规范
```

---

## 4. 关键开发规范

1. **纯 Go 与免 CGO**：持久化必须使用 `modernc.org/sqlite`，避免引入任何需要 C 编译器依赖的模块，保障跨平台极简交叉编译。
2. **零拷贝与流式直通**：代理流式响应严禁在内存中无界缓冲，保持 SSE 零拷贝直通解析与低延迟。
3. **数据原子性**：配置文件写入必须遵循 `WriteFileAtomically` 临时文件替换机制，严防异常断电导致配置损坏。
4. **极简实干（YAGNI）**：能一行解决绝不写五十行；优先复用标准库与现有包，拒绝过度抽象。
