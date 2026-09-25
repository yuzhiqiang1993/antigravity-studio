package com.yuzhiqiang.antigravity.proxy.activity

import com.yuzhiqiang.antigravity.domain.model.ContextCompressionState
import kotlin.test.BeforeTest
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertNull

class ContextCompressionDetectorTest {

    @BeforeTest
    fun setup() {
        ContextCompressionDetector.clearCache()
    }

    @Test
    fun testNormalRequestReturnsNone() {
        val json = """{"project":"aicode-consumers","requestId":"agent/11111111-2222-3333-4444-555555555555/123/456/1","request":{"contents":[{"role":"user","parts":[{"text":"Hello world"}]}]},"model":"gemini-3.8-flash"}"""
        val result = ContextCompressionDetector.detect(json)
        assertEquals(ContextCompressionState.NONE, result.state)
        assertNull(result.checkpointIndex)
        assertEquals("11111111-2222-3333-4444-555555555555", result.extractedSessionId)

        val byteResult = ContextCompressionDetector.detect(json.toByteArray(Charsets.UTF_8))
        assertEquals(ContextCompressionState.NONE, byteResult.state)
        assertEquals("11111111-2222-3333-4444-555555555555", byteResult.extractedSessionId)
    }

    @Test
    fun testCheckpointCompressionTaskDetection() {
        val json = """{"project":"aicode-consumers","requestId":"checkpoint/d9ca20f0-36b2-4b77-82dd-a5ec66dce628/1789441432644/6cca6bab-6f02-4e99-b48b-182887edab3c/312","request":{"contents":[{"role":"user","parts":[{"text":"Summarize the previous code review"}]}]},"model":"gemini-3.5-flash-lite","requestType":"checkpoint"}"""
        val result = ContextCompressionDetector.detect(json)
        assertEquals(ContextCompressionState.COMPRESSION_TASK, result.state)
        assertEquals("d9ca20f0-36b2-4b77-82dd-a5ec66dce628", result.extractedSessionId)

        val byteResult = ContextCompressionDetector.detect(json.toByteArray(Charsets.UTF_8))
        assertEquals(ContextCompressionState.COMPRESSION_TASK, byteResult.state)
        assertEquals("d9ca20f0-36b2-4b77-82dd-a5ec66dce628", byteResult.extractedSessionId)
    }

    @Test
    fun testTitleGenerationDetection() {
        val json = """{"project":"aicode-consumers","requestId":"checkpoint/47448f28-5634-43cf-8d4c-f06580836199","request":{"contents":[{"role":"user","parts":[{"text":"/git-commit-helper"}]}],"systemInstruction":{"role":"user","parts":[{"text":"You are a conversation title generator. Respond with ONLY a short conversation title."}]}},"model":"gemini-3.5-flash-lite","requestType":"checkpoint"}"""
        val result = ContextCompressionDetector.detect(json)
        assertEquals(ContextCompressionState.TITLE_GENERATION, result.state)

        val byteResult = ContextCompressionDetector.detect(json.toByteArray(Charsets.UTF_8))
        assertEquals(ContextCompressionState.TITLE_GENERATION, byteResult.state)
    }

    @Test
    fun testTerminalClassifierDetection() {
        val json = """{"project":"aicode-consumers","requestId":"chat/b3b91128-2dc9-41ad-8bad-151cdac106a1","request":{"contents":[{"role":"user","parts":[{"text":"Command: ./gradlew :shared:test\n\nThe output has not changed for 5s."}]}],"systemInstruction":{"role":"user","parts":[{"text":"You are a classifier that determines if a terminal command is actively waiting for the user to type something into stdin.\n\nAnswer YES only if the recent output contains an explicit prompt..."}]}},"model":"gemini-2.5-flash-lite","requestType":"chat"}"""
        val result = ContextCompressionDetector.detect(json)
        assertEquals(ContextCompressionState.TERMINAL_CLASSIFIER, result.state)
        assertEquals("b3b91128-2dc9-41ad-8bad-151cdac106a1", result.extractedSessionId)

        val byteResult = ContextCompressionDetector.detect(json.toByteArray(Charsets.UTF_8))
        assertEquals(ContextCompressionState.TERMINAL_CLASSIFIER, byteResult.state)
        assertEquals("b3b91128-2dc9-41ad-8bad-151cdac106a1", byteResult.extractedSessionId)
    }

    @Test
    fun testNormalChatMentioningCheckpointDoesNotFalsePositive() {
        // 关键防回归测试：普通对话或代码修改中提及 checkpoint 关键词时，绝不能被误判为压缩任务
        val json = """{"project":"aicode-consumers","requestId":"agent/9da0d046-0146-4080-9a33-e708cb963082/1789448606886/8ceed927/50","request":{"contents":[{"role":"user","parts":[{"text":"告诉我何时触发了压缩？比如 {{ CHECKPOINT 0 }} 相关的说明"}]},{"role":"model","parts":[{"text":"Checkpointer 会注入 {{ CHECKPOINT N }}"}]}]},"model":"gemini-3.8-flash"}"""
        val result = ContextCompressionDetector.detect(json)
        assertEquals(ContextCompressionState.NONE, result.state)
        val byteResult = ContextCompressionDetector.detect(json.toByteArray(Charsets.UTF_8))
        assertEquals(ContextCompressionState.NONE, byteResult.state)
        assertEquals("9da0d046-0146-4080-9a33-e708cb963082", byteResult.extractedSessionId)
    }

    @Test
    fun testWebSearchDetection() {
        val json = """{"project":"aicode-consumers","requestId":"search/7a9b1c2d-3e4f-5a6b-7c8d-9e0f1a2b3c4d","request":{"contents":[{"role":"user","parts":[{"text":"Devin swe2 kimi"}]}],"systemInstruction":{"role":"user","parts":[{"text":"You are a search engine bot. You will be given a query..."}]}},"model":"gemini-3.1-flash-lite","requestType":"search"}"""
        val result = ContextCompressionDetector.detect(json)
        assertEquals(ContextCompressionState.WEB_SEARCH, result.state)

        val byteResult = ContextCompressionDetector.detect(json.toByteArray(Charsets.UTF_8))
        assertEquals(ContextCompressionState.WEB_SEARCH, byteResult.state)
    }

    @Test
    fun testNormalChatMentioningWebSearchDoesNotFalsePositive() {
        // 关键防回归测试：普通对话或讨论中提及搜索机器人 prompt 时，绝不能被误判为联网搜索
        val json = """{"project":"aicode-consumers","requestId":"agent/60e96f3f-e588-454a-b1a6-97d1ff2809db/1789453826301/8ceed927-c72a-401b-a70d-b680f451f278/739","request":{"contents":[{"role":"user","parts":[{"text":"我们在讨论 You are a search engine bot. You will be given a query"}]}]},"model":"gemini-3.8-flash"}"""
        val result = ContextCompressionDetector.detect(json)
        assertEquals(ContextCompressionState.NONE, result.state)
        assertEquals("60e96f3f-e588-454a-b1a6-97d1ff2809db", result.extractedSessionId)

        val byteResult = ContextCompressionDetector.detect(json.toByteArray(Charsets.UTF_8))
        assertEquals(ContextCompressionState.NONE, byteResult.state)
        assertEquals("60e96f3f-e588-454a-b1a6-97d1ff2809db", byteResult.extractedSessionId)
    }

    @Test
    fun testNormalChatMentioningTerminalClassifierDoesNotFalsePositive() {
        // 关键防回归测试：普通对话或讨论中提及终端输入检测 prompt 时，绝不能被误判为终端分类器
        val json = """{"project":"aicode-consumers","requestId":"agent/60e96f3f-e588-454a-b1a6-97d1ff2809db/1789453826301/8ceed927-c72a-401b-a70d-b680f451f278/737","request":{"contents":[{"role":"user","parts":[{"text":"用户问：终端输入检测 具体指的是什么？为什么全是 终端输入检测。系统指令是 You are a classifier that determines if a terminal command is actively waiting for the user to type something into stdin."}]}]},"model":"gemini-3.8-flash"}"""
        val result = ContextCompressionDetector.detect(json)
        assertEquals(ContextCompressionState.NONE, result.state)
        assertEquals("60e96f3f-e588-454a-b1a6-97d1ff2809db", result.extractedSessionId)

        val byteResult = ContextCompressionDetector.detect(json.toByteArray(Charsets.UTF_8))
        assertEquals(ContextCompressionState.NONE, byteResult.state)
        assertEquals("60e96f3f-e588-454a-b1a6-97d1ff2809db", byteResult.extractedSessionId)
    }

    @Test
    fun testLooseWhitespaceRequestIdDetection() {
        val json = """{
          "project": "aicode-consumers",
          "requestId"  :  "agent/11111111-2222-3333-4444-555555555555/123/456/1",
          "request": {"contents": [{"role": "user", "parts": [{"text": "Hello"}]}]}
        }"""
        val result = ContextCompressionDetector.detect(json)
        assertEquals(ContextCompressionState.NONE, result.state)
        assertEquals("11111111-2222-3333-4444-555555555555", result.extractedSessionId)
    }

    @Test
    fun testUserPromptWithSearchEngineBotWithoutAuxiliaryPrefixReturnsNone() {
        val json = """{
          "project": "aicode-consumers",
          "request": {"contents": [{"role": "user", "parts": [{"text": "Why do people say You are a search engine bot in prompts?"}]}]}
        }"""
        val result = ContextCompressionDetector.detect(json)
        assertEquals(ContextCompressionState.NONE, result.state)
    }
}

