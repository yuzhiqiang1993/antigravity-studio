package com.yuzhiqiang.antigravity.ui.screens.settings

import com.yuzhiqiang.antigravity.domain.model.OfficialCatalogModel
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertTrue

/**
 * 官方子代理档位模型解析测试。
 *
 * 官方兜底模式下展示的模型必须来自实时拉取的目录数据（模型的 tierGroupIds 标注档位归属），
 * 不能依赖本地配置或硬编码，否则目录更新后界面会显示过期信息。
 */
class OfficialTierModelNamesTest {

    private fun model(
        catalogModelId: String,
        displayName: String,
        tierGroupIds: List<String> = emptyList()
    ) = OfficialCatalogModel(
        catalogModelId = catalogModelId,
        displayName = displayName,
        tierGroupIds = tierGroupIds
    )

    @Test
    fun resolvesModelNamesForEachTierInOrder() {
        val models = listOf(
            model("gemini-3.8-flash-tiered", "Gemini 3.8 Flash", listOf("flash")),
            model("gemini-3.1-pro-low", "Gemini 3.1 Pro (Low)", listOf("pro")),
            model("gemini-3.5-flash-lite", "Gemini 3.5 Flash Lite", listOf("flashLite"))
        )

        val names = resolveOfficialTierModelNames(models)

        assertEquals(
            listOf("Gemini 3.8 Flash", "Gemini 3.1 Pro (Low)", "Gemini 3.5 Flash Lite"),
            names
        )
    }

    @Test
    fun ignoresModelsWithoutTierMembership() {
        val models = listOf(
            model("plain-model", "Plain Model"),
            model("gemini-3.8-flash-tiered", "Gemini 3.8 Flash", listOf("flash"))
        )

        assertEquals(listOf("Gemini 3.8 Flash"), resolveOfficialTierModelNames(models))
    }

    @Test
    fun tierMatchingIsCaseInsensitive() {
        val models = listOf(
            model("flash-variant", "Flash Variant", listOf("Flash")),
            model("lite-variant", "Lite Variant", listOf("FLASHLITE"))
        )

        val names = resolveOfficialTierModelNames(models)

        assertTrue(names.contains("Flash Variant"))
        assertTrue(names.contains("Lite Variant"))
    }

    @Test
    fun fallsBackToCatalogIdWhenDisplayNameIsBlank() {
        val models = listOf(model("gemini-3.8-flash-tiered", "", listOf("flash")))

        assertEquals(listOf("gemini-3.8-flash-tiered"), resolveOfficialTierModelNames(models))
    }

    @Test
    fun emptyCatalogProducesEmptyResult() {
        assertTrue(resolveOfficialTierModelNames(emptyList()).isEmpty())
    }

    @Test
    fun deduplicatesWhenSameModelAppearsInMultipleTiers() {
        val models = listOf(
            model("shared-model", "Shared Model", listOf("flash", "pro", "flashLite"))
        )

        assertEquals(listOf("Shared Model"), resolveOfficialTierModelNames(models))
    }
}
