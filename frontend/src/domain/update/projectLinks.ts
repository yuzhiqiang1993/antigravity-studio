export const DEFAULT_REPO_URL = 'https://github.com/yuzhiqiang1993/antigravity-studio';
export const RELEASES_PAGE_URL = DEFAULT_REPO_URL + '/releases';

export function projectGuideURL(repoURL: string, fallback?: string): string {
  const trimmed = repoURL.trim().replace(/\/+$/, '');
  const match = trimmed.match(/^https?:\/\/github\.com\/([^/]+)\/([^/]+)$/i);
  if (match) {
    return `https://${match[1].toLowerCase()}.github.io/${match[2]}/`;
  }
  return fallback ?? (trimmed ? `${trimmed}/blob/main/docs/README.md` : '');
}

export const DEFAULT_GUIDE_URL = projectGuideURL(DEFAULT_REPO_URL);
