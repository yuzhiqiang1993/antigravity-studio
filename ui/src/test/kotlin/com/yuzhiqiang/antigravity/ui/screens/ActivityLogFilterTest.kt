package com.yuzhiqiang.antigravity.ui.screens

import com.yuzhiqiang.antigravity.domain.model.ActivityLog
import com.yuzhiqiang.antigravity.domain.model.ActivityModelIdentity
import com.yuzhiqiang.antigravity.domain.model.ContextCompressionState
import com.yuzhiqiang.antigravity.domain.model.resolveEffectiveClientSource
import kotlin.test.Test
import kotlin.test.assertEquals

class ActivityLogFilterTest {

    private val logs = listOf(
        log(
            id = "ide-official",
            path = "/v1internal:listExperiments",
            client = "Antigravity IDE",
            provider = "Official Cloud Code",
            official = true,
            status = 200
        ),
        log(
            id = "cli-modelgate",
            path = "/v1internal:streamGenerateContent",
            client = "Antigravity CLI",
            provider = "ModelGate",
            status = 502,
            retries = 2,
            error = "upstream timeout"
        ),
        log(
            id = "app-modelgate",
            path = "/v1internal:streamGenerateContent",
            client = "Antigravity App",
            provider = "ModelGate",
            status = 200
        ),
        log(
            id = "plugin-cockpit",
            path = "/v1internal:fetchUserInfo",
            client = "Cockpit Plugin",
            provider = "Official Cloud Code",
            status = 200
        ),
        log(
            id = "other-pending",
            path = "/v1/models",
            client = "Custom Client",
            provider = null,
            status = 0,
            pending = true
        )
    )

    @Test
    fun filtersClientKindsWithinOneDimensionUsingOr() {
        val result = filterActivityLogs(
            logs = logs,
            query = "",
            filter = ActivityLogFilter(
                clients = setOf(ActivityClientKind.IDE, ActivityClientKind.CLI, ActivityClientKind.PLUGIN)
            )
        )

        assertEquals(listOf("ide-official", "cli-modelgate", "plugin-cockpit"), result.map { it.id })
    }


    @Test
    fun combinesEndpointRouteAndStatusDimensionsUsingAnd() {
        val result = filterActivityLogs(
            logs = logs,
            query = "",
            filter = ActivityLogFilter(
                endpoints = setOf("/v1internal:streamGenerateContent"),
                routes = setOf("ModelGate"),
                statuses = setOf(ActivityStatusKind.FAILED)
            )
        )

        assertEquals(listOf("cli-modelgate"), result.map { it.id })
    }

    @Test
    fun supportsPendingAndRetriedStatusFilters() {
        val retried = filterActivityLogs(
            logs,
            "",
            ActivityLogFilter(statuses = setOf(ActivityStatusKind.RETRIED))
        )
        val pending = filterActivityLogs(
            logs,
            "",
            ActivityLogFilter(statuses = setOf(ActivityStatusKind.PENDING))
        )

        assertEquals(listOf("cli-modelgate"), retried.map { it.id })
        assertEquals(listOf("other-pending"), pending.map { it.id })
    }

    @Test
    fun combinesGlobalSearchWithActiveFiltersUsingAnd() {
        val result = filterActivityLogs(
            logs = logs,
            query = "timeout",
            filter = ActivityLogFilter(clients = setOf(ActivityClientKind.APP))
        )

        assertEquals(emptyList(), result)
    }

    @Test
    fun combinesStatusesWithinOneDimensionUsingOr() {
        val result = filterActivityLogs(
            logs = logs,
            query = "",
            filter = ActivityLogFilter(
                statuses = setOf(ActivityStatusKind.FAILED, ActivityStatusKind.PENDING)
            )
        )

        assertEquals(listOf("cli-modelgate", "other-pending"), result.map { it.id })
    }

    @Test
    fun classifiesUnknownClientAsOther() {
        assertEquals(ActivityClientKind.OTHER, logs.last().clientKind())
    }

    @Test
    fun searchesBuiltInAndLocalizedTerms() {
        val byError = filterActivityLogs(logs, "timeout", ActivityLogFilter())
        val byLocalizedRoute = filterActivityLogs(logs, "官方直连", ActivityLogFilter()) { log ->
            if (log.isOfficialPassthrough) listOf("官方直连") else emptyList()
        }

        assertEquals(listOf("cli-modelgate"), byError.map { it.id })
        assertEquals(listOf("ide-official"), byLocalizedRoute.map { it.id })
    }

    @Test
    fun filtersCompressionStates() {
        val mixedLogs = listOf(
            log(id = "normal", path = "/v1internal:streamGenerateContent", client = "IDE", provider = null, status = 200),
            log(id = "cp-task", path = "/v1internal:streamGenerateContent", client = "IDE", provider = null, status = 200)
                .copy(compressionState = ContextCompressionState.COMPRESSION_TASK),
            log(id = "compressed", path = "/v1internal:streamGenerateContent", client = "IDE", provider = null, status = 200)
                .copy(compressionState = ContextCompressionState.COMPRESSED, checkpointIndex = 1),
            log(id = "title-gen", path = "/v1internal:streamGenerateContent", client = "IDE", provider = null, status = 200)
                .copy(compressionState = ContextCompressionState.TITLE_GENERATION),
            log(id = "terminal-classifier", path = "/v1internal:streamGenerateContent", client = "CLI", provider = null, status = 200)
                .copy(compressionState = ContextCompressionState.TERMINAL_CLASSIFIER),
            log(id = "web-search", path = "/v1internal:streamGenerateContent", client = "CLI", provider = null, status = 200)
                .copy(compressionState = ContextCompressionState.WEB_SEARCH)
        )

        val onlyTasks = filterActivityLogs(
            logs = mixedLogs,
            query = "",
            filter = ActivityLogFilter(compressionStates = setOf(ContextCompressionState.COMPRESSION_TASK))
        )
        assertEquals(listOf("cp-task"), onlyTasks.map { it.id })

        val onlyTerminal = filterActivityLogs(
            logs = mixedLogs,
            query = "",
            filter = ActivityLogFilter(compressionStates = setOf(ContextCompressionState.TERMINAL_CLASSIFIER))
        )
        assertEquals(listOf("terminal-classifier"), onlyTerminal.map { it.id })

        val onlyWebSearch = filterActivityLogs(
            logs = mixedLogs,
            query = "",
            filter = ActivityLogFilter(compressionStates = setOf(ContextCompressionState.WEB_SEARCH))
        )
        assertEquals(listOf("web-search"), onlyWebSearch.map { it.id })

        val onlyCompressed = filterActivityLogs(
            logs = mixedLogs,
            query = "",
            filter = ActivityLogFilter(compressionStates = setOf(ContextCompressionState.COMPRESSED))
        )
        assertEquals(listOf("compressed"), onlyCompressed.map { it.id })

        val byQuery = filterActivityLogs(
            logs = mixedLogs,
            query = "checkpoint",
            filter = ActivityLogFilter()
        )
        assertEquals(listOf("cp-task", "compressed"), byQuery.map { it.id })

        val byTerminalQuery = filterActivityLogs(
            logs = mixedLogs,
            query = "终端交互",
            filter = ActivityLogFilter()
        )
        assertEquals(listOf("terminal-classifier"), byTerminalQuery.map { it.id })

        val byWebSearchQuery = filterActivityLogs(
            logs = mixedLogs,
            query = "联网搜索",
            filter = ActivityLogFilter()
        )
        assertEquals(listOf("web-search"), byWebSearchQuery.map { it.id })
    }

    @Test
    fun filtersVsCodeClientKind() {
        val vscodeLogs = listOf(
            log(id = "vscode-1", path = "/v1internal:streamGenerateContent", client = "VS Code", provider = "ModelGate", status = 200),
            log(id = "app-1", path = "/v1internal:streamGenerateContent", client = "Antigravity App", provider = "ModelGate", status = 200)
        )
        val result = filterActivityLogs(
            logs = vscodeLogs,
            query = "",
            filter = ActivityLogFilter(clients = setOf(ActivityClientKind.VSCODE))
        )
        assertEquals(listOf("vscode-1"), result.map { it.id })
    }

    @Test
    fun appLogIsNotOverwrittenByVsCodeSessionHistory() {
        val appLog = log(
            id = "app-log-1",
            path = "/v1internal:streamGenerateContent",
            client = "Antigravity 2.0",
            provider = "Official Cloud Code",
            status = 200,
            sessionId = "108e25e4-0847-4d65-afdc-eef890af033e"
        )
        assertEquals("Antigravity 2.0", appLog.resolveEffectiveClientSource())
        assertEquals(ActivityClientKind.APP, appLog.clientKind())
    }

    private fun log(
        id: String,
        path: String,
        client: String,
        provider: String?,
        official: Boolean = false,
        status: Int,
        retries: Int = 0,
        pending: Boolean = false,
        error: String? = null,
        sessionId: String? = null
    ) = ActivityLog(
        id = id,
        method = "POST",
        path = path,
        modelIdentity = ActivityModelIdentity(variantId = "test-model"),
        clientSource = client,
        providerName = provider,
        statusCode = status,
        durationMs = 100L,
        isOfficialPassthrough = official,
        isPending = pending,
        errorMessage = error,
        retryCount = retries,
        sessionId = sessionId
    )
}
