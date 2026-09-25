package com.yuzhiqiang.antigravity.session

import com.yuzhiqiang.antigravity.i18n.AppLanguage
import com.yuzhiqiang.antigravity.i18n.sections.SessionStringsEn
import com.yuzhiqiang.antigravity.i18n.sections.SessionStringsZh
import com.yuzhiqiang.antigravity.session.domain.service.SessionAiTitleService
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertNotNull
import kotlin.test.assertTrue

class SessionAiTitleServiceTest {

    private val titleService = SessionAiTitleService()

    @Test
    fun parseLlmTitleResponse_inEnglishMode_parsesEnglishTitleSuccessfully() {
        val mockLlmResponse = """
            {
              "candidates": [
                {
                  "content": {
                    "parts": [
                      {
                        "thought": true,
                        "text": "The user is asking to refactor the authentication module..."
                      },
                      {
                        "text": "Title: Refactor Google OAuth Authentication Flow"
                      }
                    ]
                  }
                }
              ]
            }
        """.trimIndent()

        val parsed = titleService.parseLlmTitleResponse(mockLlmResponse, language = AppLanguage.EN_US)
        assertNotNull(parsed)
        assertEquals("Refactor Google OAuth Authentication Flow", parsed)
    }

    @Test
    fun parseLlmTitleResponse_inChineseMode_requiresChineseAndParsesSuccessfully() {
        val mockLlmResponse = """
            {
              "candidates": [
                {
                  "content": {
                    "parts": [
                      {
                        "thought": true,
                        "text": "思考过程：用户正在重构认证流程..."
                      },
                      {
                        "text": "建议标题：重构 Google OAuth 登录认证流程"
                      }
                    ]
                  }
                }
              ]
            }
        """.trimIndent()

        val parsed = titleService.parseLlmTitleResponse(mockLlmResponse, language = AppLanguage.ZH_CN)
        assertNotNull(parsed)
        assertEquals("重构 Google OAuth 登录认证流程", parsed)
    }

    @Test
    fun parseLlmTitleResponse_inSseStreamFormat_filtersThoughtAndExtractsTitle() {
        val sseResponse = """
            data: {"candidates":[{"content":{"parts":[{"thought":true,"text":"Thinking..."}]}}]}
            data: {"candidates":[{"content":{"parts":[{"text":"Fix Session Title "}]}}]}
            data: {"candidates":[{"content":{"parts":[{"text":"Localization Bug"}]}}]}
            data: [DONE]
        """.trimIndent()

        val parsedEn = titleService.parseLlmTitleResponse(sseResponse, language = AppLanguage.EN_US)
        assertEquals("Fix Session Title Localization Bug", parsedEn)
    }

    @Test
    fun parseLlmTitleResponse_cloudCodeEnvelope_ignoresThoughtAndOtherCandidates() {
        val stream = """
            data: {"response":{"candidates":[{"content":{"parts":[{"thought":true,"text":"分析认证模块"}]}},{"content":{"parts":[{"text":"错误候选标题"}]}}]}}
            data: {"response":{"candidates":[{"content":{"parts":[{"text":"重构 Google OAuth 登录认证流程"}]}}]}}
            data: [DONE]
        """.trimIndent()

        assertEquals("重构 Google OAuth 登录认证流程", titleService.parseLlmTitleResponse(stream))
        assertEquals(null, titleService.parseLlmTitleResponse("""{"response":{"candidates":[{"content":{"parts":[{"thought":true,"text":"分析认证模块"}]}}]}}"""))
    }

    @Test
    fun parseLlmTitleResponse_cumulativeStream_doesNotDuplicateText() {
        val stream = """
            data: {"response":{"candidates":[{"content":{"parts":[{"text":"重构 Google OAuth "}]}}]}}
            data: {"response":{"candidates":[{"content":{"parts":[{"text":"重构 Google OAuth 登录认证流程"}]}}]}}
        """.trimIndent()

        assertEquals("重构 Google OAuth 登录认证流程", titleService.parseLlmTitleResponse(stream))
    }

    @Test
    fun parseLlmTitleResponse_sseArrayEvent_extractsWrappedTitle() {
        val event = """data: [{"response":{"candidates":[{"content":{"parts":[{"thought":true,"text":"内部推理"},{"text":"修复会话标题流式解析"}]}}]}}]"""

        assertEquals("修复会话标题流式解析", titleService.parseLlmTitleResponse(event))
    }

    @Test
    fun localSemanticRefine_adaptsToCurrentLanguage() {
        val exceptionContext = "java.lang.NullPointerException at com.yuzhiqiang.antigravity.SessionActionDialogsService.execute"
        val zhTitle = titleService.localSemanticRefine(
            contextText = exceptionContext,
            currentTitle = null,
            sessionId = "12345678abcdef",
            language = AppLanguage.ZH_CN
        )
        val enTitle = titleService.localSemanticRefine(
            contextText = exceptionContext,
            currentTitle = null,
            sessionId = "12345678abcdef",
            language = AppLanguage.EN_US
        )

        assertTrue(zhTitle.contains("排查") || zhTitle.contains("分析"))
        assertTrue(zhTitle.contains("NullPointerException"))
        assertTrue(enTitle.contains("Troubleshoot") || enTitle.contains("analyze"))
        assertTrue(enTitle.contains("NullPointerException"))

        val taskZh = titleService.localSemanticRefine("", null, "abcdef123456", language = AppLanguage.ZH_CN)
        val taskEn = titleService.localSemanticRefine("", null, "abcdef123456", language = AppLanguage.EN_US)
        assertEquals("研发任务 abcdef12", taskZh)
        assertEquals("Dev Task abcdef12", taskEn)
    }

    @Test
    fun localSemanticRefine_neverOutputsStructuralPrefix() {
        val rawContextWithStructuralTags = """
            【初始诉求】：
            hi，你是什么模型
            ---
            仔细熟悉当前项目架构与模块设计

            【最终收尾指令】：
            push
        """.trimIndent()

        val refinedZh = titleService.localSemanticRefine(
            contextText = rawContextWithStructuralTags,
            currentTitle = "Inquiring About AI Model",
            sessionId = "918b682a-ce33-4673-aadc-d70643bbeb92",
            language = AppLanguage.ZH_CN
        )

        // 绝不可返回【初始诉求】：或包含结构标签
        assertTrue(!refinedZh.contains("【初始诉求"), "标题绝对不能包含【初始诉求】结构标记: $refinedZh")
        assertTrue(!refinedZh.startsWith("【"), "标题不能以【标记开头: $refinedZh")
        assertTrue(refinedZh.contains("熟悉") || refinedZh.contains("架构") || refinedZh.contains("设计"), "标题应精准提炼实质指令: $refinedZh")
    }

    @Test
    fun localSemanticRefine_prioritizesPlanAndWalkthroughDocs() {
        val tempDir = java.io.File(System.getProperty("java.io.tmpdir"), "doc_title_test_${System.currentTimeMillis()}").apply { mkdirs() }
        try {
            val planFile = java.io.File(tempDir, "implementation_plan.md")
            planFile.writeText("# 纳管官方 IDE 插件（VS Code / JetBrains / Zed）实现方案\n\n详细背景与架构决策...")

            val titleFromDoc = titleService.localSemanticRefine(
                contextText = "【初始诉求】：\nhi\n\n【最终收尾指令】：\npush",
                currentTitle = "Old Title",
                sessionId = "test-session-1234",
                planFile = planFile,
                language = AppLanguage.ZH_CN
            )

            assertEquals("纳管官方 IDE 插件（VS Code / JetBrains / Zed）实现方案", titleFromDoc)
        } finally {
            tempDir.deleteRecursively()
        }
    }

    @Test
    fun localSemanticRefine_spokenSentence_distillsVerbObjectAndStripsDanglingSlash() {
        val spokenInput = "这里的文案需要调整一下，不是总请求量，而是最近多少条请求 /hur"
        val refined = titleService.localSemanticRefine(
            contextText = spokenInput,
            currentTitle = "Modify Request Count Text",
            sessionId = "7b2ef4a8-9d21-4d32-8df1-2a14e91024bc",
            language = AppLanguage.ZH_CN
        )

        // 1. 严禁包含未完成的斜杠命令 /hur
        assertTrue(!refined.contains("/hur"), "标题严禁包含残余命令行 /hur: $refined")
        // 2. 严禁包含口语代词“这里的”
        assertTrue(!refined.startsWith("这里的"), "标题严禁以口语代词开头: $refined")
        // 3. 严禁原样复读长从句“不是总请求量，而是最近多少条请求”
        assertTrue(!refined.contains("不是") && !refined.contains("而是"), "标题严禁直接原样复制口语复合句: $refined")
        // 4. 必须提炼为紧凑的动宾短语，长度严格控制在 14 字以内
        assertTrue(refined.length <= 14, "提炼标题长度必须控制在14字以内: $refined")
        assertTrue(refined.contains("调整") && (refined.contains("文案") || refined.contains("请求")), "必须精准提炼动作与目标: $refined")
    }

    @Test
    fun localSemanticRefine_withComponentContext_attachesModuleQualifierForAccuracy() {
        val spokenInputWithContext = """
            【所属工程/模块】：antigravity-studio-core
            【涉及核心文件】：CompactSessionCard.kt, SessionStrings.kt
            【用户诉求脉络】：
            这里的文案需要调整一下，不是总请求量，而是最近多少条请求 /hur
        """.trimIndent()

        val refined = titleService.localSemanticRefine(
            contextText = spokenInputWithContext,
            currentTitle = "Modify Request Count Text",
            sessionId = "7b2ef4a8-9d21-4d32-8df1-2a14e91024bc",
            language = AppLanguage.ZH_CN
        )

        assertTrue(refined.contains("会话卡片") || refined.contains("会话"), "提炼标题应结合文件上下文带上模块名: $refined")
        assertTrue(refined.contains("调整") && refined.contains("文案"), "提炼标题必须包含核心动作与目标: $refined")
        assertTrue(refined.length in 8..18, "标题长度适中黄金区间: $refined")
    }

    @Test
    fun parseLlmTitleResponse_moduleSpecificTitle_parsesAccurately() {
        val mockLlmResponse = """
            {
              "candidates": [
                {
                  "content": {
                    "parts": [
                      { "text": "会话卡片调整最近请求数展示文案" }
                    ]
                  }
                }
              ]
            }
        """.trimIndent()

        val parsed = titleService.parseLlmTitleResponse(mockLlmResponse, language = AppLanguage.ZH_CN)
        assertEquals("会话卡片调整最近请求数展示文案", parsed)
    }

    @Test
    fun testRealSessionsContextExtraction() {
        val brainDir = java.io.File("/Users/fixture/.gemini/antigravity/brain")
        if (!brainDir.exists()) return

        val sessionIds = listOf(
            "a161dfd3-4096-4598-9e7d-dfca8b3fe07f",
            "c66480ee-e780-4513-9ac7-4767da294d97",
            "930362a9-44de-4679-a30b-4afbc2edce93",
            "393f06c3-0818-4e08-8b73-b097eb05dab1"
        )

        for (id in sessionIds) {
            val transcript = java.io.File(brainDir, "$id/.system_generated/logs/transcript.jsonl")
            if (!transcript.exists()) continue
            val context = titleService.extractConversationContext(
                transcriptFile = transcript,
                taskFile = null,
                dbFile = null,
                cliHistoryFile = null,
                sessionId = id,
                workspaceName = "antigravity-studio-core",
                language = AppLanguage.ZH_CN
            )
            val refinedTitle = titleService.localSemanticRefine(
                contextText = context,
                currentTitle = null,
                sessionId = id,
                language = AppLanguage.ZH_CN
            )
            println("\n=== REAL SESSION $id CONTEXT ===")
            println(context)
            println(">> REFINED TITLE: $refinedTitle")
            println("================================\n")

            // 验证核心文件或关键提交被成功捕捉到
            assertTrue(context.contains("【所属工程/模块】："), "必须包含工程元数据")
            assertTrue(context.contains("【涉及核心文件】：") || context.contains("【关键解决成果】："), "必须捕获文件或解决成果")
        }
    }

    @Test
    fun sessionStrings_zhAndEnHaveMatchingNonEmptyProperties() {
        assertTrue(SessionStringsZh.sessionsTitle.isNotBlank())
        assertTrue(SessionStringsEn.sessionsTitle.isNotBlank())
        assertTrue(SessionStringsZh.sessionsRenameAiButtonGenerate.isNotBlank())
        assertTrue(SessionStringsEn.sessionsRenameAiButtonGenerate.isNotBlank())
        assertTrue(SessionStringsZh.sessionsMoveWorkspaceBatchTitle.isNotBlank())
        assertTrue(SessionStringsEn.sessionsMoveWorkspaceBatchTitle.isNotBlank())
        assertTrue(SessionStringsZh.sessionsClear.isNotBlank())
        assertTrue(SessionStringsEn.sessionsClear.isNotBlank())
        assertTrue(SessionStringsZh.sessionsUnknownError.isNotBlank())
        assertTrue(SessionStringsEn.sessionsUnknownError.isNotBlank())
    }
}

