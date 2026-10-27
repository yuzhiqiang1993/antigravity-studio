import type { OfficialCatalogModel } from '../../../mygo.ts';
import {
  DEFAULT_CLAUDE_WAKE_MODELS,
  DEFAULT_GEMINI_WAKE_MODELS,
  type WakeModelOption,
} from './accountWakeDefaults.ts';

export { mapBackendWakeProgress } from './accountWakeDefaults.ts';

/**
 * 从官方目录提取唤醒模型选项。
 *
 * 与 CMP `AccountWakeModelCatalog` 保持同一口径：
 * 排除 Claude/Gemini 交叉项、优先 agent 角色、按 agentSortOrder 排序、优先未禁用模型。
 */
export function extractWakeModelOptions(
  models: OfficialCatalogModel[],
  family: 'gemini' | 'claude',
  disabledModelIDs: Set<string>
): WakeModelOption[] {
  const fallback =
    family === 'gemini' ? DEFAULT_GEMINI_WAKE_MODELS : DEFAULT_CLAUDE_WAKE_MODELS;
  if (models.length === 0) return fallback;

  const isClaude = (model: OfficialCatalogModel) =>
    [
      model.catalog_model_id,
      model.display_name,
      model.canonical_model_id,
      model.provider_model_id,
      model.base_model_id,
      model.runtime_model_id,
      model.tags?.title,
      model.tags?.description,
    ].some((value) => value?.toLowerCase().includes('claude'));

  const familyModels = models.filter((model) => {
    if (family === 'claude') return isClaude(model);
    if (isClaude(model)) return false;
    return [
      model.catalog_model_id,
      model.display_name,
      model.canonical_model_id,
      model.provider_model_id,
      model.base_model_id,
      model.runtime_model_id,
      model.tags?.title,
      model.tags?.description,
    ].some((value) => value?.toLowerCase().includes('gemini'));
  });
  if (familyModels.length === 0) {
    // 若官方目录已返回且完全不包含 Claude 模型，说明已无 Claude 支持，返回空数组避免虚假展示
    return family === 'claude' ? [] : fallback;
  }

  const active = familyModels.filter((model) => !model.is_deprecated);
  const candidates = active.length > 0 ? active : familyModels;
  const hasAgentRole = candidates.some((model) => model.roles.includes('agent'));
  const conversational = hasAgentRole
    ? candidates.filter((model) => model.roles.includes('agent'))
    : candidates.filter(
        (model) =>
          !model.roles.includes('tab') &&
          !model.roles.includes('image_generation') &&
          !model.roles.includes('audio_transcription')
      );
  const usable = conversational.length > 0 ? conversational : candidates;
  const enabled = usable.filter((model) => !disabledModelIDs.has(model.catalog_model_id));
  const selected = enabled.length > 0 ? enabled : usable;

  const options = [...selected]
    .sort(
      (a, b) =>
        (a.agent_sort_order ?? Number.MAX_SAFE_INTEGER) -
          (b.agent_sort_order ?? Number.MAX_SAFE_INTEGER) ||
        a.catalog_model_id.localeCompare(b.catalog_model_id)
    )
    .map((model) => ({
      id: model.catalog_model_id,
      displayName: model.display_name || model.catalog_model_id,
      providerBadge: family === 'gemini' ? 'Google' : 'Anthropic',
    }))
    .filter((option, index, list) => list.findIndex((item) => item.id === option.id) === index);

  return options.length > 0 ? options : family === 'claude' ? [] : fallback;
}
