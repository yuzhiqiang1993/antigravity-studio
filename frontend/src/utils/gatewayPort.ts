/**
 * 网关端口口径（前端唯一权威来源）。
 *
 * Go 版默认端口必须与后端 `model.DefaultGoProxyPort` 保持一致（8345）。
 * CMP 版使用 8321/8323，两版共享数据目录但端口不同；
 * 前端任何位置都不得再出现 8321/8323 的兜底值，否则会展示错误端点。
 */
export const DEFAULT_GATEWAY_PORT = 8345;

/**
 * 解析当前生效的网关端口。
 *
 * 优先级：后端真实监听端口 > 配置中的 go_proxy_port > 默认端口。
 * 传入 0 / undefined / null 表示「后端尚未就绪」，此时回落到配置或默认端口，
 * 避免 UI 出现 `127.0.0.1:0` 这类无效端点。
 */
export function resolveGatewayPort(
  actualPort?: number | null,
  configuredPort?: number | null
): number {
  if (typeof actualPort === 'number' && Number.isFinite(actualPort) && actualPort > 0) {
    return actualPort;
  }
  if (typeof configuredPort === 'number' && Number.isFinite(configuredPort) && configuredPort > 0) {
    return configuredPort;
  }
  return DEFAULT_GATEWAY_PORT;
}
