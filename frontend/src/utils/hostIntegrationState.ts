/**
 * 解析 host_status_changed 事件携带的接管状态。
 *
 * 该事件既用于广播真实接管状态变化，也用于提示后台版本检查等展示信息更新，
 * 后者不带 integration_state。返回 null 表示事件未携带状态，调用方必须回源探测，
 * 不能臆断为已切回直连，否则会把已开启的代理开关误置为关闭。
 */
export function resolveHostIntegrationState(
  event: { integration_state?: unknown } | null | undefined
): string | null {
  const raw = event?.integration_state;
  return typeof raw === 'string' && raw !== '' ? raw : null;
}
