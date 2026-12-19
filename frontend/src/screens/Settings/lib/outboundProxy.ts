import { validateProxyAddress } from '../../../domain/network/proxyAddress.ts';
import type { OutboundProxyConfig } from '../../../types/ipc';

/** 出站代理连接方式。 */
export type OutboundProxyMode = 'auto' | 'direct' | 'system' | 'manual';

/** 出站代理协议。 */
export type OutboundProxyProtocol = 'http' | 'socks5';

/** 出站代理配置。 */
export interface OutboundProxyDraft {
  mode: OutboundProxyMode;
  protocol: OutboundProxyProtocol;
  host: string;
  port: number;
  fallbackToDirect: boolean;
  /** 代理基础认证（可选），与后端 `outbound_proxy.auth` 一一对应。 */
  username?: string;
  password?: string;
}

export function readOutboundProxy(raw?: OutboundProxyConfig): OutboundProxyDraft {
  return {
    mode: (raw?.mode ?? 'auto') as OutboundProxyMode,
    protocol: (raw?.protocol ?? 'http') as OutboundProxyProtocol,
    host: String(raw?.host ?? ''),
    port: Number(raw?.port ?? 0),
    fallbackToDirect: raw?.fallback_to_direct !== false,
    username: raw?.auth?.username ?? '',
    password: raw?.auth?.password ?? '',
  };
}

/** 路由检查不需要代理凭据。 */
export function outboundProxyRoute(draft: OutboundProxyDraft): OutboundProxyConfig {
  return {
    mode: draft.mode,
    protocol: draft.protocol,
    host: draft.host,
    port: draft.port,
    fallback_to_direct: draft.fallbackToDirect,
  };
}

/** 保存与连通性测试使用同一份配置。仅在填写用户名时携带认证信息。 */
export function outboundProxyConfig(draft: OutboundProxyDraft): OutboundProxyConfig {
  const config = outboundProxyRoute(draft);
  const username = draft.username?.trim();
  if (username) config.auth = { username, password: draft.password ?? '' };
  return config;
}

export function validateManualProxy({ mode, host, port }: OutboundProxyDraft) {
  if (mode !== 'manual') return { hostError: false, portError: false, invalid: false };
  const { isHostEmpty, isHostFormatInvalid, isPortValid } = validateProxyAddress(host, port);
  const hostError = isHostEmpty || isHostFormatInvalid;
  const portError = !isPortValid;
  return { hostError, portError, invalid: hostError || portError };
}
