export interface ActivityFilterState {
  clients: string[];
  endpoints: string[];
  routes: string[];
  statuses: string[];
  compressionStates: string[];
  models: string[];
  sessions: string[];
  onlyAiChat: boolean;
}

export const EMPTY_FILTER: ActivityFilterState = {
  clients: [],
  endpoints: [],
  routes: [],
  statuses: [],
  compressionStates: [],
  models: [],
  sessions: [],
  onlyAiChat: false,
};

export function isFilterActive(f: ActivityFilterState): boolean {
  return (
    (f.clients?.length ?? 0) > 0 ||
    (f.endpoints?.length ?? 0) > 0 ||
    (f.routes?.length ?? 0) > 0 ||
    (f.statuses?.length ?? 0) > 0 ||
    (f.compressionStates?.length ?? 0) > 0 ||
    (f.models?.length ?? 0) > 0 ||
    (f.sessions?.length ?? 0) > 0 ||
    Boolean(f.onlyAiChat)
  );
}
