/**
 * 账号与 Refresh Token 输入解析引擎
 * （1:1 对齐 CMP `domain/model/account/RefreshTokenParser.kt`）
 *
 * 支持单 Token、多行 Token、标准备份 JSON、Studio accounts.v1.json 以及多格式混合输入。
 */

export interface RefreshTokenEntry {
  token: string;
  email?: string | null;
  name?: string | null;
  customNote?: string | null;
}

const TOKEN_REGEX = /1\/\/[a-zA-Z0-9_-]+/;
const TOKEN_REGEX_GLOBAL = /1\/\/[a-zA-Z0-9_-]+/g;
const EMAIL_REGEX = /^[a-zA-Z0-9_.+-]+@[a-zA-Z0-9-]+\.[a-zA-Z0-9-.]+$/;

const SEPARATORS = ['----', '---', '::', ':', ',', '\t', ' '];

function extractEntryFromObject(input: unknown): RefreshTokenEntry | null {
  if (input == null || typeof input !== 'object' || Array.isArray(input)) return null;
  const obj = input as Record<string, unknown>;
  const tokensObj =
    obj.tokens && typeof obj.tokens === 'object'
      ? (obj.tokens as Record<string, unknown>)
      : undefined;
  const profileObj =
    obj.profile && typeof obj.profile === 'object'
      ? (obj.profile as Record<string, unknown>)
      : undefined;

  const asString = (v: unknown): string | null =>
    typeof v === 'string' && v.trim() !== '' ? v.trim() : null;

  const token =
    asString(obj.refresh_token) ??
    asString(obj.refreshToken) ??
    asString(obj.token) ??
    asString(tokensObj?.refresh_token) ??
    asString(tokensObj?.refreshToken);

  if (!token) return null;

  const rawEmail =
    asString(obj.email) ??
    asString(obj.user_email) ??
    asString(obj.antigravity_cockpit_active_email) ??
    asString(profileObj?.email);
  const normalizedEmail = rawEmail && EMAIL_REGEX.test(rawEmail) ? rawEmail : null;

  return {
    token,
    email: normalizedEmail,
    name: asString(obj.name) ?? asString(profileObj?.name),
    customNote: asString(obj.custom_note) ?? asString(obj.customNote) ?? asString(obj.note),
  };
}

function tryParseJson(input: string): RefreshTokenEntry[] {
  try {
    const parsed = JSON.parse(input) as unknown;
    if (Array.isArray(parsed)) {
      return parsed
        .map(extractEntryFromObject)
        .filter((e): e is RefreshTokenEntry => e != null);
    }
    if (parsed != null && typeof parsed === 'object') {
      const obj = parsed as Record<string, unknown>;
      const accountsArray = Array.isArray(obj.accounts)
        ? obj.accounts
        : Array.isArray(obj.trackedAccounts)
          ? obj.trackedAccounts
          : null;
      if (accountsArray) {
        return accountsArray
          .map(extractEntryFromObject)
          .filter((e): e is RefreshTokenEntry => e != null);
      }
      const single = extractEntryFromObject(parsed);
      return single ? [single] : [];
    }
    return [];
  } catch {
    return [];
  }
}

function parseLines(input: string): RefreshTokenEntry[] {
  const results: RefreshTokenEntry[] = [];
  for (const rawLine of input.split(/\r?\n/)) {
    const line = rawLine.trim().replace(/^[-*]/, '').trim();
    if (line === '' || line.startsWith('#') || line.startsWith('//')) continue;

    let matched = false;
    for (const sep of SEPARATORS) {
      if (!line.includes(sep)) continue;
      const parts = line.split(sep);
      if (parts.length < 2) continue;
      const first = parts[0].trim().replace(/^["']|["']$/g, '');
      const second = parts[1].trim().replace(/^["']|["']$/g, '');

      if (EMAIL_REGEX.test(first) && TOKEN_REGEX.test(second)) {
        const tokenMatch = second.match(TOKEN_REGEX);
        results.push({ token: tokenMatch ? tokenMatch[0] : second, email: first });
        matched = true;
        break;
      }
      if (TOKEN_REGEX.test(first) && EMAIL_REGEX.test(second)) {
        const tokenMatch = first.match(TOKEN_REGEX);
        results.push({ token: tokenMatch ? tokenMatch[0] : first, email: second });
        matched = true;
        break;
      }
    }

    if (!matched) {
      const tokenMatch = line.match(TOKEN_REGEX);
      if (tokenMatch) results.push({ token: tokenMatch[0] });
    }
  }
  return results;
}

/** 解析输入文本，返回去重后的凭据条目列表 */
export function parseRefreshTokens(input: string): RefreshTokenEntry[] {
  const trimmed = (input || '').trim();
  if (trimmed === '') return [];

  const jsonEntries = tryParseJson(trimmed);
  if (jsonEntries.length > 0) {
    return dedupeByToken(jsonEntries);
  }

  const lineEntries = parseLines(trimmed);
  if (lineEntries.length > 0) {
    return dedupeByToken(lineEntries);
  }

  const matches = trimmed.match(TOKEN_REGEX_GLOBAL) || [];
  return dedupeByToken(matches.map((token) => ({ token })));
}

function dedupeByToken(entries: RefreshTokenEntry[]): RefreshTokenEntry[] {
  const seen = new Set<string>();
  const out: RefreshTokenEntry[] = [];
  for (const entry of entries) {
    if (seen.has(entry.token)) continue;
    seen.add(entry.token);
    out.push(entry);
  }
  return out;
}
