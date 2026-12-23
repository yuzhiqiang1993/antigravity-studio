import { ZH_MODELS } from '../../i18n/locales/zh-CN/models.ts';
import { EN_MODELS } from '../../i18n/locales/en-US/models.ts';
import type { AppConfig } from '../../types';

export type ModelDisplayNameConfig = Pick<AppConfig, 'model_route_variants' | 'provider_model_bindings'>;

/** 仅用于展示。解析与匹配仍以空字符串表示没有可用名称。 */
export function unknownModelName(isEnglish: boolean): string {
  return isEnglish ? EN_MODELS.modelsUnknownName : ZH_MODELS.modelsUnknownName;
}

function unwrapModelName(value: string): string {
  return value.trim().replace(/^(?:(?:(?:official-)?(?:variant|binding)|catalog|runtime):\s*|models\/)+/i, '');
}

/** 网关目录、运行槽位及内部任务标识不作为用户界面上的模型名称。 */
export function isInternalModelIdentifier(raw: string): boolean {
  const name = unwrapModelName(raw);
  return !name || /^(?:unknown$|(?:byok|variant|binding|catalog|runtime)-|model[_-]placeholder[_-]|chat_|internal_|checkpointer|summarizer)/i.test(name);
}

/** 优先保留请求发生时的名称。旧记录只按精确标识关联变体，不按模型族猜测档位。 */
export function readableModelName(
  modelId: string,
  displayName: string,
  config: ModelDisplayNameConfig | null,
  recoverArchived = true,
): string {
  const captured = unwrapModelName(displayName);
  if (!isInternalModelIdentifier(captured)) return captured;

  const id = unwrapModelName(modelId);
  const key = id.toLowerCase();
  const variant = key ? config?.model_route_variants?.find((item) =>
    [item.variant_id, item.catalog_model_id, item.runtime_model_id].some((candidate) => candidate?.toLowerCase() === key)
  ) : undefined;
  const bindingId = variant?.binding_id || id;
  const binding = bindingId ? config?.provider_model_bindings?.find((item) => item.binding_id === bindingId) : undefined;
  for (const value of [variant?.display_name, binding?.display_name, binding?.provider_model_id, id]) {
    if (value && !isInternalModelIdentifier(value)) return unwrapModelName(value);
  }
  // 配置已经删除的历史会话仍保留生成目录 ID 中可辨认的模型名和档位。
  if (!recoverArchived) return '';
  const archived = /^byok-(.+)-[0-9a-f]{8}(-.*)?$/i.exec(id);
  return archived ? archived[1] + (archived[2] || '') : '';
}

/** 只把常见型号放进排查提示，隐私模式下由用户选择。 */
export function assistantModelHint(name: string, privacy: boolean, fallback: string): string {
  return !privacy && /^(?:gemini|claude|gpt|qwen|deepseek|o[1-9])[a-z0-9._ -]{0,48}$/i.test(name) ? name : fallback;
}
