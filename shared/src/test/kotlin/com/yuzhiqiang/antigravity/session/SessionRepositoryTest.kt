package com.yuzhiqiang.antigravity.session

import com.yuzhiqiang.antigravity.core.concurrency.DefaultAppDispatchers
import com.yuzhiqiang.antigravity.session.data.repository.SessionRepositoryImpl
import com.yuzhiqiang.antigravity.session.data.source.CliHistoryReader
import com.yuzhiqiang.antigravity.session.data.source.SessionTitleGenerator
import com.yuzhiqiang.antigravity.session.data.source.WorkspacePathUtils
import com.yuzhiqiang.antigravity.proxy.activity.ClientSourceDetector
import com.yuzhiqiang.antigravity.session.domain.model.SessionSourceType
import com.yuzhiqiang.antigravity.session.domain.model.displayName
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
        tempUserHome = File(System.getProperty("java.io.tmpdir"), "studio_session_test_${System.currentTimeMillis()}")
        tempUserHome.mkdirs()
    }

    @AfterTest
    fun tearDown() {
        tempUserHome.deleteRecursively()
    }

    @Test
    fun testSyncAndManageSessions() {
        runBlocking {
            val ideDir = File(tempUserHome, ".gemini/antigravity-ide")
            val convoDir = File(ideDir, "conversations")
            val brainDir = File(ideDir, "brain")
            convoDir.mkdirs()
            brainDir.mkdirs()

            val id1 = "session-1111-2222-3333"
            val id2 = "session-4444-5555-6666"

            // 创建 session 1
            File(convoDir, "$id1.db").writeText("fake sqlite db 1")
            val session1Brain = File(brainDir, id1).apply { mkdirs() }
            File(session1Brain, "task.md").writeText("# 重构网络模块设计方案\n详细计划...")

            // 创建 session 2
            File(convoDir, "$id2.db").writeText("fake sqlite db 2")
            val session2Brain = File(brainDir, id2).apply { mkdirs() }
            File(session2Brain, "task.md").writeText("# 修复会话列表滚动卡顿Bug")

            val repository = SessionRepositoryImpl(
                dispatchers = DefaultAppDispatchers(),
                customUserHome = tempUserHome
            )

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
        val cleaned1 = com.yuzhiqiang.antigravity.session.data.source.SessionTitleGenerator.cleanRawPrompt(rawPrompt1)
        assertEquals("优化网络连接超时与断线重试策略", cleaned1)

        val rawPrompt2 = "<USER_REQUEST>\n/teamwork-preview 仔细分析cockpit 插件中关于会话管理模块的代码和实现\n</USER_REQUEST>"
        val cleaned2 = com.yuzhiqiang.antigravity.session.data.source.SessionTitleGenerator.cleanRawPrompt(rawPrompt2)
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
        val extracted = com.yuzhiqiang.antigravity.session.data.source.SessionTitleGenerator.generateTitle(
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
            val ideDir = File(tempUserHome, ".gemini/antigravity-ide")
            val convoDir = File(ideDir, "conversations").apply { mkdirs() }
            val brainDir = File(ideDir, "brain").apply { mkdirs() }

            val sessionId1 = "session-custom-title-1"
            val sessionId2 = "session-custom-title-2"

            File(convoDir, "$sessionId1.db").writeText("sqlite-stub")
            val brain1 = File(brainDir, sessionId1).apply { mkdirs() }
            File(brain1, "custom-meta.json").writeText("""{"customTitle": "来自Cockpit的标题"}""")

            File(convoDir, "$sessionId2.db").writeText("sqlite-stub")
            val brain2 = File(brainDir, sessionId2).apply { mkdirs() }
            File(brain2, "custom-meta.json").writeText("""{"title": "来自旧版Studio的标题"}""")

            val repository = SessionRepositoryImpl(
                dispatchers = DefaultAppDispatchers(),
                customUserHome = tempUserHome
            )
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

            val repository = SessionRepositoryImpl(
                dispatchers = DefaultAppDispatchers(),
                customUserHome = tempUserHome
            )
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

            val repository = SessionRepositoryImpl(
                dispatchers = DefaultAppDispatchers(),
                customUserHome = tempUserHome
            )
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

            val repository = SessionRepositoryImpl(
                dispatchers = DefaultAppDispatchers(),
                customUserHome = tempUserHome
            )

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
        val aiService = com.yuzhiqiang.antigravity.session.domain.service.SessionAiTitleService()

        // 1. 验证长错误堆栈智能定位核心类名
        val errorContext = """
            在运行 /Users/fixture/workspace/personal/antigravity-studio 项目期间，出现了下面的提示：
                | Resolved 'dirty' @Composable scopes within 3.099250ms
                |     - com.yuzhiqiang.antigravity.services.quota.QuotaFetchService.${'$'}chr${'$'}clinit (1)
            请仔细分析一下原因
        """.trimIndent()
        val refinedError = aiService.localSemanticRefine(errorContext, "分析代码报错原因", "session-err-1")
        assertTrue(refinedError.contains("QuotaFetchService"), "必须智能提取核心类名 QuotaFetchService: $refinedError")

        // 2. 验证提炼结果与当前标题一模一样时的重组差异化
        val sameTitleContext = "重构会话管理模块设计与实现"
        val refinedDiff = aiService.localSemanticRefine(sameTitleContext, "重构会话管理模块设计与实现", "session-diff-1")
        assertNotEquals("重构会话管理模块设计与实现", refinedDiff, "AI 提炼结果必须与原标题产生实质区分")

        // 3. 验证 UI 文案调整类需求提炼
        val uiContext = "这里的 UI 文案调整一下，改成：输入，输出，缓存"
        val refinedUi = aiService.localSemanticRefine(uiContext, "旧会话标题", "session-ui-1")
        assertTrue(refinedUi.contains("UI 文案"), "必须准确提炼出 UI 文案调整意图: $refinedUi")
    }

    @Test
    fun testSessionAiTitleServiceLlmResponseParsing() {
        val aiService = com.yuzhiqiang.antigravity.session.domain.service.SessionAiTitleService()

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
        kotlinx.coroutines.runBlocking {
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

            val repository = SessionRepositoryImpl(
                dispatchers = DefaultAppDispatchers(),
                customUserHome = tempUserHome
            )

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
            val repository = SessionRepositoryImpl(
                dispatchers = DefaultAppDispatchers(),
                customUserHome = tempUserHome
            )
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
        kotlinx.coroutines.runBlocking {
            val ideDir = File(tempUserHome, ".gemini/antigravity-ide")
            val convoDir = File(ideDir, "conversations").apply { mkdirs() }
            val id = "session-physical-del-test"
            val dbFile = File(convoDir, "$id.db").apply { writeText("dummy content") }
            assertTrue(dbFile.exists())

            val repository = SessionRepositoryImpl(
                dispatchers = DefaultAppDispatchers(),
                customUserHome = tempUserHome
            )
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

        val summary = com.yuzhiqiang.antigravity.session.data.source.TranscriptMetadataReader.readTranscript(testFile)
        assertNotNull(summary)
        assertTrue(summary.title.contains("如何设计高并发网络连接池"), "标题必须从头部精准提取首条用户请求")
        val expectedLatestEpoch = java.time.Instant.parse("2026-08-05T18:30:00Z").toEpochMilli()
        assertEquals(expectedLatestEpoch, summary.lastTimestampMillis, "大文件末尾最新交互时间戳必须被尾部逆向探测精准捕获，绝不能停滞在头部时间")
        assertTrue(summary.stepCount >= 2, "步数统计必须包含首尾的 USER_INPUT")
    }

    @Test
    fun testConcurrentMetaUpdateConsistency() {
        kotlinx.coroutines.runBlocking {
            val ideDir = File(tempUserHome, ".gemini/antigravity-ide").apply { mkdirs() }
            val ds = com.yuzhiqiang.antigravity.session.data.source.SessionDataSource(
                sourceType = com.yuzhiqiang.antigravity.session.domain.model.SessionSourceType.IDE,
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

            val repository = SessionRepositoryImpl(
                dispatchers = DefaultAppDispatchers(),
                customUserHome = tempUserHome
            )

            val syncResult = repository.syncSessions(force = true)
            assertTrue(syncResult.isSuccess)

            // 模拟将该会话标记为 VSCODE_EXTENSION 来源（例如前端显示的 Plugin）
            val flowField = SessionRepositoryImpl::class.java.getDeclaredField("_sessionsFlow").apply { isAccessible = true }
            @Suppress("UNCHECKED_CAST")
            val stateFlow = flowField.get(repository) as kotlinx.coroutines.flow.MutableStateFlow<List<com.yuzhiqiang.antigravity.session.domain.model.SessionSummary>>
            stateFlow.value = stateFlow.value.map { it.copy(sourceType = com.yuzhiqiang.antigravity.session.domain.model.SessionSourceType.VSCODE_EXTENSION) }

            val session = repository.sessionsFlow.first().find { it.id == vsCodeSessionId }
            assertNotNull(session)
            assertEquals(com.yuzhiqiang.antigravity.session.domain.model.SessionSourceType.VSCODE_EXTENSION, session.sourceType)

            // 1. 测试 VSCODE_EXTENSION 来源重命名（不得抛出“未找到数据源”）
            val renameResult = repository.renameSession(vsCodeSessionId, "重命名后的 VS Code 会话")
            assertTrue(renameResult.isSuccess, "VSCODE_EXTENSION 会话重命名必须成功")
            assertEquals("重命名后的 VS Code 会话", repository.sessionsFlow.first().find { it.id == vsCodeSessionId }?.title)

            // 2. 测试切换置顶
            val pinResult = repository.togglePin(vsCodeSessionId)
            assertTrue(pinResult.isSuccess, "VSCODE_EXTENSION 会话置顶切换必须成功")

            // 3. 测试迁移工作区
            val moveResult = repository.moveSessionWorkspace(vsCodeSessionId, "/new/vscode/workspace")
            assertTrue(moveResult.isSuccess, "VSCODE_EXTENSION 会话迁移工作区必须成功")

            // 4. 测试加载详情
            val detailResult = repository.getSessionDetail(vsCodeSessionId)
            assertTrue(detailResult.isSuccess, "VSCODE_EXTENSION 会话详情加载必须成功")

            // 5. 测试删除会话
            val deleteResult = repository.deleteSessions(listOf(vsCodeSessionId))
            assertTrue(deleteResult.isSuccess, "VSCODE_EXTENSION 会话删除必须成功")
        }
    }

    @Test
    fun testAcpAndZedSessionsRecognizedAndDisplayed() = runBlocking {
        val acpDir = File(tempUserHome, ".gemini/antigravity-acp")
        val convoDir = File(acpDir, "conversations").apply { mkdirs() }
        val brainDir = File(acpDir, "brain").apply { mkdirs() }

        // 1. 裸 ACP 会话（未被任何具体宿主指纹识别）
        val rawAcpId = "acp-raw-session-1111"
        File(convoDir, "$rawAcpId.db").writeText("raw acp db")
        val rawBrain = File(brainDir, rawAcpId).apply { mkdirs() }
        File(rawBrain, "task.md").writeText("# 裸 ACP 会话")

        // 2. Zed 会话（在 custom-meta.json 中标记了 hostClient = ZED）
        val zedSessionId = "acp-zed-session-2222"
        File(convoDir, "$zedSessionId.db").writeText("zed acp db")
        val zedBrain = File(brainDir, zedSessionId).apply { mkdirs() }
        File(zedBrain, "task.md").writeText("# Zed 研发任务")
        File(zedBrain, "custom-meta.json").writeText("""{"hostClient": "ZED", "hostDetail": "Zed"}""")

        // 3. Android Studio 会话（在 custom-meta.json 中标记 hostClient = JETBRAINS, hostDetail = Android Studio）
        val asSessionId = "acp-as-session-3333"
        File(convoDir, "$asSessionId.db").writeText("as db")
        val asBrain = File(brainDir, asSessionId).apply { mkdirs() }
        File(asBrain, "task.md").writeText("# AS 研发任务")
        File(asBrain, "custom-meta.json").writeText("""{"hostClient": "JETBRAINS", "hostDetail": "Android Studio Ladybug"}""")

        // 4. IntelliJ IDEA 会话
        val ideaSessionId = "acp-idea-session-4444"
        File(convoDir, "$ideaSessionId.db").writeText("idea db")
        val ideaBrain = File(brainDir, ideaSessionId).apply { mkdirs() }
        File(ideaBrain, "task.md").writeText("# IDEA 研发任务")
        File(ideaBrain, "custom-meta.json").writeText("""{"hostClient": "JETBRAINS", "hostDetail": "IntelliJ IDEA Ultimate"}""")

        // 5. VS Code 正常会话
        val appDir = File(tempUserHome, ".gemini/antigravity")
        val appConvoDir = File(appDir, "conversations").apply { mkdirs() }
        val appBrainDir = File(appDir, "brain").apply { mkdirs() }
        val vsCodeSessionId = "vscode-session-5555"
        File(appConvoDir, "$vsCodeSessionId.db").writeText("vscode db")
        val vsCodeBrain = File(appBrainDir, vsCodeSessionId).apply { mkdirs() }
        File(vsCodeBrain, "task.md").writeText("# VS Code 任务")
        File(vsCodeBrain, "custom-meta.json").writeText("""{"hostClient": "VSCODE", "hostDetail": "VS Code"}""")

        val repository = SessionRepositoryImpl(
            dispatchers = DefaultAppDispatchers(),
            customUserHome = tempUserHome
        )

        val syncResult = repository.syncSessions(force = true)
        assertTrue(syncResult.isSuccess)

        val sessions = repository.sessionsFlow.first()
        // 验证：Zed 会话正常显示为 ZED 类型且名称为 Zed
        val zedSession = sessions.find { it.id == zedSessionId }
        assertNotNull(zedSession, "Zed 会话应正常纳入管理并显示")
        assertEquals(SessionSourceType.ZED, zedSession.sourceType)
        assertEquals("Zed", zedSession.sourceType.displayName(zedSession.hostDetail))

        // 验证：Android Studio 会话细化显示为 ANDROID_STUDIO
        val asSession = sessions.find { it.id == asSessionId }
        assertNotNull(asSession, "Android Studio 会话应正常识别")
        assertEquals(SessionSourceType.ANDROID_STUDIO, asSession.sourceType)
        assertEquals("Android Studio Ladybug", asSession.sourceType.displayName(asSession.hostDetail))

        // 验证：IntelliJ IDEA 会话细化显示为 INTELLIJ_IDEA
        val ideaSession = sessions.find { it.id == ideaSessionId }
        assertNotNull(ideaSession, "IntelliJ IDEA 会话应正常识别")
        assertEquals(SessionSourceType.INTELLIJ_IDEA, ideaSession.sourceType)
        assertEquals("IntelliJ IDEA Ultimate", ideaSession.sourceType.displayName(ideaSession.hostDetail))

        // 验证：VS Code 会话正常纳管
        val vsCodeSession = sessions.find { it.id == vsCodeSessionId }
        assertNotNull(vsCodeSession, "VS Code 会话应正常纳管")
        assertEquals(SessionSourceType.VSCODE, vsCodeSession.sourceType)
        assertEquals("VS Code", vsCodeSession.sourceType.displayName(vsCodeSession.hostDetail))
    }

    @Test
    fun testClientSourceDetectionAndFallback() = runBlocking {
        try {
            // 1. Antigravity 2.0 (App) 会话，代理层识别为 "Antigravity 2.0"
            val appDir = File(tempUserHome, ".gemini/antigravity")
            val appConvoDir = File(appDir, "conversations").apply { mkdirs() }
            val appBrainDir = File(appDir, "brain").apply { mkdirs() }

            val appSessionId = "app-session-1111"
            File(appConvoDir, "$appSessionId.db").writeText("app db")
            val appBrain = File(appBrainDir, appSessionId).apply { mkdirs() }
            File(appBrain, "task.md").writeText("# App 任务")
            ClientSourceDetector.rememberSessionSource(appSessionId, "Antigravity 2.0")

            // 2. CLI 会话，代理层识别为 "Antigravity CLI"
            val cliDir = File(tempUserHome, ".gemini/antigravity-cli")
            val cliConvoDir = File(cliDir, "conversations").apply { mkdirs() }
            val cliBrainDir = File(cliDir, "brain").apply { mkdirs() }

            val cliSessionId = "cli-session-2222"
            File(cliConvoDir, "$cliSessionId.db").writeText("cli db")
            val cliBrain = File(cliBrainDir, cliSessionId).apply { mkdirs() }
            File(cliBrain, "task.md").writeText("# CLI 任务")
            val cliHistoryFile = File(cliDir, "history.jsonl")
            cliHistoryFile.writeText("""{"conversationId":"$cliSessionId","display":"CLI 任务","type":"user_input","timestamp":${System.currentTimeMillis()}}""" + "\n")
            ClientSourceDetector.rememberSessionSource(cliSessionId, "Antigravity CLI")

            // 3. App 会话，代理识别出未知客户端，安全回退到物理 STANDALONE_APP
            val fallbackAppSessionId = "app-session-3333"
            File(appConvoDir, "$fallbackAppSessionId.db").writeText("fallback app db")
            val fallbackAppBrain = File(appBrainDir, fallbackAppSessionId).apply { mkdirs() }
            File(fallbackAppBrain, "task.md").writeText("# Fallback App 任务")
            ClientSourceDetector.rememberSessionSource(fallbackAppSessionId, "Unknown Client")

            // 4. App 会话，custom-meta 包含非法或异常 hostClient，安全回退到物理 STANDALONE_APP
            val corruptedMetaSessionId = "app-session-4444"
            File(appConvoDir, "$corruptedMetaSessionId.db").writeText("corrupted meta db")
            val corruptedMetaBrain = File(appBrainDir, corruptedMetaSessionId).apply { mkdirs() }
            File(corruptedMetaBrain, "task.md").writeText("# Corrupted Meta 任务")
            File(corruptedMetaBrain, "custom-meta.json").writeText("""{"hostClient": "invalid_corrupted_type"}""")

            // 5. 物理冲突自愈场景：App 会话中 custom-meta 遗留了错误的 hostClient="IDE"，自愈纠偏回 STANDALONE_APP
            val conflictingMetaSessionId = "app-session-5555"
            File(appConvoDir, "$conflictingMetaSessionId.db").writeText("conflicting meta db")
            val conflictingMetaBrain = File(appBrainDir, conflictingMetaSessionId).apply { mkdirs() }
            File(conflictingMetaBrain, "task.md").writeText("# Conflicting Meta 任务")
            File(conflictingMetaBrain, "custom-meta.json").writeText("""{"hostClient": "IDE", "hostDetail": "Antigravity IDE"}""")

            // 6. 物理边界防御场景：CLI 会话代理层偶发误报为 "Antigravity IDE"，坚决捍卫物理隔离防线保留 CLI
            val conflictingProxyCliSessionId = "cli-session-6666"
            File(cliConvoDir, "$conflictingProxyCliSessionId.db").writeText("conflicting proxy cli db")
            val conflictingProxyCliBrain = File(cliBrainDir, conflictingProxyCliSessionId).apply { mkdirs() }
            File(conflictingProxyCliBrain, "task.md").writeText("# Conflicting Proxy CLI 任务")
            val now = System.currentTimeMillis()
            cliHistoryFile.appendText("""{"conversationId":"$conflictingProxyCliSessionId","display":"CLI 任务 6","type":"user_input","timestamp":$now}""" + "\n")
            ClientSourceDetector.rememberSessionSource(conflictingProxyCliSessionId, "Antigravity IDE")

            // 7. 物理边界防御场景：App 会话代理层误报为 "Antigravity IDE"，坚决捍卫物理隔离防线保留 STANDALONE_APP
            val conflictingProxyAppSessionId = "app-session-7777"
            File(appConvoDir, "$conflictingProxyAppSessionId.db").writeText("conflicting proxy app db")
            val conflictingProxyAppBrain = File(appBrainDir, conflictingProxyAppSessionId).apply { mkdirs() }
            File(conflictingProxyAppBrain, "task.md").writeText("# Conflicting Proxy App 任务")
            ClientSourceDetector.rememberSessionSource(conflictingProxyAppSessionId, "Antigravity IDE")

            val repository = SessionRepositoryImpl(
                dispatchers = DefaultAppDispatchers(),
                customUserHome = tempUserHome
            )

            val syncResult = repository.syncSessions(force = true)
            assertTrue(syncResult.isSuccess)

            val sessions = repository.sessionsFlow.first()

            // 验证 1: Antigravity 2.0 准确识别为 STANDALONE_APP，绝不误判为 IDE
            val appSession = sessions.find { it.id == appSessionId }
            assertNotNull(appSession, "App 会话应被正确识别")
            assertEquals(SessionSourceType.STANDALONE_APP, appSession.sourceType)
            assertEquals("Antigravity 2.0", appSession.sourceType.displayName(appSession.hostDetail))

            // 验证 2: Antigravity CLI 准确识别为 CLI，绝不误判为 IDE
            val cliSession = sessions.find { it.id == cliSessionId }
            assertNotNull(cliSession, "CLI 会话应被正确识别")
            assertEquals(SessionSourceType.CLI, cliSession.sourceType)
            assertEquals("Antigravity CLI", cliSession.sourceType.displayName(cliSession.hostDetail))

            // 验证 3: 未知代理客户端识别安全回退到物理数据源类型 STANDALONE_APP，而非 IDE
            val fallbackAppSession = sessions.find { it.id == fallbackAppSessionId }
            assertNotNull(fallbackAppSession, "Fallback App 会话应被正确识别")
            assertEquals(SessionSourceType.STANDALONE_APP, fallbackAppSession.sourceType)
            assertEquals("Antigravity 2.0", fallbackAppSession.sourceType.displayName(fallbackAppSession.hostDetail))

            // 验证 4: custom-meta 非法 hostClient 安全回退到物理数据源类型 STANDALONE_APP，而非 IDE
            val corruptedMetaSession = sessions.find { it.id == corruptedMetaSessionId }
            assertNotNull(corruptedMetaSession, "Corrupted Meta 会话应被正确识别")
            assertEquals(SessionSourceType.STANDALONE_APP, corruptedMetaSession.sourceType)

            // 验证 5: custom-meta 与物理目录严重冲突 (App 声明为 IDE) 自愈回退到 STANDALONE_APP，且展示名纠正为 Antigravity 2.0
            val conflictingMetaSession = sessions.find { it.id == conflictingMetaSessionId }
            assertNotNull(conflictingMetaSession, "Conflicting Meta 会话应被正确识别")
            assertEquals(SessionSourceType.STANDALONE_APP, conflictingMetaSession.sourceType)
            assertEquals("Antigravity 2.0", conflictingMetaSession.sourceType.displayName(conflictingMetaSession.hostDetail))

            // 验证 6: CLI 会话即便代理层出现 "Antigravity IDE" 信号，物理隔离防线坚决判定为 CLI，展示为 Antigravity CLI
            val conflictingCliSession = sessions.find { it.id == conflictingProxyCliSessionId }
            assertNotNull(conflictingCliSession, "Conflicting Proxy CLI 会话应被正确识别")
            assertEquals(SessionSourceType.CLI, conflictingCliSession.sourceType)
            assertEquals("Antigravity CLI", conflictingCliSession.sourceType.displayName(conflictingCliSession.hostDetail))

            // 验证 7: App 会话即便代理层出现 "Antigravity IDE" 信号，物理隔离防线坚决判定为 STANDALONE_APP
            val conflictingAppSession = sessions.find { it.id == conflictingProxyAppSessionId }
            assertNotNull(conflictingAppSession, "Conflicting Proxy App 会话应被正确识别")
            assertEquals(SessionSourceType.STANDALONE_APP, conflictingAppSession.sourceType)
            assertEquals("Antigravity 2.0", conflictingAppSession.sourceType.displayName(conflictingAppSession.hostDetail))
        } finally {
            ClientSourceDetector.clearSessionCache()
        }
    }
}


