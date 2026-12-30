#!/usr/bin/env node
/**
 * Fetches issues, merged PRs, and issue comments from GitHub, ranks community
 * contributors by combined volume and technical depth, and updates the
 * AUTO:CONTRIBUTORS blocks across the root README and all 9 localized READMEs.
 *
 * Usage:
 *   node scripts/sync-contributors.mjs            # update all 10 READMEs
 *   node scripts/sync-contributors.mjs --dry-run  # preview ranking without writing
 *   node scripts/sync-contributors.mjs --check    # exit 1 if any README is out of sync
 */

import { execFileSync } from 'node:child_process';
import { readFileSync, writeFileSync } from 'node:fs';
import { resolve } from 'node:path';

const OWNER = 'yuzhiqiang1993';
const REPO = 'antigravity-studio';
const COLUMNS = 6;
const START_MARKER = '<!-- AUTO:CONTRIBUTORS:START -->';
const END_MARKER = '<!-- AUTO:CONTRIBUTORS:END -->';

const IGNORED_LOGINS = new Set([OWNER.toLowerCase(), 'ghost']);
const IGNORED_LABELS = new Set(['spam', 'invalid', 'duplicate', 'wontfix']);
// Legacy private-repo squash PRs (#1-#3) whose commit dates postdate public issues #1-#3.
const LEGACY_COMMIT_SHAS = new Set([
  '8fbfcfc4b',
  '9b7253261',
  '1384dc666',
]);

const README_TARGETS = [
  { path: 'README.md', locale: 'en' },
  { path: 'readme/README.zh-CN.md', locale: 'zh-CN' },
  { path: 'readme/README.zh-TW.md', locale: 'zh-TW' },
  { path: 'readme/README.ja.md', locale: 'ja' },
  { path: 'readme/README.ko.md', locale: 'ko' },
  { path: 'readme/README.es.md', locale: 'es' },
  { path: 'readme/README.pt-BR.md', locale: 'pt-BR' },
  { path: 'readme/README.id.md', locale: 'id' },
  { path: 'readme/README.vi.md', locale: 'vi' },
  { path: 'readme/README.ru.md', locale: 'ru' },
];

const TEMPLATE_NOISE_RE = new RegExp(
  [
    '###\\s*(?:Studio 版本|操作系统与架构|使用的客户端与版本|问题描述|复现步骤|预期行为|实际行为',
    '|使用场景与遇到的问题|希望的行为|尝试过的现有功能或替代方式（选填）|相关环境或补充材料（选填）',
    '|提交前确认|补充说明|功能描述|提出背景\\s*/\\s*动机|建议落地形式[^\\n]*)',
    '|_No response_|\\[[ xX✓]\\]\\s*我已检查[^\\n]*',
  ].join(''),
  'gm',
);

const CODE_REF_RE =
  /(?:\b(?:pkg|internal|cmd|scripts|frontend)\/[\w./-]+|\b[\w-]+\.(?:go|ts|tsx|js|mjs|ps1|cmd|sql|db|json)\b|`[A-Za-z_][A-Za-z0-9_.*:/-]{3,}`)/g;

const DIAG_RE =
  /(?:根因|源码|堆栈|排查|复现步骤|建议修复|修复建议|源码级|定位|触发条件|实测|采样|性能分析|诊断|root cause|repro|stack trace|diagnostic|workaround|benchmark|profiling|analysis)/gi;

const PROMO_TITLE_RE = /\b(?:listed on|awesome\s+\w+)\b/i;
const IMAGE_RE = /!\[[^\]]*\]\([^)]+\)|<img\b[^>]+>/i;
const STRUCTURED_LINE_RE = /(?:^|\n)(?:##+\s+|\d+\.\s+|[-*]\s+)/g;

function resolveToken() {
  const fromEnv = (process.env.GITHUB_TOKEN || process.env.GH_TOKEN || '').trim();
  if (fromEnv) return fromEnv;
  try {
    return execFileSync('gh', ['auth', 'token'], {
      encoding: 'utf8',
      stdio: ['ignore', 'pipe', 'ignore'],
    }).trim();
  } catch {
    return '';
  }
}

async function fetchPaginated(endpoint, token) {
  const items = [];
  let url = `https://api.github.com/repos/${OWNER}/${REPO}/${endpoint}`;
  const headers = {
    Accept: 'application/vnd.github+json',
    'User-Agent': `${REPO}-contributors-sync`,
    'X-GitHub-Api-Version': '2022-11-28',
  };
  if (token) headers.Authorization = `Bearer ${token}`;

  while (url) {
    const res = await fetch(url, { headers });
    if (!res.ok) {
      const detail = (await res.text()).slice(0, 300);
      throw new Error(`GitHub API ${res.status} for ${url}: ${detail}`);
    }
    const page = await res.json();
    if (!Array.isArray(page)) {
      throw new Error(`Unexpected GitHub API payload for ${url}`);
    }
    items.push(...page);
    const link = res.headers.get('link') || '';
    const nextMatch = link.match(/<([^>]+)>;\s*rel="next"/);
    url = nextMatch ? nextMatch[1] : '';
  }
  return items;
}

function loadLandedIssueRefs(rootDir) {
  const commitDatesByIssue = new Map();
  const rawLog = execFileSync(
    'git',
    ['log', '--format=%h%x1f%aI%x1f%s%n%b%x1e'],
    { cwd: rootDir, encoding: 'utf8', maxBuffer: 64 * 1024 * 1024 },
  );

  for (const record of rawLog.split('\x1e')) {
    const trimmed = record.trim();
    if (!trimmed) continue;
    const [shortSha, authorDate, message = ''] = trimmed.split('\x1f');
    if (!shortSha || LEGACY_COMMIT_SHAS.has(shortSha)) continue;
    const refRe = /(?:\(|(?:fix(?:es|ed)?|clos(?:es|ed)?|resolv(?:es|ed)?)\s+)#(\d+)\b/gi;
    for (const match of message.matchAll(refRe)) {
      const num = Number(match[1]);
      if (!commitDatesByIssue.has(num)) commitDatesByIssue.set(num, []);
      commitDatesByIssue.get(num).push(authorDate);
    }
  }

  const changelogRefs = new Set();
  try {
    const changelog = readFileSync(resolve(rootDir, 'CHANGELOG.md'), 'utf8');
    for (const match of changelog.matchAll(/\(#(\d+)\b/g)) {
      changelogRefs.add(Number(match[1]));
    }
  } catch {
    // CHANGELOG.md is optional.
  }

  return { commitDatesByIssue, changelogRefs };
}

function isIgnoredUser(user) {
  if (!user || !user.login) return true;
  if (user.type === 'Bot') return true;
  const lower = user.login.toLowerCase();
  return IGNORED_LOGINS.has(lower) || lower.endsWith('[bot]');
}

function isValidIssue(issue) {
  if (issue.state === 'closed' && issue.state_reason === 'not_planned') {
    return false;
  }
  const labels = (issue.labels || []).map((l) =>
    (typeof l === 'string' ? l : l.name || '').toLowerCase(),
  );
  return !labels.some((name) => IGNORED_LABELS.has(name));
}

function cleanBodyText(body, isPromo) {
  const source = isPromo ? body.split('\n---\n')[0] : body;
  return source
    .replace(/```markdown[\s\S]*?```/gi, '')
    .replace(/!\[[^\]]*\]\([^)]+\)|<img\b[^>]+>/gi, '')
    .replace(/https?:\/\/\S+/g, '')
    .replace(/Headers:\s*\{[^\n]{100,}\}/g, '')
    .replace(TEMPLATE_NOISE_RE, '')
    .replace(/\s+/g, ' ')
    .trim();
}

function scoreIssue(issue, authorFollowups, landedRefs) {
  const title = issue.title || '';
  const body = issue.body || '';
  const isPromo = PROMO_TITLE_RE.test(title);
  if (isPromo) return 8;

  const netLen = cleanBodyText(body, false).length;
  const lenPts = netLen >= 50 ? Math.min(10, netLen / 160) : netLen / 100;

  const nonMdCodeBlocks =
    body.match(/```(?!markdown\b)[^\n]*\n[\s\S]*?```/gi) || [];
  const codeHits = new Set(body.match(CODE_REF_RE) || []).size;
  const diagHits = new Set(
    `${title} ${cleanBodyText(body, false)}`.match(DIAG_RE) || [],
  ).size;
  const hasStructure = (body.match(STRUCTURED_LINE_RE) || []).length >= 4;
  const hasImage = IMAGE_RE.test(body);

  const techPts = Math.min(
    14,
    Math.min(8, codeHits * 1.5) +
      (nonMdCodeBlocks.length > 0 ? 2.5 : 0) +
      Math.min(3, diagHits * 1.0) +
      (hasStructure ? 1.5 : 0) +
      (hasImage ? 1.5 : 0),
  );

  const commitDates = landedRefs.commitDatesByIssue.get(issue.number) || [];
  const landed =
    commitDates.some((d) => d >= issue.created_at) ||
    landedRefs.changelogRefs.has(issue.number);
  const labelNames = (issue.labels || []).map((l) =>
    (typeof l === 'string' ? l : l.name || '').toLowerCase(),
  );
  const hasTriageLabel = labelNames.some(
    (name) => name === 'bug' || name === 'enhancement' || name.startsWith('area:'),
  );
  const impactPts = landed ? 6 : hasTriageLabel ? 3 : 0;

  const followupPts = Math.min(3, authorFollowups * 1.0);
  return Number((10 + lenPts + techPts + impactPts + followupPts).toFixed(2));
}

function buildContributors(rawItems, rawComments, landedRefs) {
  const ownCommentsByIssue = new Map();
  const helperCommentsByLogin = new Map();
  const issueOwnerByNumber = new Map();

  for (const item of rawItems) {
    if (item.user?.login) {
      issueOwnerByNumber.set(item.number, item.user.login.toLowerCase());
    }
  }

  for (const comment of rawComments) {
    if (isIgnoredUser(comment.user)) continue;
    const match = (comment.issue_url || '').match(/\/(\d+)$/);
    if (!match) continue;
    const issueNum = Number(match[1]);
    const loginLower = comment.user.login.toLowerCase();
    const issueOwner = issueOwnerByNumber.get(issueNum);

    if (issueOwner === loginLower) {
      const key = `${issueNum}:${loginLower}`;
      ownCommentsByIssue.set(key, (ownCommentsByIssue.get(key) || 0) + 1);
    } else if (cleanBodyText(comment.body || '', false).length >= 40) {
      if (!helperCommentsByLogin.has(loginLower)) {
        helperCommentsByLogin.set(loginLower, {
          login: comment.user.login,
          count: 0,
          firstAt: comment.created_at,
        });
      }
      const rec = helperCommentsByLogin.get(loginLower);
      rec.count += 1;
      if (comment.created_at < rec.firstAt) rec.firstAt = comment.created_at;
    }
  }

  const contributors = new Map();
  const ensure = (login, createdAt) => {
    const key = login.toLowerCase();
    if (!contributors.has(key)) {
      contributors.set(key, {
        login,
        issues: [],
        prs: [],
        helperComments: 0,
        score: 0,
        firstAt: createdAt,
      });
    }
    const entry = contributors.get(key);
    entry.login = login;
    if (createdAt < entry.firstAt) entry.firstAt = createdAt;
    return entry;
  };

  for (const item of rawItems) {
    if (isIgnoredUser(item.user)) continue;
    if (item.pull_request) {
      if (!item.pull_request.merged_at) continue;
      const entry = ensure(item.user.login, item.created_at);
      entry.prs.push(item.number);
      entry.score += 35;
      continue;
    }
    if (!isValidIssue(item)) continue;
    const entry = ensure(item.user.login, item.created_at);
    const followups =
      ownCommentsByIssue.get(`${item.number}:${item.user.login.toLowerCase()}`) || 0;
    entry.issues.push(item.number);
    entry.score += scoreIssue(item, followups, landedRefs);
  }

  for (const [key, helper] of helperCommentsByLogin.entries()) {
    const entry = contributors.get(key);
    if (!entry) continue;
    entry.helperComments = helper.count;
    entry.score += Math.min(12, helper.count * 3);
  }

  return Array.from(contributors.values())
    .map((c) => ({
      ...c,
      issues: [...c.issues].sort((a, b) => a - b),
      prs: [...c.prs].sort((a, b) => a - b),
      score: Number(c.score.toFixed(2)),
    }))
    .sort((a, b) => {
      if (b.score !== a.score) return b.score - a.score;
      if (b.prs.length !== a.prs.length) return b.prs.length - a.prs.length;
      if (b.issues.length !== a.issues.length) return b.issues.length - a.issues.length;
      if (a.firstAt !== b.firstAt) return a.firstAt.localeCompare(b.firstAt);
      return a.login.toLowerCase().localeCompare(b.login.toLowerCase());
    });
}

function escapeHtml(text) {
  return String(text)
    .replaceAll('&', '&amp;')
    .replaceAll('<', '&lt;')
    .replaceAll('>', '&gt;')
    .replaceAll('"', '&quot;');
}

function formatIssueLabel(count, singleNum, locale) {
  const suffix = singleNum != null ? ` (#${singleNum})` : '';
  switch (locale) {
    case 'zh-CN':
      return `${count} 个 Issue${suffix}`;
    case 'zh-TW':
      return `${count} 個 Issue${suffix}`;
    case 'ja':
      return `Issue ${count}件${suffix}`;
    case 'ko':
      return `이슈 ${count}건${suffix}`;
    case 'id':
    case 'vi':
      return `${count} issue${suffix}`;
    default:
      return `${count} ${count === 1 ? 'issue' : 'issues'}${suffix}`;
  }
}

function formatPrLabel(count, singleNum, locale) {
  const suffix = singleNum != null ? ` (#${singleNum})` : '';
  switch (locale) {
    case 'zh-CN':
      return `${count} 个 PR${suffix}`;
    case 'zh-TW':
      return `${count} 個 PR${suffix}`;
    case 'ja':
      return `PR ${count}件${suffix}`;
    case 'ko':
      return `PR ${count}건${suffix}`;
    case 'id':
    case 'vi':
      return `${count} PR${suffix}`;
    default:
      return `${count} ${count === 1 ? 'PR' : 'PRs'}${suffix}`;
  }
}

function renderContributionLinks(contributor, locale) {
  const base = `https://github.com/${OWNER}/${REPO}`;
  const encodedLogin = encodeURIComponent(contributor.login);
  const parts = [];

  if (contributor.prs.length > 0) {
    const singlePr = contributor.prs.length === 1 ? contributor.prs[0] : null;
    const prUrl =
      singlePr != null
        ? `${base}/pull/${singlePr}`
        : `${base}/pulls?q=is%3Apr+is%3Amerged+author%3A${encodedLogin}`;
    const label = formatPrLabel(
      contributor.prs.length,
      contributor.issues.length === 0 ? singlePr : null,
      locale,
    );
    parts.push(`<a href="${prUrl}">${escapeHtml(label)}</a>`);
  }

  if (contributor.issues.length > 0) {
    const singleIssue = contributor.issues.length === 1 ? contributor.issues[0] : null;
    const issueUrl =
      singleIssue != null
        ? `${base}/issues/${singleIssue}`
        : `${base}/issues?q=is%3Aissue+author%3A${encodedLogin}`;
    const label = formatIssueLabel(
      contributor.issues.length,
      contributor.prs.length === 0 ? singleIssue : null,
      locale,
    );
    parts.push(`<a href="${issueUrl}">${escapeHtml(label)}</a>`);
  }

  return parts.join(' · ');
}

function renderTable(contributors, locale) {
  const rows = [];
  for (let i = 0; i < contributors.length; i += COLUMNS) {
    const chunk = contributors.slice(i, i + COLUMNS);
    const cells = chunk.map((c) => {
      const login = escapeHtml(c.login);
      const profileUrl = `https://github.com/${encodeURIComponent(c.login)}`;
      const avatarUrl = `https://avatars.githubusercontent.com/${encodeURIComponent(c.login)}?s=128`;
      const meta = renderContributionLinks(c, locale);
      return (
        `    <td align="center" width="150">` +
        `<a href="${profileUrl}"><img src="${avatarUrl}" width="52" height="52" alt="@${login}"/><br/><sub><b>@${login}</b></sub></a>` +
        `<br/><sub>${meta}</sub></td>`
      );
    });
    rows.push(`  <tr>\n${cells.join('\n')}\n  </tr>`);
  }
  return `<table>\n${rows.join('\n')}\n</table>`;
}

function replaceBlock(content, renderedTable, filePath) {
  const startIdx = content.indexOf(START_MARKER);
  const endIdx = content.indexOf(END_MARKER);
  if (startIdx === -1 || endIdx === -1 || endIdx < startIdx) {
    throw new Error(`Missing ${START_MARKER} / ${END_MARKER} markers in ${filePath}`);
  }
  const before = content.slice(0, startIdx + START_MARKER.length);
  const after = content.slice(endIdx);
  return `${before}\n${renderedTable}\n${after}`;
}

async function main() {
  const args = new Set(process.argv.slice(2));
  const checkOnly = args.has('--check');
  const dryRun = args.has('--dry-run');
  const rootDir = resolve(process.cwd());

  const token = resolveToken();
  const [rawItems, rawComments] = await Promise.all([
    fetchPaginated('issues?state=all&per_page=100&sort=created&direction=asc', token),
    fetchPaginated('issues/comments?per_page=100', token),
  ]);
  const landedRefs = loadLandedIssueRefs(rootDir);
  const contributors = buildContributors(rawItems, rawComments, landedRefs);

  console.log(`Synced ${contributors.length} contributors from ${OWNER}/${REPO}:`);
  contributors.forEach((c, idx) => {
    const issueSummary =
      c.issues.length === 1 ? `1 issue (#${c.issues[0]})` : `${c.issues.length} issues`;
    const prSummary = c.prs.length > 0 ? `, ${c.prs.length} PRs` : '';
    console.log(
      `  ${String(idx + 1).padStart(2, ' ')}. @${c.login.padEnd(23, ' ')} score=${String(c.score).padStart(6, ' ')}  (${issueSummary}${prSummary})`,
    );
  });

  const changed = [];
  for (const target of README_TARGETS) {
    const absPath = resolve(rootDir, target.path);
    const current = readFileSync(absPath, 'utf8');
    const updated = replaceBlock(current, renderTable(contributors, target.locale), target.path);
    if (updated !== current) {
      changed.push(target.path);
      if (!checkOnly && !dryRun) {
        writeFileSync(absPath, updated, 'utf8');
      }
    }
  }

  if (checkOnly) {
    if (changed.length > 0) {
      console.error(`Contributors wall out of sync in: ${changed.join(', ')}`);
      process.exitCode = 1;
    } else {
      console.log('All 10 README files are up to date.');
    }
    return;
  }

  if (dryRun) {
    console.log(
      changed.length > 0
        ? `Dry run: would update ${changed.length} file(s): ${changed.join(', ')}`
        : 'Dry run: all 10 README files already up to date.',
    );
    return;
  }

  console.log(
    changed.length > 0
      ? `Updated ${changed.length} file(s): ${changed.join(', ')}`
      : 'All 10 README files already up to date.',
  );
}

main().catch((err) => {
  console.error(err instanceof Error ? err.message : String(err));
  process.exitCode = 1;
});
