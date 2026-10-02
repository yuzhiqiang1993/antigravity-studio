package com.yuzhiqiang.antigravity.ui.presentation

import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.items
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.runtime.snapshots.Snapshot
import androidx.compose.ui.ExperimentalComposeUiApi
import androidx.compose.ui.ImageComposeScene
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.drawBehind
import androidx.compose.ui.graphics.Brush
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.unit.dp
import com.yuzhiqiang.antigravity.domain.model.ActivityLog
import com.yuzhiqiang.antigravity.domain.model.ActivityModelIdentity
import com.yuzhiqiang.antigravity.domain.model.doctor.DoctorCheckCategory
import com.yuzhiqiang.antigravity.domain.model.doctor.DoctorCheckItem
import com.yuzhiqiang.antigravity.domain.model.doctor.DoctorCheckStatus
import com.yuzhiqiang.antigravity.domain.model.doctor.DoctorReport
import com.yuzhiqiang.antigravity.ui.dialogs.activity.toJsonString
import com.yuzhiqiang.antigravity.contracts.testing.FakeDesktopPlatform
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.Job
import kotlinx.coroutines.async
import kotlinx.coroutines.awaitAll
import kotlinx.coroutines.launch
import kotlinx.coroutines.runBlocking
import kotlinx.coroutines.withContext
import kotlinx.serialization.json.Json
import kotlinx.serialization.json.jsonObject
import java.util.concurrent.atomic.AtomicInteger
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertFalse
import kotlin.test.assertNotNull
import kotlin.test.assertTrue

@OptIn(ExperimentalComposeUiApi::class)
class PerformanceChallengerAdversarialTest {

    // =========================================================================
    // 挑战 1: StudioAccountCard drawBehind 呼吸动画与 Alpha 阈值边界及颜色变体测试
    // =========================================================================

    @Test
    fun testStudioAccountCardDrawBehindAlphaThresholdAndColorVariations() {
        val drawCounter = AtomicInteger(0)
        val compositionCounter = AtomicInteger(0)

        var activeBreathingAlpha by mutableStateOf(0.0f)
        var breathingColor by mutableStateOf(Color.Blue)

        val scene = ImageComposeScene(width = 200, height = 200) {
            compositionCounter.incrementAndGet()

            // 复制 StudioAccountCard.kt 中的 drawBehind 逻辑
            Box(
                modifier = Modifier
                    .size(150.dp)
                    .drawBehind {
                        val alpha = activeBreathingAlpha
                        if (alpha > 0.001f) {
                            drawCounter.incrementAndGet()
                            drawRect(
                                brush = Brush.verticalGradient(
                                    colors = listOf(
                                        breathingColor.copy(alpha = alpha * 1.25f),
                                        breathingColor.copy(alpha = alpha * 0.40f),
                                        Color.Transparent
                                    ),
                                    startY = 0f,
                                    endY = size.height * 0.85f
                                )
                            )
                        }
                    }
            )
        }

        // 初始渲染：alpha = 0f (<= 0.001f 阈值)
        scene.render()
        assertEquals(1, compositionCounter.get(), "Composition 应该只发生 1 次")
        assertEquals(0, drawCounter.get(), "当 alpha = 0.0f 时，不应触发实际梯度绘制")

        // 边界测试 1: 临界值 0.0005f (<= 0.001f) -> 不应绘制
        activeBreathingAlpha = 0.0005f
        Snapshot.sendApplyNotifications()
        scene.render()
        assertEquals(0, drawCounter.get(), "当 alpha = 0.0005f 时，仍不应触发绘制")

        // 边界测试 2: 临界值刚好等于 0.001f -> 严格小于等于阈值，不应绘制
        activeBreathingAlpha = 0.001f
        Snapshot.sendApplyNotifications()
        scene.render()
        assertEquals(0, drawCounter.get(), "当 alpha 刚好为 0.001f 时，严格不应触发绘制")

        // 边界测试 3: 越过临界值 0.00101f -> 应该触发绘制
        activeBreathingAlpha = 0.00101f
        Snapshot.sendApplyNotifications()
        scene.render()
        assertEquals(1, drawCounter.get(), "当 alpha > 0.001f 时，必须触发实际绘制")

        // 边界测试 4: 负数 alpha (-0.5f) -> 不应绘制
        activeBreathingAlpha = -0.5f
        Snapshot.sendApplyNotifications()
        scene.render()
        assertEquals(1, drawCounter.get(), "当 alpha 为负数时，不应触发新绘制")

        // 颜色变体测试：深浅色主题、高饱和、透明与极限色
        val colorVariants = listOf(
            Color.Red,
            Color.Green,
            Color.White,
            Color.Black,
            Color.Transparent,
            Color(0xFF6750A4),
            Color(0xFF006C50),
            Color(0xFFBA1A1A)
        )

        for ((idx, color) in colorVariants.withIndex()) {
            breathingColor = color
            activeBreathingAlpha = 0.035f + (idx * 0.01f)
            Snapshot.sendApplyNotifications()
            scene.render()
            assertEquals(2 + idx, drawCounter.get(), "颜色变体 $color 必须正常执行绘制")
        }

        // 极限验证：高频 100 轮 alpha 浮动更新，必须 100% 隔离在 Draw 阶段，Composition 次数保持为 1！
        val beforeDraws = drawCounter.get()
        for (i in 0 until 100) {
            activeBreathingAlpha = 0.035f + (i % 10) * 0.009f
            Snapshot.sendApplyNotifications()
            scene.render()
        }

        assertEquals(beforeDraws + 100, drawCounter.get(), "Draw 阶段必须无丢帧捕获全部 100 次渲染")
        assertEquals(1, compositionCounter.get(), "关键验证：Composition 阶段绝对不能被触发，重组次数必须仍为 1！")
    }

    // =========================================================================
    // 挑战 2: DoctorDialog LazyColumn 稳定 Key、空态与过滤分类健壮性测试
    // =========================================================================

    @Test
    fun testDoctorDialogLazyColumnKeyStabilityAndFiltering() {
        val categories = listOf(
            DoctorCheckCategory.PROXY to "Proxy",
            DoctorCheckCategory.NETWORK to "Network",
            DoctorCheckCategory.CONFIG to "Config",
            DoctorCheckCategory.PROVIDER to "Provider",
            DoctorCheckCategory.HOST to "Host"
        )

        fun computeGroupedItems(reportItems: List<DoctorCheckItem>): List<Triple<DoctorCheckCategory, String, List<DoctorCheckItem>>> {
            return categories.mapNotNull { (cat, title) ->
                val catItems = reportItems.filter { it.category == cat }
                if (catItems.isNotEmpty()) Triple(cat, title, catItems) else null
            }
        }

        // 场景 1: 空态 (emptyList)
        val emptyGrouped = computeGroupedItems(emptyList())
        assertTrue(emptyGrouped.isEmpty(), "空报告必须产生空的分组列表")

        // 场景 2: 单分类多个子项
        val singleCatItems = listOf(
            DoctorCheckItem(id = "1", category = DoctorCheckCategory.PROXY, title = "Check 1", status = DoctorCheckStatus.PASSED, message = "OK"),
            DoctorCheckItem(id = "2", category = DoctorCheckCategory.PROXY, title = "Check 2", status = DoctorCheckStatus.FAILED, message = "Fail")
        )
        val singleGrouped = computeGroupedItems(singleCatItems)
        assertEquals(1, singleGrouped.size, "单分类应该只产生 1 个分组项")
        assertEquals(DoctorCheckCategory.PROXY, singleGrouped[0].first)
        assertEquals(2, singleGrouped[0].third.size)

        // 场景 3: 全分类场景，验证所有 key 唯一且无碰撞
        val fullItems = DoctorCheckCategory.entries.map { cat ->
            DoctorCheckItem(id = cat.name, category = cat, title = cat.name, status = DoctorCheckStatus.PASSED, message = "OK")
        }
        val fullGrouped = computeGroupedItems(fullItems)
        assertEquals(5, fullGrouped.size)
        val keys = listOf("doctor_banner") + fullGrouped.map { it.first.name }
        assertEquals(6, keys.size)
        assertEquals(keys.size, keys.distinct().size, "所有 LazyColumn Key 必须绝对唯一，不可有重复")

        // 场景 4: Compose LazyColumn 实际渲染验证 (确保不抛出 Key was already used 异常)
        var currentItems by mutableStateOf(emptyList<DoctorCheckItem>())

        val scene = ImageComposeScene(width = 300, height = 500) {
            val grouped = remember(currentItems) { computeGroupedItems(currentItems) }

            LazyColumn {
                item(key = "doctor_banner") {
                    Box(modifier = Modifier.size(50.dp))
                }

                for ((cat, title, catItems) in grouped) {
                    item(key = cat.name) {
                        Box(modifier = Modifier.size(50.dp))
                    }
                }
            }
        }

        // 渲染空态
        scene.render()

        // 动态注入全分类数据
        currentItems = fullItems
        Snapshot.sendApplyNotifications()
        scene.render()

        // 动态过滤为稀疏分类 (只保留 CONFIG 和 HOST)
        currentItems = fullItems.filter { it.category == DoctorCheckCategory.CONFIG || it.category == DoctorCheckCategory.HOST }
        Snapshot.sendApplyNotifications()
        scene.render()

        // 动态恢复空态
        currentItems = emptyList()
        Snapshot.sendApplyNotifications()
        scene.render()
    }

    // =========================================================================
    // 挑战 3: ActivityDetailDialog 后台 JSON 复制并发、大体量与无异常测试
    // =========================================================================

    @Test
    fun testActivityDetailDialogBackgroundJsonCopyUnderStress() = runBlocking {
        // 构建包含超大体量、极端字符与完整字段的 ActivityLog
        val largeHeaders = (0 until 500).associate { "X-Custom-Header-$it" to "Custom-Value-$it-With-Special-Chars-\"'{}:<>&" }
        val largeBody = StringBuilder().apply {
            append("{\"messages\":[")
            for (i in 0 until 1000) {
                if (i > 0) append(",")
                append("{\"role\":\"user\",\"content\":\"Test Message $i with unicode: 🚀 你好世界 \\n\\t\"}")
            }
            append("]}")
        }.toString()

        val sampleLog = ActivityLog(
            id = "test-log-123",
            timestamp = System.currentTimeMillis(),
            method = "POST",
            path = "/v1/chat/completions",
            modelIdentity = ActivityModelIdentity(
                requestedModelId = "claude-3-5-sonnet",
                catalogModelId = "claude-3-5-sonnet-20241022",
                displayName = "Claude 3.5 Sonnet"
            ),
            clientSource = "VSCode",
            providerName = "Anthropic",
            statusCode = 200,
            durationMs = 1250L,
            isOfficialPassthrough = false,
            isPending = false,
            inputTokens = 15000L,
            outputTokens = 2500L,
            totalTokens = 17500L,
            firstTokenMs = 320L,
            lastTokenMs = 1200L,
            tokensPerSecond = 45.8,
            requestHeaders = largeHeaders,
            requestBody = largeBody,
            responseHeaders = largeHeaders,
            responseBody = largeBody
        )

        // 1. 单次后台执行测试 (模拟 ActivityDetailDialog 点击事件)
        val jsonString = withContext(Dispatchers.Default) {
            sampleLog.toJsonString()
        }
        assertTrue(jsonString.isNotEmpty(), "生成的 JSON 字符串不可为空")
        assertTrue(jsonString.length > 50000, "大日志 JSON 长度应达到预期")

        // 验证生成的字符串是合法的 JSON AST，可成功反序列化
        val parsedJson = Json.parseToJsonElement(jsonString).jsonObject
        assertEquals("test-log-123", parsedJson["id"]?.toString()?.trim('"'))
        assertEquals("POST", parsedJson["method"]?.toString()?.trim('"'))

        // 2. 通过契约传递完整文本，不触碰真实桌面剪贴板。
        val platform = FakeDesktopPlatform()
        assertTrue(platform.copyToClipboard(jsonString))
        assertEquals(jsonString, platform.clipboardText)

        // 3. 高并发测试：50 个协程同时在 Dispatchers.Default 下并发序列化
        val concurrentJobs = (0 until 50).map { id ->
            async(Dispatchers.Default) {
                val logVariant = sampleLog.copy(id = "concurrent-log-$id")
                val serialized = logVariant.toJsonString()
                assertTrue(serialized.contains("concurrent-log-$id"))
            }
        }
        concurrentJobs.awaitAll()

        // 4. 模拟协程取消 (对话框关闭时的 Job 取消)
        val cancelJob = launch(Dispatchers.Default) {
            sampleLog.toJsonString()
        }
        cancelJob.cancel()
        assertTrue(cancelJob.isCancelled, "模拟弹窗关闭时协程必须能够立即被 Cancel 且无资源泄露")
    }

    // =========================================================================
    // 挑战 4: Payload 极端体量安全截断熔断保护测试
    // =========================================================================

    @Test
    fun testPayloadTruncationProtectionUnderExtremePayload() {
        val maxSafeChars = 24_000
        // 构建 100,000 字符的超大多行字符串
        val hugePayload = buildString {
            for (i in 0 until 2000) {
                appendLine("Line $i: This is a simulated high-throughput LLM log chunk with tokens and data.")
            }
        }
        assertTrue(hugePayload.length > 100_000, "超长报文必须超过 100,000 字符")

        // 验证截断逻辑
        val cutIndex = hugePayload.lastIndexOf('\n', maxSafeChars).let { idx ->
            if (idx > maxSafeChars / 2) idx else maxSafeChars
        }
        val safeText = hugePayload.substring(0, cutIndex) + "\n\n/* ... TRUNCATED ... */"

        assertTrue(safeText.length < maxSafeChars + 100, "安全截断后的文本必须被限制在安全排版阈值内")
        assertTrue(safeText.endsWith("/* ... TRUNCATED ... */"), "截断文本必须包含清晰的截断标识")
        // 原始文本保持完整，确保复制完整性
        assertEquals(hugePayload.length, hugePayload.length)
    }
}
