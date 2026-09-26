package com.yuzhiqiang.antigravity.domain.model

import com.yuzhiqiang.antigravity.domain.service.*
import kotlin.test.Test
import kotlin.test.assertEquals

class ActivityIdentityResolverTest {
    @Test
    fun independentSnapshotsDoNotAffectEachOther() {
        val configured = ModelIdentityRegistry.from(identityConfig(), emptyList())
        val empty = ModelIdentityRegistry.empty()
        val observation = ModelObservation(variantId = "variant-a")
        assertEquals(ModelIdentityStatus.RESOLVED, observation.resolveActivityIdentity(configured).identityResolution.status)
        assertEquals(ModelIdentityStatus.UNRESOLVED, observation.resolveActivityIdentity(empty).identityResolution.status)
        assertEquals("canonical-a", observation.resolveActivityIdentity(configured).canonicalModelId)
    }

    @Test
    fun responseAndRouteUseTheSameSnapshot() {
        val registry = ModelIdentityRegistry.from(identityConfig(), emptyList())
        val resolved = ModelObservation(variantId = "variant-a", responseModelId = "provider-model-b")
            .resolveActivityIdentity(registry)
        assertEquals(ModelIdentityStatus.CONFLICT, resolved.identityResolution.status)
        assertEquals("canonical-b", resolved.canonicalModelId)
    }

    @Test
    fun responseResolutionUsesOnlyActualResponseEvidence() {
        val registry = ModelIdentityRegistry.from(identityConfig(), emptyList())
        val routeIdentity = ModelObservation(variantId = "variant-a").resolveActivityIdentity(registry)

        val unknown = routeIdentity.withResponseModelId("unknown-response", registry)
        assertEquals(ModelIdentityStatus.UNRESOLVED, unknown.identityResolution.status)
        assertEquals(ModelIdentitySource.PROVIDER_RESPONSE, unknown.identityResolution.source)
        assertEquals(ModelIdentityConfidence.UNKNOWN, unknown.identityResolution.confidence)
        assertEquals("canonical-a", unknown.canonicalModelId)

        val exact = routeIdentity.withResponseModelId("provider-model-a", registry)
        assertEquals(ModelIdentityStatus.RESOLVED, exact.identityResolution.status)
        assertEquals(ModelIdentityConfidence.EXACT, exact.identityResolution.confidence)

        val alias = routeIdentity.withResponseModelId("response-alias-a", registry)
        assertEquals(ModelIdentityStatus.RESOLVED, alias.identityResolution.status)
        assertEquals(ModelIdentityConfidence.REGISTERED, alias.identityResolution.confidence)

        val conflict = routeIdentity.withResponseModelId("provider-model-b", registry)
        assertEquals(ModelIdentityStatus.CONFLICT, conflict.identityResolution.status)
        assertEquals("canonical-b", conflict.canonicalModelId)
    }
}

private fun identityConfig(): AppConfig = AppConfig(
    canonicalModels = listOf(
        CanonicalModel(
            canonicalModelId = "canonical-a",
            providerVendor = "vendor",
            displayName = "Canonical A"
        ),
        CanonicalModel(
            canonicalModelId = "canonical-b",
            providerVendor = "vendor",
            displayName = "Canonical B"
        )
    ),
    providerModelBindings = listOf(
        ProviderModelBinding(
            bindingId = "binding-a",
            providerConfigId = "provider-a",
            providerModelId = "provider-model-a",
            canonicalModelId = "canonical-a",
            displayName = "Binding A",
            aliases = listOf(
                ModelAlias(
                    value = "response-alias-a",
                    kind = ModelAliasKind.PROVIDER_RESPONSE
                )
            )
        ),
        ProviderModelBinding(
            bindingId = "binding-b",
            providerConfigId = "provider-a",
            providerModelId = "provider-model-b",
            canonicalModelId = "canonical-b",
            displayName = "Binding B"
        )
    ),
    modelRouteVariants = listOf(
        ModelRouteVariant(
            variantId = "variant-a",
            bindingId = "binding-a",
            catalogModelId = "catalog-a",
            runtimeModelId = "MODEL_PLACEHOLDER_M400",
            displayName = "Variant A"
        ),
        ModelRouteVariant(
            variantId = "variant-b",
            bindingId = "binding-b",
            catalogModelId = "catalog-b",
            runtimeModelId = "MODEL_PLACEHOLDER_M401",
            displayName = "Variant B"
        )
    )
)
