<div align="center">

<img src="../img/icon.png" alt="Antigravity Studio" width="72">

# Antigravity Studio 使用指南

给 Antigravity 桌面端、IDE、CLI 和 VS Code 插件用的本地手册。账号、配置和日志都在你自己电脑上。

[返回 GitHub 仓库](https://github.com/yuzhiqiang1993/antigravity-studio) · [从第 1 章开始](01-getting-started.md)

</div>

---

## 先看你要解决什么

| 问题 | 章节 |
| :--- | :--- |
| 装不上，或者分不清端口和代理 | [第 1 章：安装与 3 分钟上手](01-getting-started.md) |
| 客户端接进去还是直连官方 | [第 2 章：中枢与四端接入](02-overview-and-hosts.md) |
| 输入框上面看额度、速度，或者优化一段提示词 | [第 3 章：客户端界面增强 (Composer HUD)](03-composer-hud.md) |
| 加账号、看额度、处理红色异常标签 | [第 4 章：多账号管理与额度诊断](04-accounts-and-quotas.md) |
| 额度用完自动换号，或者改客户端登录号 | [第 5 章：账号池自动调度与切号](05-account-pool-scheduling.md) |
| 接第三方、Vertex 或本地模型 | [第 6 章：模型管理与自带 Key (BYOK)](06-models-and-byok.md) |
| 子代理不要总用主力模型 | [第 7 章：子代理分角色路由](07-subagent-routing.md) |
| 会话太多，标题也看不懂 | [第 8 章：跨端会话整理与 AI 起名](08-sessions-and-ai-titles.md) |
| 看 Token、配单价、查失败请求 | [第 9 章：用量统计、自定义计费与日志排障](09-usage-and-activity-logs.md) |
| 改端口和代理，或者按报错查原因 | [第 10 章：系统设置、网络代理、托盘与排障](10-settings-tray-and-faq.md) |

---

## 目录

### 第一卷 · 安装和接入

1. **[第 1 章：安装与 3 分钟上手](01-getting-started.md)**
   四个系统的安装包、第一次被系统拦住怎么放行、覆盖安装前先退出。另外把本地端口和出站代理、账号池调度和手动切号、官方模型和 BYOK 分开。
2. **[第 2 章：中枢与四端接入](02-overview-and-hosts.md)**
   App、IDE、CLI、VS Code 怎么接入。重点是从 Studio 打开和自己从桌面打开的区别，以及 CLI 的 `agy-studio`。
3. **[第 3 章：客户端界面增强 (Composer HUD)](03-composer-hud.md)**
   输入框上方的账号、额度、速度和上下文。App、IDE、VS Code 的调试端口不一样，优化提示词会把当前输入框里的文字发出去。

### 第二卷 · 账号

4. **[第 4 章：多账号管理与额度诊断](04-accounts-and-quotas.md)**
   浏览器登录、回调贴回来、批量导入导出。Gemini 和 Claude 的 5 小时、周额度，六种异常标签，单号代理、唤醒、Claude 筛查和重置券。
5. **[第 5 章：账号池自动调度与切号](05-account-pool-scheduling.md)**
   故障转移、重置优先、粘性会话、负载均衡。阈值、429 冷却、按标签选号，以及手动切换登录账号时哪些客户端会重启。

### 第三卷 · 模型

6. **[第 6 章：模型管理与自带 Key (BYOK)](06-models-and-byok.md)**
   官方模型开关和压缩预备线。四种协议、预设、Vertex 服务账号、本地 Ollama / LM Studio / vLLM，以及超时和重试。
7. **[第 7 章：子代理分角色路由](07-subagent-routing.md)**
   精确 `typeName`、6 类角色、全局兜底，按这个顺序匹配。目标模型没了会退回下一级。

### 第四卷 · 会话和日志

8. **[第 8 章：跨端会话整理与 AI 起名](08-sessions-and-ai-titles.md)**
   四个端的会话放在一张表里。清理规则会跳过置顶和运行中的会话，浅交互还有额外保护。AI 起名只在你打开那个弹窗时发送这一条会话。
9. **[第 9 章：用量统计、自定义计费与日志排障](09-usage-and-activity-logs.md)**
   Token 怎么拆，未定价模型怎么配单价。日志里看选号过程、首字、卡顿和错误来源。

### 第五卷 · 设置

10. **[第 10 章：系统设置、网络代理、托盘与排障](10-settings-tray-and-faq.md)**
    改 8321 之后要重新接入客户端。出站代理四种模式，以及代理断了能不能直连。配置目录和日志库要分开备份。托盘轻量模式会关掉主窗口，网关继续跑。

---

[返回 GitHub 仓库](https://github.com/yuzhiqiang1993/antigravity-studio) · [从第 1 章开始](01-getting-started.md)
