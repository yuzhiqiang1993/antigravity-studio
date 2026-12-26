import { localizedField } from '../../i18n/language.ts';
import { BYTES_PER_KIB, BYTES_PER_MIB, formatBytes } from '../../utils/format.ts';
import type { UpdateCheckResult, UpdateDownloadState } from '../../types/ipc';

interface BilingualChangelog {
  zh: string;
  en: string;
  raw: string;
  hasBilingual: boolean;
}

interface UpdateAssetPresentation {
  name: string;
  format: string;
  canLaunch: boolean;
  matchesDownload: boolean;
}

type MarkdownBlock =
  | { type: 'heading'; level: number; text: string }
  | { type: 'list'; items: string[] }
  | { type: 'paragraph'; text: string };

type InlineSegment =
  | { type: 'text'; text: string }
  | { type: 'bold'; text: string }
  | { type: 'code'; text: string };

/**
 * 解析当前安装包文件名、格式及与本地已下载文件的匹配关系。
 * 保持后端判断的 `can_launch` 为唯一依据，不凭扩展名自行推断可安装性。
 */
export function getUpdateAssetPresentation(
  result: UpdateCheckResult,
  state: UpdateDownloadState,
): UpdateAssetPresentation {
  let name = result.asset_name || '';
  if (!name && result.download_url) {
    try {
      name = decodeURIComponent(new URL(result.download_url).pathname.split('/').pop() || '');
    } catch {
      /* ignore invalid URL */
    }
  }
  const format = name.endsWith('.tar.gz') ? 'tar.gz' : name.split('.').pop()?.toLowerCase() || '';
  return {
    name,
    format,
    canLaunch: Boolean(result.can_launch),
    matchesDownload: Boolean(name) && state.file_path?.split(/[\\/]/).pop() === name,
  };
}

export type UpdateEnforcementLevel = 'none' | 'recommended' | 'required';

/** 归一后端下发的已签名更新策略等级。 */
export function getUpdateEnforcement(result?: UpdateCheckResult | null): UpdateEnforcementLevel {
  if (!result?.has_update) return 'none';
  if (result.enforcement === 'required') return 'required';
  if (result.enforcement === 'recommended') return 'recommended';
  return 'none';
}

export function isRequiredUpdate(result?: UpdateCheckResult | null): boolean {
  return getUpdateEnforcement(result) === 'required';
}

export function isRecommendedUpdate(result?: UpdateCheckResult | null): boolean {
  return getUpdateEnforcement(result) === 'recommended';
}

/** 按界面语言优先返回签名清单携带的升级策略说明，另一语种兜底。 */
export function resolveUpdatePolicyNotice(
  result: UpdateCheckResult | null | undefined,
  language: string,
): string {
  if (!result) return '';
  const zh = (result.policy_notice || '').trim();
  const en = (result.policy_notice_en || '').trim();
  return localizedField(language, { zh, en });
}

function parseCoreSemver(version?: string | null): [number, number, number] | null {
  if (!version) return null;
  const cleaned = version.trim().replace(/^[vV]/, '').split(/[-+]/)[0] || '';
  const parts = cleaned.split('.');
  if (parts.length < 2) return null;
  const nums = parts.slice(0, 3).map((seg) => Number.parseInt(seg, 10));
  if (nums.some((n) => !Number.isFinite(n) || n < 0)) return null;
  return [nums[0] ?? 0, nums[1] ?? 0, nums[2] ?? 0];
}

/** 当前版本是否明显落后于最新版（跨主版本或落后至少 2 个次版本）。 */
export function isSignificantlyBehind(
  currentVersion?: string | null,
  latestVersion?: string | null,
): boolean {
  const cur = parseCoreSemver(currentVersion);
  const latest = parseCoreSemver(latestVersion);
  if (!cur || !latest) return false;
  if (latest[0] !== cur[0]) return latest[0] > cur[0];
  return latest[1] - cur[1] >= 2;
}

/** 状态与当前版本文件共同决定下载是否就绪。安装能力仍由后端给出。 */
export function updateAvailability(result: UpdateCheckResult, state: UpdateDownloadState) {
  const asset = getUpdateAssetPresentation(result, state);
  const completed = state.status === 'completed' && asset.matchesDownload;
  const canDownload = Boolean(result.has_update && result.download_url && asset.name);
  return {
    asset,
    downloading: state.status === 'downloading',
    failed: state.status === 'failed',
    completed,
    canDownload,
    canInstall: completed && canDownload && asset.canLaunch,
    canAutoInstall: completed && canDownload && Boolean(result.can_auto_install),
  };
}

/** 将包含中英文分节的发布日志拆分为双语内容。 */
export function parseBilingualChangelog(raw: string): BilingualChangelog {
  let zh = '';
  let en = '';
  let current: 'zh' | 'en' | null = null;
  for (const line of (raw || '').split(/\r?\n/)) {
    const trimmed = line.trim();
    if (trimmed.startsWith('###') && (trimmed.includes('中文') || trimmed.includes('🇨🇳'))) {
      current = 'zh';
      continue;
    }
    if (trimmed.startsWith('###') && (/english/i.test(trimmed) || trimmed.includes('🌐'))) {
      current = 'en';
      continue;
    }
    if (current === 'zh') zh += line + '\n';
    if (current === 'en') en += line + '\n';
  }
  return {
    zh: zh.trim(),
    en: en.trim(),
    raw: (raw || '').trim(),
    hasBilingual: Boolean(zh.trim() && en.trim()),
  };
}

/** 剥离行内 Markdown 语法。 */
function stripInlineMarkdown(text: string): string {
  return text
    .replace(/\[([^\]]+)\]\([^)]+\)/g, '$1')
    .replace(/`([^`]+)`/g, '$1')
    .replace(/\*\*([^*]+)\*\*/g, '$1')
    .replace(/__([^_]+)__/g, '$1')
    .replace(/\*([^*]+)\*/g, '$1')
    .replace(/^[-*•]\s+/, '')
    .replace(/^\d+\.\s+/, '')
    .replace(/^#+\s*/, '')
    .replace(/([\u4e00-\u9fff])\s+([\u4e00-\u9fff])/g, '$1$2')
    .replace(/([\u4e00-\u9fff])\s+([，。、；：！？）】》])/g, '$1$2')
    .replace(/\s+/g, ' ')
    .trim();
}

/**
 * 极轻量安全 Markdown 块级解析器（无外部依赖、不走 dangerouslySetInnerHTML）。
 * 支持标题（##/###/####）、无序/有序列表与普通段落。
 */
export function parseMarkdownBlocks(raw: string): MarkdownBlock[] {
  const lines = (raw || '').split(/\r?\n/);
  const blocks: MarkdownBlock[] = [];
  let listItems: string[] = [];

  const flushList = () => {
    if (listItems.length > 0) {
      blocks.push({ type: 'list', items: listItems });
      listItems = [];
    }
  };

  for (const rawLine of lines) {
    const line = rawLine.trim();
    if (!line || /^[-*_]{3,}$/.test(line)) {
      flushList();
      continue;
    }

    const headingMatch = line.match(/^(#{1,4})\s+(.+)$/);
    if (headingMatch) {
      flushList();
      blocks.push({
        type: 'heading',
        level: headingMatch[1].length,
        text: stripInlineMarkdown(headingMatch[2]),
      });
      continue;
    }

    const listMatch = line.match(/^(?:[-*•]|\d+\.)\s+(.+)$/);
    if (listMatch) {
      listItems.push(listMatch[1].trim());
      continue;
    }

    flushList();
    blocks.push({ type: 'paragraph', text: line });
  }

  flushList();
  return blocks;
}

/** 行内语法拆段：仅解析 `code` 与 **bold**，其余作为安全纯文本渲染。 */
export function parseInlineMarkdown(text: string): InlineSegment[] {
  const segments: InlineSegment[] = [];
  const tokenRe = /(`[^`]+`|\*\*[^*]+\*\*)/g;
  let lastIndex = 0;
  let match: RegExpExecArray | null;

  while ((match = tokenRe.exec(text)) !== null) {
    if (match.index > lastIndex) {
      segments.push({ type: 'text', text: text.slice(lastIndex, match.index) });
    }
    const token = match[0];
    if (token.startsWith('`') && token.endsWith('`')) {
      segments.push({ type: 'code', text: token.slice(1, -1) });
    } else if (token.startsWith('**') && token.endsWith('**')) {
      segments.push({ type: 'bold', text: token.slice(2, -2) });
    } else {
      segments.push({ type: 'text', text: token });
    }
    lastIndex = tokenRe.lastIndex;
  }

  if (lastIndex < text.length) {
    segments.push({ type: 'text', text: text.slice(lastIndex) });
  }
  return segments;
}

/** 将 RFC3339 / ISO 发布时间格式化为 YYYY-MM-DD；无效或为空时返回空串。 */
function formatUpdateDate(publishedAt?: string | null): string {
  if (!publishedAt) return '';
  const trimmed = publishedAt.trim();
  if (!trimmed) return '';
  const isoMatch = trimmed.match(/^(\d{4}-\d{2}-\d{2})/);
  if (isoMatch) return isoMatch[1];
  const parsed = new Date(trimmed);
  if (Number.isNaN(parsed.getTime())) return '';
  const y = parsed.getFullYear();
  const m = String(parsed.getMonth() + 1).padStart(2, '0');
  const d = String(parsed.getDate()).padStart(2, '0');
  return `${y}-${m}-${d}`;
}

/** 紧凑格式化已下载/总大小（同单位时省略前项单位，适配侧栏 180px 净宽零截断）。 */
export function formatCompactTransferPair(downloaded: number, total: number): string {
  const totalStr = formatBytes(total);
  const downloadedStr = formatBytes(downloaded);
  const [dlNum, dlUnit] = downloadedStr.split(' ');
  const [totNum, totUnit] = totalStr.split(' ');
  if (dlUnit && dlUnit === totUnit) {
    return `${dlNum}/${totNum} ${totUnit}`;
  }
  return `${downloadedStr}/${totalStr}`;
}

/** 格式化下载速率。 */
export function formatUpdateSpeed(value: number): string {
  if (!Number.isFinite(value) || value <= 0) return '0 KB/s';
  const mb = value / BYTES_PER_MIB;
  return mb >= 1 ? `${mb.toFixed(1)} MB/s` : `${Math.round(value / BYTES_PER_KIB)} KB/s`;
}

/** 动态拼接非空版本元信息（过滤空值，绝不出现孤立分隔符）。 */
export function buildUpdateMetaParts(options: {
  publishedAt?: string | null;
  assetSize?: number | null;
  signatureLabel?: string | null;
}): string[] {
  const parts: string[] = [];
  const dateStr = formatUpdateDate(options.publishedAt);
  if (dateStr) parts.push(dateStr);
  if (typeof options.assetSize === 'number' && Number.isFinite(options.assetSize) && options.assetSize > 0) {
    parts.push(formatBytes(options.assetSize));
  }
  if (options.signatureLabel) parts.push(options.signatureLabel);
  return parts;
}

/** 统计真实在途活跃会话数：严格排除已结束处于退场动画中的 `is_retiring` 条目。 */
export function countLiveInFlightSessions(
  sessions: ReadonlyArray<unknown> | null | undefined,
): number {
  if (!Array.isArray(sessions) || sessions.length === 0) return 0;
  let count = 0;
  for (const s of sessions) {
    if (s && typeof s === 'object' && !(s as { is_retiring?: boolean }).is_retiring) count++;
  }
  return count;
}

/** 判断下载是否正处于尚未收到首字节的连接与签名校验阶段。 */
export function isDownloadConnecting(state: UpdateDownloadState): boolean {
  if (state.status !== 'downloading') return false;
  return (
    (!Number.isFinite(state.bytes_downloaded) || state.bytes_downloaded <= 0) &&
    (!Number.isFinite(state.progress_ratio) || state.progress_ratio < 0)
  );
}

/** 判断下载进度是否存在有效的总大小与进度比例（防止后端返回 -1 或 0 导致负百分比）。 */
export function getDownloadProgressInfo(state: UpdateDownloadState): {
  hasTotal: boolean;
  percent: number | null;
  ratio: number | null;
} {
  const hasTotal =
    Number.isFinite(state.total_bytes) &&
    state.total_bytes > 0 &&
    Number.isFinite(state.progress_ratio) &&
    state.progress_ratio >= 0;
  if (!hasTotal) {
    return { hasTotal: false, percent: null, ratio: null };
  }
  const clamped = Math.max(0, Math.min(1, state.progress_ratio));
  return {
    hasTotal: true,
    percent: Math.round(clamped * 100),
    ratio: clamped,
  };
}
