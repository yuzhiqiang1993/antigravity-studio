import defaults from '../studioDefaults.json' with { type: 'json' };
/**
 * 网关端口口径（前端唯一权威来源）。
 *
 * 默认值由 Go 的公开模型常量生成。
 * 自定义端口由后端实际监听值或配置值覆盖。
 */
export const GATEWAY_HOST = defaults.LoopbackIPv4;
export const DEFAULT_GATEWAY_PORT = defaults.GatewayPort;
export const MIN_GATEWAY_PORT = defaults.MinGatewayPort;
export const MAX_TCP_PORT = defaults.MaxTCPPort;

export function isValidTcpPort(port: number): boolean {
  return Number.isInteger(port) && port >= 1 && port <= MAX_TCP_PORT;
}

/** 与后端 model.ValidGoProxyPort 保持一致。 */
export function isValidGatewayPort(port?: number | null): port is number {
  return typeof port === 'number' && isValidTcpPort(port) && port >= MIN_GATEWAY_PORT;
}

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
  if (isValidGatewayPort(actualPort)) {
    return actualPort;
  }
  if (isValidGatewayPort(configuredPort)) {
    return configuredPort;
  }
  return DEFAULT_GATEWAY_PORT;
}

/** 构造本地回环网关 Origin（唯一格式化入口）。 */
export function formatGatewayOrigin(port: number = DEFAULT_GATEWAY_PORT): string {
  return `http://${GATEWAY_HOST}:${isValidGatewayPort(port) ? port : DEFAULT_GATEWAY_PORT}`;
}
