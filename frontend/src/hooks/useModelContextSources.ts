import { useShallow } from 'zustand/react/shallow';
import { useConfigStore } from '../stores/useConfigStore';
import { useModelStore } from '../stores/useModelStore';

export function useModelRouteConfig() {
  return useConfigStore(
    useShallow((state) =>
      state.config
        ? {
            model_route_variants: state.config.model_route_variants,
            provider_model_bindings: state.config.provider_model_bindings,
          }
        : null
    )
  );
}

export function useModelFilterConfig() {
  return useConfigStore(
    useShallow((state) =>
      state.config
        ? {
            model_route_variants: state.config.model_route_variants,
            provider_model_bindings: state.config.provider_model_bindings,
            providers: state.config.providers,
          }
        : null
    )
  );
}

export function useModelContextSources() {
  const modelConfig = useModelRouteConfig();
  const officialCatalog = useModelStore((state) => state.officialCatalog);
  return { modelConfig, officialCatalog };
}
