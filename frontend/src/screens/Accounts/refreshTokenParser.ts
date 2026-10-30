/**
 * 账号与 Refresh Token 输入解析引擎
 * （1:1 对齐 CMP `domain/model/account/RefreshTokenParser.kt`）
 *
 * 支持纯 Refresh Token、Studio 备份、CPA Antigravity 文件和 Sub2API OAuth 数据。
 * 已识别的 JSON 必须通过结构与平台检查，不回退到正则扫描。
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

function asRecord(value: unknown): Record<string, unknown> | null {
  return value != null && typeof value === 'object' && !Array.isArray(value)
    ? value as Record<string, unknown>
    : null;
}

function credentialString(...values: unknown[]): string | null {
  for (const value of values) {
    if (typeof value === 'string' && value.trim() !== '') return value.trim();
  }
  return null;
}

function extractEntryFromObject(input: unknown): RefreshTokenEntry | null {
  const obj = asRecord(input);
  if (!obj) return null;
  const tokens = asRecord(obj.tokens);
  const profile = asRecord(obj.profile);
  let token = credentialString(obj.refresh_token, obj.refreshToken, tokens?.refresh_token, tokens?.refreshToken);
  const alias = credentialString(obj.token);
  if (!token && alias && alias.match(TOKEN_REGEX)?.[0] === alias) token = alias;
  if (!token) return null;
  const email = credentialString(obj.email, obj.user_email, obj.antigravity_cockpit_active_email, profile?.email);
  return {
    token,
    email: email && EMAIL_REGEX.test(email) ? email : null,
    name: credentialString(obj.name, profile?.name),
    customNote: credentialString(obj.custom_note, obj.customNote, obj.note),
  };
}

function parseCredentialRecord(input: unknown): RefreshTokenEntry | null {
  const obj = asRecord(input);
  if (!obj) return null;
  if ('credentials' in obj || 'platform' in obj) {
    if (obj.platform !== 'antigravity' || obj.type !== 'oauth') {
      throw new Error('仅支持 Antigravity OAuth 账号，请仅选择 Antigravity OAuth 后重新导出');
    }
    const credentials = asRecord(obj.credentials);
    if (!credentials) throw new Error('Antigravity OAuth 账号的 credentials 必须为对象');
    const entry = extractEntryFromObject(credentials);
    if (!entry) throw new Error('Antigravity OAuth 账号缺少 Refresh Token，不能仅凭 Access Token 迁移');
    const email = credentialString(credentials.email);
    entry.email = email && EMAIL_REGEX.test(email) ? email : null;
    entry.name = null;
    entry.customNote = credentialString(obj.notes, obj.name);
    return entry;
  }
  if ('type' in obj && obj.type !== 'antigravity') {
    throw new Error('仅支持 Antigravity OAuth 账号，请仅选择 Antigravity OAuth 后重新导出');
  }
  const entry = extractEntryFromObject(obj);
  if (obj.type === 'antigravity' && !entry) throw new Error('CPA Antigravity 账号缺少 Refresh Token，不能仅凭 Access Token 迁移');
  return entry;
}

function validateCredentialContainer(obj: Record<string, unknown>): void {
  if ('platform' in obj && obj.platform !== 'antigravity') {
    throw new Error('仅支持 Antigravity OAuth 账号，请仅选择 Antigravity OAuth 后重新导出');
  }
  if ('type' in obj && obj.type !== '' && obj.type !== 'antigravity' && obj.type !== 'sub2api-data' && obj.type !== 'sub2api-bundle' && !(obj.type === 'oauth' && obj.platform === 'antigravity')) {
    throw new Error('仅支持 Antigravity OAuth 账号，请仅选择 Antigravity OAuth 后重新导出');
  }
}

function parseCredentialJson(input: unknown): RefreshTokenEntry[] {
  let raw = input;
  let obj = asRecord(raw);
  if (obj) {
    validateCredentialContainer(obj);
    const data = asRecord(obj.data);
    if (!('accounts' in obj) && data && 'accounts' in data) {
      validateCredentialContainer(data);
      obj = data;
    }
    if ('accounts' in obj) {
      if (!Array.isArray(obj.accounts)) throw new Error('JSON accounts 必须为数组');
      const sub2api = 'proxies' in obj || 'type' in obj ||
        obj.accounts.some((item) => { const record = asRecord(item); return record && ('credentials' in record || 'platform' in record); });
      if (sub2api) {
        if ('type' in obj && obj.type !== '' && obj.type !== 'sub2api-data' && obj.type !== 'sub2api-bundle') {
          throw new Error('不支持的 Sub2API 导出类型');
        }
        if ('version' in obj && obj.version !== 0 && obj.version !== 1) {
          throw new Error('不支持的 Sub2API 导出版本，仅支持版本 0 或 1');
        }
        if ('proxies' in obj && !Array.isArray(obj.proxies)) throw new Error('Sub2API proxies 必须为数组');
      }
      raw = obj.accounts;
    } else if ('trackedAccounts' in obj) {
      if (!Array.isArray(obj.trackedAccounts)) throw new Error('JSON trackedAccounts 必须为数组');
      raw = obj.trackedAccounts;
    } else {
      raw = [obj];
    }
  }
  return Array.isArray(raw)
    ? raw.map(parseCredentialRecord).filter((entry): entry is RefreshTokenEntry => entry != null)
    : [];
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

/** 解析输入文本；无法区分 Token 续行与备注时，返回错误而不是猜测凭据。 */
export function parseRefreshTokenInput(input: string): { entries: RefreshTokenEntry[]; error: string | null } {
  const trimmed = (input || '').trim();
  if (trimmed === '') return { entries: [], error: null };

  try {
    const jsonEntries = parseCredentialJson(JSON.parse(trimmed));
    if (jsonEntries.length === 0) return { entries: [], error: 'JSON 中未找到可导入的 Refresh Token' };
    return { entries: dedupeByToken(jsonEntries), error: null };
  } catch (error) {
    if (!(error instanceof SyntaxError)) {
      return { entries: [], error: error instanceof Error ? error.message : '凭据 JSON 格式不受支持' };
    }
    if (trimmed.startsWith('{') || trimmed.startsWith('[')) {
      return { entries: [], error: 'JSON 格式无效，请检查后重新导入' };
    }
  }

  const lines = trimmed.split('\n');
  for (let i = 0; i + 1 < lines.length; i++) {
    const line = lines[i].trim().replace(/^[-*]/, '').trim();
    if (line.startsWith('#') || line.startsWith('//') || !TOKEN_REGEX.test(line)) continue;
    if (/^[A-Za-z0-9_-]+$/.test(lines[i + 1].trim())) {
      return {
        entries: [],
        error: `第 ${i + 2} 行可能是 Token 续行或备注，无法安全识别。请将同一条 Token 放在一行；如果是备注，请在行首加 #`,
      };
    }
  }

  const lineEntries = parseLines(trimmed);
  if (lineEntries.length > 0) {
    return { entries: dedupeByToken(lineEntries), error: null };
  }

  const matches = trimmed.match(TOKEN_REGEX_GLOBAL) || [];
  return { entries: dedupeByToken(matches.map((token) => ({ token }))), error: null };
}

/** 多个 CPA 文件先逐个校验再合并，任一文件不受支持时不返回部分凭据。 */
export async function mergeCredentialFiles(files: ReadonlyArray<{ text: () => Promise<string> }>): Promise<string> {
  const entries: RefreshTokenEntry[] = [];
  for (const file of files) {
    const parsed = parseRefreshTokenInput(await file.text());
    if (parsed.error) throw new Error(parsed.error);
    if (parsed.entries.length === 0) throw new Error('凭据文件中未找到可导入的 Refresh Token');
    entries.push(...parsed.entries);
  }
  return JSON.stringify(dedupeByToken(entries).map((entry) => ({
    refresh_token: entry.token, email: entry.email, name: entry.name, custom_note: entry.customNote,
  })), null, 2);
}

/** 兼容只需要凭据列表的调用方；歧义输入不返回部分结果。 */
export function parseRefreshTokens(input: string): RefreshTokenEntry[] {
  return parseRefreshTokenInput(input).entries;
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
