import type { HostDetailedStatus } from '../../types';
import { normalizeHostKey, type HostKey, type TopologySession } from '../topology/types';

export const SORTED_HOST_KEYS: HostKey[] = ['app', 'extension', 'ide', 'cli'];

export function isManagedTopologyHost(host?: HostDetailedStatus) {
  return host?.integration_state === 'MANAGED' && host.configuration_state !== 'NEEDS_UPDATE';
}

/** Idle managed hosts get a passive cable; any host with traffic gets a cable regardless of configuration. */
export function resolveHostTraffic(hosts: HostDetailedStatus[], sessions: TopologySession[]) {
  const managed = new Set((hosts ?? []).filter(isManagedTopologyHost).map((host) => normalizeHostKey(host.type)));
  const activeRequestsByHost: Record<HostKey, string[]> = { app: [], extension: [], ide: [], cli: [] };
  for (const session of sessions) {
    if (session.sourceHost) activeRequestsByHost[session.sourceHost].push(session.requestId);
  }
  const activeSessionCounts: Record<HostKey, number> = {
    app: activeRequestsByHost.app.length,
    extension: activeRequestsByHost.extension.length,
    ide: activeRequestsByHost.ide.length,
    cli: activeRequestsByHost.cli.length,
  };
  const activeHostKeys = SORTED_HOST_KEYS.filter((key) => managed.has(key) || activeSessionCounts[key] > 0);
  const hostIndexMap = new Map<string, number>(activeHostKeys.map((key, index) => [key, index]));
  const activeHostIndices = new Set(activeHostKeys.flatMap((key, index) => activeSessionCounts[key] ? [index] : []));
  return { activeHostKeys, activeHostIndices, hostIndexMap, activeRequestsByHost, activeSessionCounts };
}

/** Installation records use backend host types, not session client display names. */
export function classifyHostChannels(hosts: HostDetailedStatus[], activeSessionCounts: Record<string, number>) {
  const hostMap: Partial<Record<HostKey, HostDetailedStatus>> = {};
  (hosts ?? []).forEach((h) => {
    const type = (h.type || '').toLowerCase();
    if (type === 'app' || type === 'standalone_app' || type.includes('app')) hostMap.app = h;
    else if (type === 'extension' || type === 'vscode' || type.includes('extension')) hostMap.extension = h;
    else if (type === 'cli') hostMap.cli = h;
    else if (type === 'ide') hostMap.ide = h;
  });
  const connectedKeys = SORTED_HOST_KEYS.filter((key) => isManagedTopologyHost(hostMap[key]) || activeSessionCounts[key] > 0);
  const idleKeys = SORTED_HOST_KEYS.filter((key) => !connectedKeys.includes(key));
  return { hostMap, connectedKeys, idleKeys };
}
