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
| 模型和自带 Key（BYOK） | [第 6 章：模型管理与自带 Key (BYOK)](06-models-and-byok.md) |
| 子代理或安全审查不要总用主力模型 | [第 7 章：子代理与安全审查路由](07-subagent-routing.md) |
| 会话太多，标题也看不懂 | [第 8 章：跨端会话整理与 AI 起名](08-sessions-and-ai-titles.md) |
| 看 Token、配单价、查失败请求 | [第 9 章：用量统计、自定义计费与日志排障](09-usage-and-activity-logs.md) |
| 改端口和代理，或者按报错查原因 | [第 10 章：系统设置、网络代理、托盘与排障](10-settings-tray-and-faq.md) |
| 多台电脑同步账号池与 BYOK，或导出离线备份 | [第 11 章：多机备份与加密同步](11-backup-and-sync.md) |

---

## 目录

### 第一卷 · 安装和接入

1. **[第 1 章：安装与 3 分钟上手](01-getting-started.md)**
   macOS、Windows 和 Linux 的安装包选择、首次启动和覆盖安装注意事项。另外把本地端口和出站代理、账号池调度和手动切号、官方模型和 BYOK 分开。
2. **[第 2 章：中枢与四端接入](02-overview-and-hosts.md)**
   App、IDE、CLI、VS Code 怎么接入。重点是从 Studio 打开和自己从桌面打开的区别，以及启动代理透传、本地 Gemini API Key 冲突清除和 CLI 的 `agy-studio`。
3. **[第 3 章：客户端界面增强 (Composer HUD)](03-composer-hud.md)**
   输入框上方的账号、额度、速度和上下文。App、IDE、VS Code 的调试端口不一样，优化提示词会把当前输入框里的文字发出去。

### 第二卷 · 账号

4. **[第 4 章：多账号管理与额度诊断](04-accounts-and-quotas.md)**
   浏览器登录、回调贴回来、批量导入导出。Gemini 和 Claude 的 5 小时与周额度、Ultra 5x/20x 档位、卡片按项显示、六种异常标签、单号代理与出口地区、唤醒、ToS 可用性检测和重置券。
5. **[第 5 章：账号池自动调度与切号](05-account-pool-scheduling.md)**
   故障转移、重置优先、粘性会话、负载均衡。阈值、429 冷却、按标签选号，以及手动切换登录账号时哪些客户端会重启。

### 第三卷 · 模型

6. **[第 6 章：模型管理与自带 Key (BYOK)](06-models-and-byok.md)**
   官方模型开关、拥堵提示和压缩预备线。四种协议、预设、Vertex 服务账号、本地 Ollama / LM Studio / vLLM、卡片内 GPT Fast 开关与实测、两轮及流式工具调用探测，以及超时和重试。
7. **[第 7 章：子代理与安全审查路由](07-subagent-routing.md)**
   精确 `typeName`、6 类角色、全局兜底，按这个顺序匹配。同时覆盖 PolicyGuardian 工具安全审查的独立路由与官方回退兜底。

### 第四卷 · 会话和日志

8. **[第 8 章：跨端会话整理与 AI 起名](08-sessions-and-ai-titles.md)**
   四个端的会话放在一张表里。清理规则会跳过置顶和运行中的会话，浅交互还有额外保护。AI 起名只在你打开那个弹窗时发送这一条会话。
9. **[第 9 章：用量统计、自定义计费与日志排障](09-usage-and-activity-logs.md)**
   按模型、项目和会话看 Token 与费用，查看[周额度与 5 小时额度的折算方法](09-usage-and-activity-logs.md#套餐额度统计)，给未定价模型配单价。日志里看选号过程、图像生成规格、P50 与估算速率、流式卡顿和错误来源。

### 第五卷 · 设置和备份

10. **[第 10 章：系统设置、网络代理、托盘与排障](10-settings-tray-and-faq.md)**
    设置页 7 大分区（含「宿主增强」「实验开关」「AI 策略」）。改 8321 后要重新接入，侧栏常驻网络状态、可用节点筛选、出站代理与启动代理透传。配置目录和日志库分开备份，轻量模式关掉主窗口后网关继续跑。
11. **[第 11 章：多机备份与加密同步](11-backup-and-sync.md)**
    跨电脑同步 Google 账号池与 BYOK 路由策略，支持本地同步目录（iCloud / OneDrive / Syncthing）、GitHub / Gitee 私有仓库、S3 对象存储与 WebDAV，可选端到端加密，并支持 `.agysync` 离线归档与写前自动回滚。

---

[返回 GitHub 仓库](https://github.com/yuzhiqiang1993/antigravity-studio) · [从第 1 章开始](01-getting-started.md)
