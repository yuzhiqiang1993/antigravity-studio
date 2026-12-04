// Package update 负责应用版本检查（Checker）、校验下载（Downloader）及跨平台本地安装（installer）。
//
// 版本检查读取静态 latest.json 并匹配当前平台资产；下载与安装流程结合内置 Ed25519 公钥，
// 优先验证 latest.json 内嵌的统一签名清单（manifest + signature），并向后兼容旧式每包侧车
// （.manifest.json + .manifest.json.sig），联合 SHA-256 摘要校验产物完整性。
//
// 边界约束：
//   - 发现新版本或仅有元数据匹配不代表安装包可信，下载落盘及安装执行前均须通过完整验签；
//   - 网络失败或校验异常不得自动降级为跳过签名验证。
package update
