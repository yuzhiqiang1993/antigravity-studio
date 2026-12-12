import type { HostDetailedStatus } from '../../types';
import { normalizeHostKey, type HostKey, type TopologySession } from './types';

export const SORTED_HOST_KEYS: HostKey[] = ['app', 'extension', 'ide', 'cli'];

export function indexHostsByKey(hosts: HostDetailedStatus[]) {
  const hostMap: Partial<Record<HostKey, HostDetailedStatus>> = {};
  for (const host of hosts ?? []) {
    const key = normalizeHostKey(host.type);
    if (key) hostMap[key] = host;
  }
  return hostMap;
}

function isManagedTopologyHost(host?: HostDetailedStatus) {
  return host?.integration_state === 'MANAGED' && host.configuration_state !== 'NEEDS_UPDATE';
}

/** Idle managed hosts get a passive cable; any host with traffic gets a cable regardless of configuration. */
export function resolveHostTraffic(hosts: HostDetailedStatus[], sessions: TopologySession[]) {
  const hostMap = indexHostsByKey(hosts);
  const activeRequestsByHost: Record<HostKey, string[]> = { app: [], extension: [], ide: [], cli: [] };
  for (const session of sessions) {
    if (session.sourceHost) activeRequestsByHost[session.sourceHost].push(session.requestId);
  }
  const activeHostKeys = SORTED_HOST_KEYS.filter((key) =>
    isManagedTopologyHost(hostMap[key]) || activeRequestsByHost[key].length > 0
  );
  const idleKeys = SORTED_HOST_KEYS.filter((key) => !activeHostKeys.includes(key));
  const hostIndexMap = new Map<string, number>(activeHostKeys.map((key, index) => [key, index]));
  const activeHostIndices = new Set(activeHostKeys.flatMap((key, index) => activeRequestsByHost[key].length ? [index] : []));
  return { hostMap, activeHostKeys, idleKeys, activeHostIndices, hostIndexMap, activeRequestsByHost };
}

export type HostTraffic = ReturnType<typeof resolveHostTraffic>;
