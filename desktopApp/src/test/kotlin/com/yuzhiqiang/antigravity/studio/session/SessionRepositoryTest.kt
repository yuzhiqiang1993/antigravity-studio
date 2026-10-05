package com.yuzhiqiang.antigravity.studio.session

import com.yuzhiqiang.antigravity.core.concurrency.DefaultAppDispatchers
import com.yuzhiqiang.antigravity.host.session.repository.SessionRepositoryImpl
import com.yuzhiqiang.antigravity.host.session.source.CliHistoryReader
import com.yuzhiqiang.antigravity.host.session.source.SessionTitleGenerator
import com.yuzhiqiang.antigravity.domain.model.session.WorkspacePathUtils
import com.yuzhiqiang.antigravity.proxy.activity.ClientSourceDetector
import com.yuzhiqiang.antigravity.domain.model.session.SessionSourceType
import com.yuzhiqiang.antigravity.domain.model.session.displayName
import kotlinx.coroutines.cancel
import kotlinx.coroutines.flow.first
import kotlinx.coroutines.launch
import kotlinx.coroutines.runBlocking
import java.io.File
import java.sql.DriverManager
import kotlin.test.*

class SessionRepositoryTest {

    private lateinit var tempUserHome: File

    @BeforeTest
    fun setup() {
        val parent = File("build/test-fixtures").apply { mkdirs() }
        tempUserHome = java.nio.file.Files.createTempDirectory(parent.toPath(), "studio-session-").toFile()
    }

    @AfterTest
    fun tearDown() {
        tempUserHome.deleteRecursively()
    }

    private fun repository() = SessionRepositoryImpl(
        dispatchers = DefaultAppDispatchers(),
        customUserHome = tempUserHome
    )

    private fun createSession(
        id: String,
        title: String? = null,
        rootName: String = "antigravity-ide"
    ): File {
        val root = File(tempUserHome, ".gemini/$rootName")
        File(root, "conversations").apply { mkdirs() }.resolve("$id.db").writeText("sqlite-stub")
        return File(root, "brain/$id").apply {
            mkdirs()
            title?.let { resolve("task.md").writeText("# $it") }
        }
    }

    @Test
    fun testSyncAndManageSessions() {
        runBlocking {
            val id1 = "session-1111-2222-3333"
            val id2 = "session-4444-5555-6666"

            val session1Brain = createSession(id1)
            File(session1Brain, "task.md").writeText("# 重构网络模块设计方案\n详细计划...")
            createSession(id2, "修复会话列表滚动卡顿Bug")

            val repository = repository()

            // 1. 同步扫描测试
            val syncResult = repository.syncSessions(force = true)
            assertTrue(syncResult.isSuccess)
            assertEquals(2, syncResult.getOrNull())

            val sessions = repository.sessionsFlow.first()
            assertEquals(2, sessions.size)
            val s1 = sessions.find { it.id == id1 }
            val s2 = sessions.find { it.id == id2 }
            assertNotNull(s1)
            assertNotNull(s2)
            assertEquals("重构网络模块设计方案", s1.title)
            assertEquals("修复会话列表滚动卡顿Bug", s2.title)

            // 2. 搜索测试
            val searchResults = repository.searchContent("网络模块").getOrThrow()
            assertEquals(1, searchResults.size)
            assertEquals(id1, searchResults.first().sessionId)

            // 3. 置顶测试
            val pinResult = repository.togglePin(id2)
            assertTrue(pinResult.isSuccess)
            val afterPin = repository.sessionsFlow.first()
            assertTrue(afterPin.first().isPinned)
            assertEquals(id2, afterPin.first().id)

            // 4. 重命名测试
            val renameResult = repository.renameSession(id1, "全新的网络架构重构")
            assertTrue(renameResult.isSuccess)
            val afterRename = repository.sessionsFlow.first()
            assertEquals("全新的网络架构重构", afterRename.find { it.id == id1 }?.title)

            // 5. 工作区迁移测试
            val moveResult = repository.moveSessionWorkspace(id2, "/new/workspace/path")
            assertTrue(moveResult.isSuccess)
            val afterMove = repository.sessionsFlow.first()
            assertEquals("/new/workspace/path", afterMove.find { it.id == id2 }?.workspacePath)

            // 6. 删除测试
            val deleteResult = repository.deleteSessions(listOf(id1))
            assertTrue(deleteResult.isSuccess)
            assertEquals(listOf(id1), deleteResult.getOrNull())
            val afterDelete = repository.sessionsFlow.first()
            assertEquals(1, afterDelete.size)
            assertEquals(id2, afterDelete.first().id)
        }
    }

    @Test
    fun testSessionTitleGenerator() {
        val rawPrompt1 = "<USER_REQUEST>\n/boost 优化网络连接超时与断线重试策略\n详细描述...\n</USER_REQUEST>"
        val cleaned1 = SessionTitleGenerator.cleanRawPrompt(rawPrompt1)
        assertEquals("优化网络连接超时与断线重试策略", cleaned1)

        val rawPrompt2 = "<USER_REQUEST>\n/teamwork-preview 仔细分析cockpit 插件中关于会话管理模块的代码和实现\n</USER_REQUEST>"
        val cleaned2 = SessionTitleGenerator.cleanRawPrompt(rawPrompt2)
        assertEquals("仔细分析cockpit 插件中关于会话管理模块的代码和实现", cleaned2)

        // 验证 trivial words 识别
        val testFile = File(tempUserHome, "test_transcript.jsonl")
        testFile.writeText(
            """
            {"type":"USER_INPUT","content":"<USER_REQUEST>\n继续\n</USER_REQUEST>"}
            {"type":"USER_INPUT","content":"<USER_REQUEST>\n好的\n</USER_REQUEST>"}
            {"type":"USER_INPUT","content":"<USER_REQUEST>\n/boost 深度重构会话管理架构并对齐插件能力\n</USER_REQUEST>"}
            """.trimIndent()
        )
        val extracted = SessionTitleGenerator.generateTitle(
            transcriptFile = testFile,
            taskFile = null,
            cliHistoryFile = null,
            sessionId = "test-session-id"
        )
        assertEquals("深度重构会话管理架构并对齐插件能力", extracted)
    }

    @Test
    fun testCustomMetaCustomTitleCompatibility() {
        runBlocking {
            val sessionId1 = "session-custom-title-1"
            val sessionId2 = "session-custom-title-2"

            val brain1 = createSession(sessionId1)
            File(brain1, "custom-meta.json").writeText("""{"customTitle": "来自Cockpit的标题"}""")

            val brain2 = createSession(sessionId2)
            File(brain2, "custom-meta.json").writeText("""{"title": "来自旧版Studio的标题"}""")

            val repository = repository()
            repository.syncSessions(force = true)
            val sessions = repository.sessionsFlow.first()

            val s1 = sessions.find { it.id == sessionId1 }
            val s2 = sessions.find { it.id == sessionId2 }
            assertNotNull(s1)
            assertNotNull(s2)
            assertEquals("来自Cockpit的标题", s1.title)
            assertEquals("来自旧版Studio的标题", s2.title)

            // 测试写入时同时双写 customTitle 与 title
            val renameResult = repository.renameSession(sessionId1, "新修改的双写标题")
            assertTrue(renameResult.isSuccess)
            val metaContent = File(brain1, "custom-meta.json").readText()
            assertTrue(metaContent.contains("\"customTitle\":\"新修改的双写标题\"") || metaContent.contains("\"customTitle\": \"新修改的双写标题\""))
            assertTrue(metaContent.contains("\"title\":\"新修改的双写标题\"") || metaContent.contains("\"title\": \"新修改的双写标题\""))
        }
    }

    @Test
    fun testCliHistoryTimestampSecondsConversion() {
        val historyFile = File(tempUserHome, "history.jsonl")
        historyFile.writeText(
            """
            {"conversationId":"cli-sec-1","display":"测试秒级时间戳","timestamp":1718000000}
            {"conversationId":"cli-ms-2","display":"测试毫秒级时间戳","timestamp":1718000000123}
            {"conversationId":"cli-zero-3","display":"测试零时间戳","timestamp":0}
            """.trimIndent()
        )

        val histories = CliHistoryReader.readHistory(historyFile)
        assertEquals(3, histories.size)

        val secItem = histories["cli-sec-1"]
        assertNotNull(secItem)
        assertEquals(1718000000000L, secItem.timestampMillis)

        val msItem = histories["cli-ms-2"]
        assertNotNull(msItem)
        assertEquals(1718000000123L, msItem.timestampMillis)

        val zeroItem = histories["cli-zero-3"]
        assertNotNull(zeroItem)
        assertTrue(zeroItem.timestampMillis > 0L)
    }

    @Test
    fun testCliHistoryTitleProgressionAndSlashHandling() {
        val historyFile = File(tempUserHome, "history.jsonl")
        historyFile.writeText(
            """
            {"conversationId":"cli-prog-1","display":"/boost","type":"slash_command","timestamp":1718000000}
            {"conversationId":"cli-prog-1","display":"帮我重构网络模块","type":"user_input","timestamp":1718000005}
            {"conversationId":"cli-prog-1","display":"/clear","type":"slash_command","timestamp":1718000010}
            """.trimIndent()
        )

        val histories = CliHistoryReader.readHistory(historyFile)
        val item = histories["cli-prog-1"]
        assertNotNull(item)
        assertEquals("帮我重构网络模块", item.title)
        assertEquals(1, item.stepCount)
        assertEquals(1718000010000L, item.timestampMillis)
    }

    @Test
    fun testCliZeroStepSessionFiltered() {
        runBlocking {
            val cliDir = File(tempUserHome, ".gemini/antigravity-cli").apply { mkdirs() }
            val historyFile = File(cliDir, "history.jsonl")
            historyFile.writeText(
                """
                {"conversationId":"cli-zero-session","display":"/exit","type":"slash_command","timestamp":1718000000}
                {"conversationId":"cli-valid-session","display":"实质性研发指令","type":"user_input","timestamp":1718000005}
                """.trimIndent()
            )

            val repository = repository()
            repository.syncSessions(force = true)
            val sessions = repository.sessionsFlow.first()

            assertNull(sessions.find { it.id == "cli-zero-session" }, "0 步 CLI 会话必须被过滤")
            assertNotNull(sessions.find { it.id == "cli-valid-session" }, "有效 CLI 会话必须保留")
        }
    }

    @Test
    fun testDbStepCountFallbackWhenTranscriptMissing() {
        runBlocking {
            val ideDir = File(tempUserHome, ".gemini/antigravity-ide")
            val convoDir = File(ideDir, "conversations").apply { mkdirs() }
            val sessionId = "session-sqlite-fallback"
            val dbFile = File(convoDir, "$sessionId.db")

            // 创建真实的 SQLite 数据库并插入 steps 记录
            DriverManager.getConnection("jdbc:sqlite:${dbFile.absolutePath}").use { conn ->
                conn.createStatement().use { stmt ->
                    stmt.execute("CREATE TABLE steps (idx INTEGER PRIMARY KEY, step_type INTEGER, status TEXT);")
                    // step_type 14 代表 USER_INPUT
                    stmt.execute("INSERT INTO steps (idx, step_type, status) VALUES (1, 14, 'DONE');")
                    stmt.execute("INSERT INTO steps (idx, step_type, status) VALUES (2, 1, 'DONE');")
                    stmt.execute("INSERT INTO steps (idx, step_type, status) VALUES (3, 14, 'DONE');")
                    stmt.execute("INSERT INTO steps (idx, step_type, status) VALUES (4, 14, 'DONE');")
                }
            }

            val repository = repository()
            repository.syncSessions(force = true)
            val sessions = repository.sessionsFlow.first()
            val session = sessions.find { it.id == sessionId }
            assertNotNull(session)
            assertEquals(3, session.stepCount, "当转录日志缺失时应通过 SQLite steps 表统计 step_type=14 的用户步数")
        }
    }

    @Test
    fun testWorkspacePathSanitization() {
        // 1. 包含加号的路径不应被 URLDecoder 误转为空格
        val cppPath = "file:///Users/fixture/workspace/C++_Project"
        val sanitizedCpp = WorkspacePathUtils.sanitizeWorkspacePath(cppPath)
        assertEquals("/Users/fixture/workspace/C++_Project", sanitizedCpp)

        // 2. Windows 盘符前导斜杠清理
        val winPath = "file:///C:/Users/fixture/project/"
        val sanitizedWin = WorkspacePathUtils.sanitizeWorkspacePath(winPath)
        assertEquals("C:/Users/fixture/project", sanitizedWin)

        // 3. 远程协议加号保留
        val remoteUri = "vscode-remote://ssh-remote+myserver.com/home/user/project"
        val sanitizedRemote = WorkspacePathUtils.sanitizeWorkspacePath(remoteUri)
        assertEquals("vscode-remote://ssh-remote+myserver.com/home/user/project", sanitizedRemote)

        // 4. localhost 前缀清理
        val localhostUri = "file://localhost/Users/fixture/repo"
        val sanitizedLocalhost = WorkspacePathUtils.sanitizeWorkspacePath(localhostUri)
        assertEquals("/Users/fixture/repo", sanitizedLocalhost)

        // 5. 分组 Key 归一化（抹平盘符大小写）
        val keyLower = WorkspacePathUtils.normalizeWorkspaceKey("c:/Users/Project")
        val keyUpper = WorkspacePathUtils.normalizeWorkspaceKey("C:/Users/Project/")
        assertEquals("c:/Users/Project", keyLower)
        assertEquals("c:/Users/Project", keyUpper)
    }

    @Test
    fun testSessionTitleGeneratorWithLowerAndCamelCaseTags() {
        val prompt = """
            <user_information>
            The USER's OS version is mac.
            </user_information>
            <Identity>
            You are a senior engineer.
            </Identity>
            <system_instruction>
            Follow all instructions.
            </system_instruction>
            <USER_REQUEST>
            请优化跨进程通信与长连接心跳保活机制
            </USER_REQUEST>
        """.trimIndent()

        val cleaned = SessionTitleGenerator.cleanRawPrompt(prompt)
        assertEquals("请优化跨进程通信与长连接心跳保活机制", cleaned)
    }

    @Test
    fun testSessionTitleGeneratorShortSentenceNotTruncated() {
        val input1 = "你好！请帮我重构网络模块"
        val title1 = SessionTitleGenerator.formatCleanTitle(input1)
        assertEquals("请帮我重构网络模块", title1)

        val input2 = "你好！重构网络"
        val title2 = SessionTitleGenerator.formatCleanTitle(input2)
        assertEquals("你好！重构网络", title2)
    }

    @Test
    fun testSessionTitleGeneratorUnclosedUserRequestAndArbitraryTagsAndEmptyFallback() {
        // 1. 单纯的裸标签 <USER_REQUEST> 应被清洗为空字符串
        val bareTag = "<USER_REQUEST>"
        val cleanedBare = SessionTitleGenerator.cleanRawPrompt(bareTag)
        assertEquals("", cleanedBare)
        val formattedBare = SessionTitleGenerator.formatCleanTitle(cleanedBare)
        val fallbackBare = formattedBare.ifBlank { "研发任务 9e37ac21" }
        assertEquals("研发任务 9e37ac21", fallbackBare)

        // 2. 未闭合的 <USER_REQUEST> 伴随前置标签与任务前缀
        val unclosedPrompt = """
            <context>
            一些上下文
            </context>
            <USER_REQUEST>
            **Task**: 优化会话管理模块的交互细节
        """.trimIndent()
        val cleanedUnclosed = SessionTitleGenerator.cleanRawPrompt(unclosedPrompt)
        assertEquals("优化会话管理模块的交互细节", cleanedUnclosed)

        // 3. 中文任务前缀清洗
        val taskPrompt = "任务：全面统一 Studio 偶数网格规范"
        val cleanedTask = SessionTitleGenerator.cleanRawPrompt(taskPrompt)
        assertEquals("全面统一 Studio 偶数网格规范", cleanedTask)
    }

    @Test
    fun testDeleteCleansResidualStateAndDoesNotReviveAsAbnormal() {
        runBlocking {
            val ideDir = File(tempUserHome, ".gemini/antigravity-ide")
            val convoDir = File(ideDir, "conversations").apply { mkdirs() }
            val brainDir = File(ideDir, "brain").apply { mkdirs() }

            val sessionId = "session-to-delete-perm"
            File(convoDir, "$sessionId.db").writeText("fake sqlite db")
            val brain = File(brainDir, sessionId).apply { mkdirs() }
            File(brain, "task.md").writeText("# 待删除任务")

            val repository = repository()

            repository.syncSessions(force = true)
            val before = repository.sessionsFlow.first()
            assertNotNull(before.find { it.id == sessionId })

            // 执行删除
            val deleteResult = repository.deleteSessions(listOf(sessionId))
            assertTrue(deleteResult.isSuccess)
            assertEquals(listOf(sessionId), deleteResult.getOrNull())

            // 再次强制刷新扫描，验证绝不会作为 isAbnormal 异常会话死灰复燃
            val syncAgain = repository.syncSessions(force = true)
            assertTrue(syncAgain.isSuccess)
            val after = repository.sessionsFlow.first()
            assertNull(after.find { it.id == sessionId }, "已删除会话在重新扫描后绝不能以异常会话形式复活")
        }
    }

    @Test
    fun testSessionAiTitleServiceLocalSemanticRefinement() {
        val aiService = com.yuzhiqiang.antigravity.data.session.title.SessionAiTitleService()

        // 1. 验证长错误堆栈智能定位核心类名
        val errorContext = """
            在运行 /Users/fixture/workspace/personal/antigravity-studio 项目期间，出现了下面的提示：
                | Resolved 'dirty' @Composable scopes within 3.099250ms
                |     - com.yuzhiqiang.antigravity.data.quota.QuotaFetchService.${'$'}chr${'$'}clinit (1)
            请仔细分析一下原因
        """.trimIndent()
        val refinedError = aiService.localSemanticRefine(errorContext, "分析代码报错原因", "session-err-1")
        assertTrue(refinedError.contains("QuotaFetchService"), "必须智能提取核心类名 QuotaFetchService: $refinedError")

        // 2. 原标题已准确表达诉求时应保留，避免为制造差异而丢失原意。
        val sameTitleContext = "重构会话管理模块设计与实现"
        val refinedDiff = aiService.localSemanticRefine(sameTitleContext, "重构会话管理模块设计与实现", "session-diff-1")
        assertEquals(sameTitleContext, refinedDiff, "准确的原标题应保留真实诉求")

        // 3. 验证 UI 文案调整类需求提炼
        val uiContext = "这里的 UI 文案调整一下，改成：输入，输出，缓存"
        val refinedUi = aiService.localSemanticRefine(uiContext, "旧会话标题", "session-ui-1")
        assertTrue(refinedUi.contains("UI 文案"), "必须准确提炼出 UI 文案调整意图: $refinedUi")
    }

    @Test
    fun testSessionAiTitleServiceLlmResponseParsing() {
        val aiService = com.yuzhiqiang.antigravity.data.session.title.SessionAiTitleService()

        // 1. 标准单 JSON 响应测试
        val standardJson = """
            {
                "candidates": [
                    {
                        "content": {
                            "role": "model",
                            "parts": [
                                { "text": "重构会话标题生成模型路由与评分机制" }
                            ]
                        }
                    }
                ]
            }
        """.trimIndent()
        val parsedStandard = aiService.parseLlmTitleResponse(standardJson)
        assertEquals("重构会话标题生成模型路由与评分机制", parsedStandard)

        // 2. 带 Thought 思考过程的流式数组响应（验证 Thought 块被严格剔除）
        val thoughtAndTextJsonArray = """
            [
                {
                    "candidates": [
                        {
                            "content": {
                                "parts": [
                                    { "text": "I should summarize this into a concise Chinese title.", "thought": true }
                                ]
                            }
                        }
                    ]
                },
                {
                    "candidates": [
                        {
                            "content": {
                                "parts": [
                                    { "text": "最终标题：修复会话删除持久化多进程冲突" }
                                ]
                            }
                        }
                    ]
                }
            ]
        """.trimIndent()
        val parsedWithThought = aiService.parseLlmTitleResponse(thoughtAndTextJsonArray)
        assertEquals("修复会话删除持久化多进程冲突", parsedWithThought)

        // 3. SSE 流式响应测试（data: 前缀与 Markdown 格式清洗）
        val sseResponse = """
            data: {"candidates":[{"content":{"parts":[{"text":"## 建议标题：\n\"排查账号探测并发超时故障\""}]}}]}
            data: [DONE]
        """.trimIndent()
        val parsedSse = aiService.parseLlmTitleResponse(sseResponse)
        assertEquals("排查账号探测并发超时故障", parsedSse)
    }

    @Test
    fun testScanSessionsFiltersOutSubagents() {
        runBlocking {
            val appDir = File(tempUserHome, ".gemini/antigravity")
            val convoDir = File(appDir, "conversations").apply { mkdirs() }
            val brainDir = File(appDir, "brain").apply { mkdirs() }

            val mainId = "session-main-1111"
            val subagentId1 = "session-subagent-2222"
            val subagentId2 = "session-subagent-3333"

            // 1. 创建主会话
            File(convoDir, "$mainId.db").writeText("fake main db")
            val mainBrain = File(brainDir, mainId).apply { mkdirs() }
            File(mainBrain, "task.md").writeText("# 主任务会话")

            // 2. 创建子会话 1：通过 transcript 带有子代理系统指令特征
            File(convoDir, "$subagentId1.db").writeText("fake sub db 1")
            val subBrain1 = File(brainDir, "$subagentId1/.system_generated/logs").apply { mkdirs() }
            File(subBrain1, "transcript.jsonl").writeText(
                """
                    {"type":"USER_INPUT","content":"<USER_REQUEST>**Task**: 调研子任务\n**Additional Context**: 上下文</USER_REQUEST>"}
                    {"type":"SYSTEM_MESSAGE","content":"When using the send_message tool to reply to your parent"}
                """.trimIndent()
            )

            // 3. 创建子会话 2：通过 custom-meta.json 标记 isSubagent
            File(convoDir, "$subagentId2.db").writeText("fake sub db 2")
            val subBrain2 = File(brainDir, subagentId2).apply { mkdirs() }
            File(subBrain2, "custom-meta.json").writeText("""{"isSubagent": true, "title": "子任务2"}""")

            val repository = repository()

            val syncResult = repository.syncSessions(force = true)
            assertTrue(syncResult.isSuccess)

            val sessions = repository.sessionsFlow.first()
            assertEquals(1, sessions.size, "必须只展示主会话，彻底过滤子代理会话")
            assertEquals(mainId, sessions.first().id)
            assertEquals("主任务会话", sessions.first().title)
            assertNull(sessions.find { it.id == subagentId1 }, "带子代理特征的会话绝不能展示在主列表中")
            assertNull(sessions.find { it.id == subagentId2 }, "带 isSubagent 标记的会话绝不能展示在主列表中")
        }
    }

    @Test
    fun testCancellationExceptionRethrownInSyncSessions() {
        runBlocking {
            val repository = repository()
            val job = launch {
                cancel()
                repository.syncSessions(force = true)
            }
            job.join()
            assertTrue(job.isCancelled, "协程被取消后必须维持 cancelled 状态，绝不能被吞噬为普通失败")
        }
    }

    @Test
    fun testPhysicalDeleteSuccessWritesTombstoneAndCleansFiles() {
        runBlocking {
            val ideDir = File(tempUserHome, ".gemini/antigravity-ide")
            val convoDir = File(ideDir, "conversations").apply { mkdirs() }
            val id = "session-physical-del-test"
            val dbFile = File(convoDir, "$id.db").apply { writeText("dummy content") }
            assertTrue(dbFile.exists())

            val repository = repository()
            repository.syncSessions(force = true)

            val delResult = repository.deleteSessions(listOf(id))
            assertTrue(delResult.isSuccess)
            assertEquals(listOf(id), delResult.getOrNull())
            assertFalse(dbFile.exists(), "物理数据库文件必须已被彻底清理")

            val tombstoneFile = File(ideDir, ".trash/deleted_sessions.txt")
            assertTrue(tombstoneFile.exists(), "物理删除成功后必须记录墓碑")
            assertTrue(tombstoneFile.readText().contains(id))
        }
    }

    @Test
    fun testHeadTailDualProbeLargeTranscriptAccuracy() {
        val transcriptDir = File(tempUserHome, "transcript_dual_probe_test").apply { mkdirs() }
        val testFile = File(transcriptDir, "large_transcript.jsonl")

        // 构造一个超过 128KB 的长会话日志文件
        testFile.bufferedWriter().use { writer ->
            // 首行：Day 1 首问与初始时间
            writer.write("""{"type":"USER_INPUT","created_at":"2026-08-01T10:00:00Z","content":"如何设计高并发网络连接池与连接复用机制？"}""" + "\n")
            // 中间填充数百行长日志，使其体积超过 150KB
            val paddingContent = "A".repeat(400)
            for (i in 1..400) {
                writer.write("""{"type":"PLANNER_RESPONSE","created_at":"2026-08-01T10:01:00Z","content":"$paddingContent","step":$i}""" + "\n")
            }
            // 尾行：Day 5 最新交互时间
            writer.write("""{"type":"USER_INPUT","created_at":"2026-08-05T18:30:00Z","content":"已完成压测，请总结最终结论"}""" + "\n")
        }
        assertTrue(testFile.length() > 128 * 1024L, "测试文件体积必须超过 128KB 触发双向探测")

        val summary = com.yuzhiqiang.antigravity.host.session.source.TranscriptMetadataReader.readTranscript(testFile)
        assertNotNull(summary)
        assertTrue(summary.title.contains("如何设计高并发网络连接池"), "标题必须从头部精准提取首条用户请求")
        val expectedLatestEpoch = java.time.Instant.parse("2026-08-05T18:30:00Z").toEpochMilli()
        assertEquals(expectedLatestEpoch, summary.lastTimestampMillis, "大文件末尾最新交互时间戳必须被尾部逆向探测精准捕获，绝不能停滞在头部时间")
        assertTrue(summary.stepCount >= 2, "步数统计必须包含首尾的 USER_INPUT")
    }

    @Test
    fun testConcurrentMetaUpdateConsistency() {
        runBlocking {
            val ideDir = File(tempUserHome, ".gemini/antigravity-ide").apply { mkdirs() }
            val ds = com.yuzhiqiang.antigravity.host.session.source.SessionDataSource(
                sourceType = SessionSourceType.IDE,
                rootDir = ideDir
            )
            val sessionId = "concurrent-meta-test-id"

            // 并发启动 20 个协程执行改名与置顶切换
            val jobs = (1..20).map { i ->
                launch(kotlinx.coroutines.Dispatchers.Default) {
                    if (i % 2 == 0) {
                        ds.renameSession(sessionId, "Title $i")
                    } else {
                        ds.togglePin(sessionId)
                    }
                }
            }
            jobs.forEach { it.join() }

            val metaFile = File(ideDir, "brain/$sessionId/custom-meta.json")
            assertTrue(metaFile.exists(), "并发写入后 custom-meta.json 必须完整存在")
            val content = metaFile.readText()
            assertTrue(content.contains("updatedAt"), "元数据必须包含 updatedAt 字段且 JSON 格式有效")
        }
    }

    @Test
    fun testVsCodeExtensionSessionOperations() {
        runBlocking {
            val appDir = File(tempUserHome, ".gemini/antigravity")
            val convoDir = File(appDir, "conversations").apply { mkdirs() }
            val brainDir = File(appDir, "brain").apply { mkdirs() }

            val vsCodeSessionId = "vscode-ext-session-1234-5678"
            File(convoDir, "$vsCodeSessionId.db").writeText("fake sqlite db")
            val sessionBrain = File(brainDir, vsCodeSessionId).apply { mkdirs() }
            File(sessionBrain, "task.md").writeText("# VS Code 扩展任务")
            val logsDir = File(sessionBrain, ".system_generated/logs").apply { mkdirs() }
            File(logsDir, "transcript.jsonl").writeText("""{"type":"USER_INPUT","created_at":"2026-09-19T10:00:00Z","content":"如何重命名会话？"}""" + "\n")

            val repository = repository()

            val syncResult = repository.syncSessions(force = true)
            assertTrue(syncResult.isSuccess)

            // 模拟将该会话标记为 VSCODE 来源（例如前端显示的 Plugin）
            val flowField = SessionRepositoryImpl::class.java.getDeclaredField("_sessionsFlow").apply { isAccessible = true }
            @Suppress("UNCHECKED_CAST")
            val stateFlow = flowField.get(repository) as kotlinx.coroutines.flow.MutableStateFlow<List<com.yuzhiqiang.antigravity.domain.model.session.SessionSummary>>
            stateFlow.value = stateFlow.value.map { it.copy(sourceType = SessionSourceType.VSCODE) }

            val session = repository.sessionsFlow.first().find { it.id == vsCodeSessionId }
            assertNotNull(session)
            assertEquals(SessionSourceType.VSCODE, session.sourceType)

            // 1. 测试 VSCODE 来源重命名（不得抛出“未找到数据源”）
            val renameResult = repository.renameSession(vsCodeSessionId, "重命名后的 VS Code 会话")
            assertTrue(renameResult.isSuccess, "VSCODE 会话重命名必须成功")
            assertEquals("重命名后的 VS Code 会话", repository.sessionsFlow.first().find { it.id == vsCodeSessionId }?.title)

            // 2. 测试切换置顶
            val pinResult = repository.togglePin(vsCodeSessionId)
            assertTrue(pinResult.isSuccess, "VSCODE 会话置顶切换必须成功")

            // 3. 测试迁移工作区
            val moveResult = repository.moveSessionWorkspace(vsCodeSessionId, "/new/vscode/workspace")
            assertTrue(moveResult.isSuccess, "VSCODE 会话迁移工作区必须成功")

            // 4. 测试加载详情
            val detailResult = repository.getSessionDetail(vsCodeSessionId)
            assertTrue(detailResult.isSuccess, "VSCODE 会话详情加载必须成功")

            // 5. 测试删除会话
            val deleteResult = repository.deleteSessions(listOf(vsCodeSessionId))
            assertTrue(deleteResult.isSuccess, "VSCODE 会话删除必须成功")
        }
    }

    @Test
    fun testClientSourceDetectionAndFallback() = runBlocking {
        data class SourceCase(
            val id: String,
            val source: SessionSourceType = SessionSourceType.STANDALONE_APP,
            val proxyClient: String? = null,
            val metadata: String? = null,
            val checkDisplayName: Boolean = true
        )
        val cases = listOf(
            SourceCase("app-session-1111", proxyClient = "Antigravity 2.0"),
            SourceCase("cli-session-2222", SessionSourceType.CLI, "Antigravity CLI"),
            SourceCase("app-session-3333", proxyClient = "Unknown Client"),
            SourceCase("app-session-4444", metadata = """{"hostClient": "invalid_corrupted_type"}""", checkDisplayName = false),
            SourceCase("app-session-5555", metadata = """{"hostClient": "IDE", "hostDetail": "Antigravity IDE"}"""),
            SourceCase("cli-session-6666", SessionSourceType.CLI, "Antigravity IDE"),
            SourceCase("app-session-7777", proxyClient = "Antigravity IDE")
        )
        try {
            cases.forEach { case ->
                val rootName = if (case.source == SessionSourceType.CLI) "antigravity-cli" else "antigravity"
                val brain = createSession(case.id, "Source detection task", rootName)
                case.metadata?.let { File(brain, "custom-meta.json").writeText(it) }
                case.proxyClient?.let { ClientSourceDetector.rememberSessionSource(case.id, it) }
                if (case.source == SessionSourceType.CLI) {
                    File(tempUserHome, ".gemini/$rootName/history.jsonl").appendText(
                        """{"conversationId":"${case.id}","display":"CLI 任务","type":"user_input","timestamp":${System.currentTimeMillis()}}""" + "\n"
                    )
                }
            }

            val repository = repository()
            assertTrue(repository.syncSessions(force = true).isSuccess)
            val sessions = repository.sessionsFlow.first()
            cases.forEach { case ->
                val session = assertNotNull(sessions.find { it.id == case.id }, case.id)
                assertEquals(case.source, session.sourceType, case.id)
                if (case.checkDisplayName) {
                    val expectedName = if (case.source == SessionSourceType.CLI) "Antigravity CLI" else "Antigravity 2.0"
                    assertEquals(expectedName, session.sourceType.displayName(session.hostDetail), case.id)
                }
            }
        } finally {
            ClientSourceDetector.clearSessionCache()
        }
    }
}
