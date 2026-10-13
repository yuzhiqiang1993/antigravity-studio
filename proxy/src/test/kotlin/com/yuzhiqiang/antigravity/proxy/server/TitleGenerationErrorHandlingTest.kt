package com.yuzhiqiang.antigravity.proxy.server

import com.yuzhiqiang.antigravity.domain.model.ContextCompressionState
import com.yuzhiqiang.antigravity.proxy.activity.ContextCompressionDetector
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertTrue

class TitleGenerationErrorHandlingTest {

    @Test
    fun titleGenerationRequestIsCorrectlyDetectedAsAuxiliaryTask() {
        val titleGenBody = """{"project":"aicode-consumers","requestId":"checkpoint/47448f28-5634-43cf-8d4c-f06580836199","request":{"contents":[{"role":"user","parts":[{"text":"/git-commit-helper"}]}],"systemInstruction":{"role":"user","parts":[{"text":"You are a conversation title generator. Respond with ONLY a short conversation title."}]}},"model":"gemini-3.5-flash-lite","requestType":"checkpoint"}"""
        val detection = ContextCompressionDetector.detect(titleGenBody, "/v1internal:streamGenerateContent")
        assertEquals(ContextCompressionState.TITLE_GENERATION, detection.state)

        val isAuxiliaryTask = detection.state == ContextCompressionState.TITLE_GENERATION ||
                detection.state == ContextCompressionState.TERMINAL_CLASSIFIER
        assertTrue(isAuxiliaryTask, "标题生成必须被判定为辅助任务以防止报错文案被用作标题")
    }

    @Test
    fun terminalClassifierRequestIsCorrectlyDetectedAsAuxiliaryTask() {
        val terminalBody = """{"project":"aicode-consumers","requestId":"chat/b3b91128-2dc9-41ad-8bad-151cdac106a1","request":{"contents":[{"role":"user","parts":[{"text":"Command: ./gradlew :shared:test"}]}],"systemInstruction":{"role":"user","parts":[{"text":"You are a classifier that determines if a terminal command is actively waiting for the user to type something into stdin."}]}},"model":"gemini-2.5-flash-lite","requestType":"chat"}"""
        val detection = ContextCompressionDetector.detect(terminalBody, "/v1internal:streamGenerateContent")
        assertEquals(ContextCompressionState.TERMINAL_CLASSIFIER, detection.state)

        val isAuxiliaryTask = detection.state == ContextCompressionState.TITLE_GENERATION ||
                detection.state == ContextCompressionState.TERMINAL_CLASSIFIER
        assertTrue(isAuxiliaryTask, "终端分类器任务必须被判定为辅助任务")
    }
}
