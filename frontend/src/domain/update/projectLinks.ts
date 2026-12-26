import defaults from '../../studioDefaults.json' with { type: 'json' };
export const DEFAULT_REPO_URL = defaults.RepositoryURL;
export const RELEASES_PAGE_URL = DEFAULT_REPO_URL + '/releases';
export const DEFAULT_ISSUES_URL = DEFAULT_REPO_URL + '/issues';
export const DEFAULT_LICENSE_URL = DEFAULT_REPO_URL + '/blob/main/LICENSE';
export const THEMES_REPO_URL = defaults.ThemesRepositoryURL;
export const THEMES_SUBMIT_URL = THEMES_REPO_URL + '/blob/main/CONTRIBUTING.md';
export const CREATOR_GITHUB_HANDLE = defaults.GithubOwner;
export const CREATOR_GITHUB_URL = 'https://github.com/' + CREATOR_GITHUB_HANDLE;

export function projectGuideURL(repoURL: string, fallback?: string): string {
  const trimmed = repoURL.trim().replace(/\/+$/, '');
  const match = trimmed.match(/^https?:\/\/github\.com\/([^/]+)\/([^/]+)$/i);
  if (match) {
    return `https://${match[1].toLowerCase()}.github.io/${match[2]}/`;
  }
  return fallback ?? (trimmed ? `${trimmed}/blob/main/docs/README.md` : '');
}

export const DEFAULT_GUIDE_URL = projectGuideURL(DEFAULT_REPO_URL);
