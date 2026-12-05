import type { AppConfig } from '../../types';

export type ModelDisplayNameConfig = Pick<AppConfig, 'model_route_variants' | 'provider_model_bindings'>;

/** Prefer the captured label; resolve older/internal BYOK IDs from the current model configuration. */
export function readableModelName(modelId: string, displayName: string, config: ModelDisplayNameConfig | null): string {
  if (displayName && !/^byok-auto-/i.test(displayName)) return displayName;

  const variant = config?.model_route_variants?.find((item) =>
    [item.variant_id, item.catalog_model_id, item.runtime_model_id].includes(modelId)
  );
  const binding = config?.provider_model_bindings?.find((item) =>
    item.binding_id === variant?.binding_id
  );
  return [variant?.display_name, binding?.display_name]
    .map((name) => name?.trim() || '')
    .find((name) => name && !/^byok-auto-/i.test(name)) || displayName || modelId;
}
