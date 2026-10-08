package com.yuzhiqiang.antigravity.domain.model

import kotlinx.serialization.json.buildJsonObject
import kotlinx.serialization.json.put
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertNull

class ActivityToolDigestExtractorTest {

    @Test
    fun extractsRunCommand() {
        val args = buildJsonObject {
            put("CommandLine", "./gradlew compileKotlin")
            put("toolSummary", "Run Kotlin compilation")
            put("Cwd", "/Users/workspace")
        }
        val digest = ActivityToolDigestExtractor.extract("run_command", args)
        assertEquals("./gradlew compileKotlin", digest.target)
        assertEquals("Run Kotlin compilation", digest.summary)
    }

    @Test
    fun extractsReplaceFileContent() {
        val args = buildJsonObject {
            put("TargetFile", "/Users/workspace/ui/StudioAccountCard.kt")
            put("Instruction", "移除多余状态标签并改用主题色呼吸背景")
            put("Description", "清理 hasUncertainSession")
        }
        val digest = ActivityToolDigestExtractor.extract("replace_file_content", args)
        assertEquals("StudioAccountCard.kt", digest.target)
        assertEquals("移除多余状态标签并改用主题色呼吸背景", digest.summary)
    }

    @Test
    fun extractsViewFileWithLines() {
        val args = buildJsonObject {
            put("AbsolutePath", "/Users/workspace/proxy/OfficialPassthroughUsage.kt")
            put("StartLine", "130")
            put("EndLine", "220")
            put("toolSummary", "查看候选检查逻辑")
        }
        val digest = ActivityToolDigestExtractor.extract("view_file", args)
        assertEquals("OfficialPassthroughUsage.kt (L130-220)", digest.target)
        assertEquals("查看候选检查逻辑", digest.summary)
    }

    @Test
    fun extractsGrepSearch() {
        val args = buildJsonObject {
            put("Query", "studioMarqueeBorder")
            put("SearchPath", "/Users/workspace")
        }
        val digest = ActivityToolDigestExtractor.extract("grep_search", args)
        assertEquals("\"studioMarqueeBorder\"", digest.target)
        assertEquals("/Users/workspace", digest.summary)
    }

    @Test
    fun extractsInvokeSubagent() {
        val jsonStr = """{"Subagents":[{"Role":"DeepCoder Worker L0","Prompt":"xxx"}],"toolSummary":"Spawn DeepCoderWorkerL0"}"""
        val digest = ActivityToolDigestExtractor.extractFromJsonString("invoke_subagent", jsonStr)
        assertEquals("DeepCoder Worker L0", digest.target)
        assertEquals("Spawn DeepCoderWorkerL0", digest.summary)
    }

    @Test
    fun filtersOutBoilerplateSummaryDuplicateWithTarget() {
        val args = buildJsonObject {
            put("AbsolutePath", "/Users/workspace/ui/ActivityDetailComponents.kt")
            put("StartLine", "1")
            put("EndLine", "80")
            put("toolSummary", "View ActivityDetailComponents.kt lines 1-80")
            put("toolAction", "Viewing file")
        }
        val digest = ActivityToolDigestExtractor.extract("view_file", args)
        assertEquals("ActivityDetailComponents.kt (L1-80)", digest.target)
        assertNull(digest.summary, "纯模版且与 target 重复的英文套话应被过滤掉")
    }

    @Test
    fun filtersOutGenericToolActionBoilerplate() {
        val args = buildJsonObject {
            put("CommandLine", "git status -s")
            put("toolAction", "Checking git status")
        }
        val digest = ActivityToolDigestExtractor.extract("run_command", args)
        assertEquals("git status -s", digest.target)
        assertNull(digest.summary, "通用工具动作套话应被置空")
    }

    @Test
    fun handlesInvalidJsonGracefully() {
        val digest = ActivityToolDigestExtractor.extractFromJsonString("run_command", "not a json string")
        assertNull(digest.target)
        assertNull(digest.summary)
    }
}
