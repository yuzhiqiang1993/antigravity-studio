# Security Policy / 安全策略

## 报告安全漏洞 / Reporting a Vulnerability

如果您发现了安全漏洞（例如本地网关鉴权绕过、代理越权、凭据泄露、更新验签缺陷或宿主接管风险），**请不要直接在公开 Issue 中披露可利用细节**。

请优先通过以下渠道私下报告：
- 使用 GitHub 仓库的 **Security Advisories**（「Security」→「Advisories」→「Report a vulnerability」）。

报告时请尽可能提供：
- 受影响的版本号与操作系统平台；
- 漏洞成因说明与最小复现步骤；
- 脱敏后的日志片段（请务必移除所有 OAuth Token、API Key、个人邮箱或私钥）。

If you discover a security vulnerability, please **do not** disclose exploitable details in a public GitHub Issue. Please report it privately via **GitHub Security Advisories** ("Security" → "Advisories" → "Report a vulnerability") with version, OS, minimal reproduction steps, and sanitized logs.

---

## 安全模型说明 / Security Architecture Overview

- **纯本地运行**：Antigravity Studio 是运行在您本机的桌面网关，不含云端中转服务器或隐藏遥测；账号凭据与会话记录仅保存在您本地的数据目录中。
- **环回隔离与防自环**：默认仅监听 `127.0.0.1:8321`，执行 Host / Origin 校验与代理防自环检查。
- **更新包强制验签**：应用内更新机制通过内嵌 Ed25519 公钥对发布清单（`.manifest.json` + `.manifest.json.sig`）与 SHA-256 摘要执行强制验证，校验失败或网络异常时绝不自动降级为跳过验签。
- **透明构建**：自开源版本起，官方发布构建流程全程公开在 `.github/workflows/release.yml` 中，不执行代码混淆，便于社区审计与复现。
