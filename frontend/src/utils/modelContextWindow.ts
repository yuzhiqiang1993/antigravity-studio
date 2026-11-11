import type { AppConfig } from '../types';

/**
 * 解析模型的上下文窗口上限（Token 数）：
 * 1. 优先读取用户配置的 provider_model_bindings / model_route_variants 中的 token_limits
 * 2. 其次匹配官方已知模型家族的标准上下文窗口（Gemini / Argon = 1M, Claude = 200k, GPT = 200k/128k）
 */
export function resolveModelContextWindow(
  modelId: string | null | undefined,
  config?: AppConfig | null,
): number | null {
  const raw = modelId?.trim();
  if (!raw) return null;
  const lower = raw.toLowerCase();

  if (config) {
    const bindings = config.provider_model_bindings ?? [];
    for (const binding of bindings) {
      const bid = binding.binding_id?.trim().toLowerCase();
      const pid = binding.provider_model_id?.trim().toLowerCase();
      const cid = binding.canonical_model_id?.trim().toLowerCase();
      const name = binding.display_name?.trim().toLowerCase();
      if (bid === lower || pid === lower || cid === lower || name === lower) {
        const limit =
          binding.token_limits?.context_window ?? binding.token_limits?.input_token_limit ?? 0;
        if (limit > 0) return limit;
      }
    }
    for (const variant of config.model_route_variants ?? []) {
      const vid = variant.variant_id?.trim().toLowerCase();
      const cat = variant.catalog_model_id?.trim().toLowerCase();
      const run = variant.runtime_model_id?.trim().toLowerCase();
      const name = variant.display_name?.trim().toLowerCase();
      if (vid === lower || cat === lower || run === lower || name === lower) {
        if (variant.binding_id) {
          const matchedBinding = bindings.find((b) => b.binding_id === variant.binding_id);
          const limit =
            matchedBinding?.token_limits?.context_window ??
            matchedBinding?.token_limits?.input_token_limit ??
            0;
          if (limit > 0) return limit;
        }
      }
    }
  }

  // 官方标准模型上下文窗口
  if (lower.includes('argon') || lower.includes('gemini-3') || lower.includes('gemini-4')) {
    return 300_000;
  }
  if (lower.includes('gemini')) {
    return 1_000_000;
  }
  if (lower.includes('claude')) {
    return 200_000;
  }
  if (lower.startsWith('gpt-5') || lower.startsWith('o3') || lower.startsWith('o4')) {
    return 200_000;
  }
  if (lower.startsWith('gpt-4')) {
    return 128_000;
  }
  return null;
}

/**
 * 格式化紧凑 Token 数（如 850 -> "850", 73200 -> "73.2k", 1048576 -> "1.05M"）
 */
export function formatCompactTokens(tokens: number): string {
  if (!Number.isFinite(tokens) || tokens <= 0) return '0';
  if (tokens < 1000) return `${Math.round(tokens)}`;
  if (tokens < 1_000_000) return `${(tokens / 1000).toFixed(1).replace(/\.0$/, '')}k`;
  return `${(tokens / 1_000_000).toFixed(2).replace(/\.00$/, '')}M`;
}
