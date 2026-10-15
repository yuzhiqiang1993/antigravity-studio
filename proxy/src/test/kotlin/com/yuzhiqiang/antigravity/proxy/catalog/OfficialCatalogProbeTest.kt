package com.yuzhiqiang.antigravity.proxy.catalog

import com.yuzhiqiang.antigravity.contracts.port.FakeModelRegistry
import com.yuzhiqiang.antigravity.domain.model.ModelIdentityStatus
import com.yuzhiqiang.antigravity.domain.service.ModelObservation
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.Job
import kotlinx.coroutines.launch
import kotlin.test.AfterTest
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertNotNull
import kotlin.test.assertTrue

class OfficialCatalogProbeTest {
    private val registry = FakeModelRegistry()
    private var job: Job? = null

    @kotlin.test.BeforeTest
    fun connectRegistry() {
        job = CoroutineScope(Dispatchers.Unconfined).launch {
            OfficialCatalogProbe.officialModelsFlow.collect {
                registry.updateOfficialModels(it)
            }
        }
    }

    @AfterTest
    fun clearCatalog() {
        OfficialCatalogProbe.clearRawOfficialCatalog()
        job?.cancel()
    }

    @Test
    fun parsesOfficialIdentityCapabilitiesQuotaTagsTiersReplacementAndRoles() {
        val snapshot = OfficialCatalogProbe.parseOfficialCatalogSnapshot(catalogJson())
        val model = snapshot.models.first { it.catalogModelId == "catalog-opus" }

        assertEquals("MODEL_PLACEHOLDER_M77", model.runtimeModelId)
        assertEquals("claude-opus-4-6@20260201", model.providerModelId)
        assertEquals("claude-opus-4-6", model.canonicalModelId)
        assertEquals("claude-opus-4", model.baseModelId)
        assertEquals("20260201", model.version)
        assertEquals("API_PROVIDER_GOOGLE_GEMINI", model.catalogApiProvider)
        assertEquals("MODEL_PROVIDER_ANTHROPIC", model.providerVendor)
        assertEquals(-1, model.reasoningProfile?.budgetTokens)
        assertEquals(1024, model.reasoningProfile?.minBudgetTokens)
        assertEquals(0.42, model.quotaInfo?.remainingFraction)
        assertEquals("2026-09-02T00:00:00Z", model.quotaInfo?.resetTime)
        assertEquals("Preview", model.tags?.title)
        assertEquals("Limited rollout", model.tags?.description)
        assertEquals("catalog-sonnet", model.replacementCatalogModelId)
        assertTrue(model.tierGroupIds.contains("premium"))
        assertTrue(model.roles.containsAll(listOf("agent", "command", "tab")))
        assertEquals(listOf("catalog-opus", "catalog-sonnet"), snapshot.tierGroups["premium"])
        assertEquals("catalog-sonnet", snapshot.replacements.single().replacementCatalogModelId)
        assertEquals(
            "claude-sonnet-4-6",
            snapshot.models.first { it.catalogModelId == "catalog-sonnet" }.canonicalModelId
        )
    }

    @Test
    fun publishingCatalogRefreshesIdentityRegistry() {
        OfficialCatalogProbe.setRawOfficialCatalog(catalogJson())

        val resolved = registry.snapshot().resolve(
            ModelObservation(
                catalogModelId = "catalog-opus",
                runtimeModelId = "MODEL_PLACEHOLDER_M77",
                providerModelId = "claude-opus-4-6@20260201"
            )
        )

        assertEquals(ModelIdentityStatus.RESOLVED, resolved.status)
        assertEquals("catalog-opus", resolved.catalogModelId)
        assertEquals("claude-opus-4-6@20260201", resolved.providerModelId)
        assertNotNull(OfficialCatalogProbe.lastParsedSnapshot.models.singleOrNull {
            it.catalogModelId == "catalog-opus"
        })
    }

    @Test
    fun setRawOfficialCatalogEmitsFlowAndFiltersExcludedModelIds() {
        assertEquals(emptyList(), OfficialCatalogProbe.officialModelsFlow.value)

        OfficialCatalogProbe.setRawOfficialCatalog(catalogJson(), excludedModelIds = setOf("catalog-opus"))

        val emitted = OfficialCatalogProbe.officialModelsFlow.value
        assertEquals(1, emitted.size)
        assertEquals("catalog-sonnet", emitted.single().catalogModelId)

        OfficialCatalogProbe.clearRawOfficialCatalog()
        assertEquals(emptyList(), OfficialCatalogProbe.officialModelsFlow.value)
    }

    @Test
    fun testIncrementalSafeMergePreservesCanaryModels() {
        OfficialCatalogProbe.clearRawOfficialCatalog()

        // 1. 首次拉取：包含常规模型和灰度内测模型 gemini-4-argon
        val initialJson = """
        {
          "response": {
            "models": {
              "gemini-3.8-flash": {
                "model": "MODEL_FLASH",
                "displayName": "Gemini 3.8 Flash"
              },
              "gemini-4-argon": {
                "model": "MODEL_ARGON",
                "displayName": "Gemini 4 Argon"
              }
            }
          }
        }
        """.trimIndent()
        OfficialCatalogProbe.setRawOfficialCatalog(initialJson)
        val initialList = OfficialCatalogProbe.officialModelsFlow.value
        assertEquals(2, initialList.size)
        assertTrue(initialList.any { it.catalogModelId == "gemini-4-argon" })

        // 2. 二次拉取（如普通基线刷新）：仅包含更新后的 gemini-3.8-flash，未下发 gemini-4-argon，但未声明废弃
        val refreshJson = """
        {
          "response": {
            "models": {
              "gemini-3.8-flash": {
                "model": "MODEL_FLASH_UPDATED",
                "displayName": "Gemini 3.8 Flash Updated"
              }
            }
          }
        }
        """.trimIndent()
        OfficialCatalogProbe.setRawOfficialCatalog(refreshJson)
        val refreshedList = OfficialCatalogProbe.officialModelsFlow.value
        // 增量合并应更新 flash 的属性，同时保留 argon，防止界面闪烁丢失
        assertEquals(2, refreshedList.size)
        val flash = refreshedList.first { it.catalogModelId == "gemini-3.8-flash" }
        assertEquals("Gemini 3.8 Flash Updated", flash.displayName)
        assertTrue(refreshedList.any { it.catalogModelId == "gemini-4-argon" })

        // 3. 三次拉取：服务端显式声明 gemini-4-argon 废弃替换
        val deprecatedJson = """
        {
          "response": {
            "models": {
              "gemini-4-prod": {
                "model": "MODEL_PROD",
                "displayName": "Gemini 4 Production"
              }
            },
            "deprecatedModelIds": {
              "gemini-4-argon": {
                "replacementModelId": "gemini-4-prod"
              }
            }
          }
        }
        """.trimIndent()
        OfficialCatalogProbe.setRawOfficialCatalog(deprecatedJson)
        val deprecatedList = OfficialCatalogProbe.officialModelsFlow.value
        // 废弃模型应当被正式下线，新模型上线
        assertTrue(deprecatedList.none { it.catalogModelId == "gemini-4-argon" })
        assertTrue(deprecatedList.any { it.catalogModelId == "gemini-4-prod" })

        OfficialCatalogProbe.clearRawOfficialCatalog()
    }

    private fun catalogJson(): String =
        """
        {
          "response": {
            "models": {
              "catalog-opus": {
                "model": "MODEL_PLACEHOLDER_M77",
                "apiProvider": "API_PROVIDER_GOOGLE_GEMINI",
                "modelProvider": "MODEL_PROVIDER_ANTHROPIC",
                "vertexModelId": "claude-opus-4-6@20260201",
                "canonicalModelId": "claude-opus-4-6",
                "baseModelId": "claude-opus-4",
                "version": "20260201",
                "displayName": "Claude Opus Display Only",
                "thinkingBudget": -1,
                "minThinkingBudget": 1024,
                "supportsThinking": true,
                "quotaInfo": {
                  "remainingFraction": 0.42,
                  "resetTime": "2026-09-02T00:00:00Z"
                },
                "tag": {
                  "title": "Preview",
                  "description": "Limited rollout"
                },
                "replacement": {"modelId": "catalog-sonnet"},
                "roles": ["tab"]
              },
              "catalog-sonnet": {
                "model": "MODEL_PLACEHOLDER_M78",
                "vertexModelId": "claude-sonnet-4-6"
              }
            },
            "agentModelSorts": [{"groups": [{"modelIds": ["catalog-opus"]}]}],
            "defaultAgentModelId": "catalog-opus",
            "clientModelRoles": {"command": ["catalog-opus"]},
            "tieredModelIds": {"premium": ["catalog-opus", "catalog-sonnet"]}
          }
        }
        """.trimIndent()
}
