package com.yuzhiqiang.antigravity.ui.session.presentation

import com.yuzhiqiang.antigravity.domain.model.session.*
import kotlin.test.*

class SessionFilterAndSorterTest {

    private fun createSession(
        id: String,
        title: String = "Test Session $id",
        sourceType: SessionSourceType = SessionSourceType.IDE,
        workspacePath: String = "/path/to/project",
        updatedAt: Long = 1000L,
        stepCount: Int = 5,
        isPinned: Boolean = false,
        isAbnormal: Boolean = false,
        sizeBytes: Long = 1024L
    ) = SessionSummary(
        id = id,
        title = title,
        sourceType = sourceType,
        workspacePath = workspacePath,
        workspacePaths = listOf(workspacePath),
        workspaceName = "project",
        createdAtEpochMillis = 500L,
        updatedAtEpochMillis = updatedAt,
        stepCount = stepCount,
        isPinned = isPinned,
        isAbnormal = isAbnormal,
        sizeBytes = sizeBytes
    )

    @Test
    fun computeSourceCounts_talliesEverySourceTypeCorrectly() {
        val sessions = listOf(
            createSession("1", sourceType = SessionSourceType.IDE),
            createSession("2", sourceType = SessionSourceType.IDE),
            createSession("3", sourceType = SessionSourceType.STANDALONE_APP),
            createSession("4", sourceType = SessionSourceType.CLI),
            createSession("5", sourceType = SessionSourceType.VSCODE),
            createSession("6", sourceType = SessionSourceType.INTELLIJ_IDEA),
            createSession("7", sourceType = SessionSourceType.ANDROID_STUDIO),
            createSession("8", sourceType = SessionSourceType.XCODE),
            createSession("9", sourceType = SessionSourceType.JETBRAINS),
            createSession("10", sourceType = SessionSourceType.ZED)
        )

        val counts = SessionFilterAndSorter.computeSourceCounts(sessions)
        assertEquals(2, counts.ideCount)
        assertEquals(1, counts.appCount)
        assertEquals(1, counts.cliCount)
        assertEquals(1, counts.vscodeCount)
        assertEquals(1, counts.intellijCount)
        assertEquals(1, counts.androidStudioCount)
        assertEquals(1, counts.xcodeCount)
        assertEquals(1, counts.jetbrainsCount)
        assertEquals(1, counts.zedCount)
    }

    @Test
    fun applyFilterAndSort_sourceFilteringWorks() {
        val sessions = listOf(
            createSession("1", sourceType = SessionSourceType.IDE),
            createSession("2", sourceType = SessionSourceType.CLI),
            createSession("3", sourceType = SessionSourceType.VSCODE)
        )

        val ideFiltered = SessionFilterAndSorter.applyFilterAndSort(sessions, SessionSourceType.IDE, SessionFilter())
        assertEquals(1, ideFiltered.size)
        assertEquals("1", ideFiltered.first().id)

        val allFiltered = SessionFilterAndSorter.applyFilterAndSort(sessions, null, SessionFilter())
        assertEquals(3, allFiltered.size)
    }

    @Test
    fun applyFilterAndSort_searchQueryMatchesTitleOrId() {
        val sessions = listOf(
            createSession("s1", title = "Refactor Authentication"),
            createSession("s2", title = "Bugfix Database Lock"),
            createSession("s3-unique-id", title = "Other task")
        )

        val queryTitle = SessionFilterAndSorter.applyFilterAndSort(sessions, null, SessionFilter(query = "auth"))
        assertEquals(1, queryTitle.size)
        assertEquals("s1", queryTitle.first().id)

        val queryId = SessionFilterAndSorter.applyFilterAndSort(sessions, null, SessionFilter(query = "unique-id"))
        assertEquals(1, queryId.size)
        assertEquals("s3-unique-id", queryId.first().id)
    }

    @Test
    fun applyFilterAndSort_sortingOrdersByPinnedThenStrategy() {
        val s1 = createSession("1", title = "B Title", updatedAt = 100L, stepCount = 10, isPinned = false)
        val s2 = createSession("2", title = "A Title", updatedAt = 500L, stepCount = 2, isPinned = false)
        val s3 = createSession("3", title = "Z Title", updatedAt = 200L, stepCount = 5, isPinned = true)
        val list = listOf(s1, s2, s3)

        // Pinned session s3 must always come first
        val byRecent = SessionFilterAndSorter.applyFilterAndSort(list, null, SessionFilter(sortOrder = SessionSortOrder.RECENT))
        assertEquals(listOf("3", "2", "1"), byRecent.map { it.id })

        val byInteractions = SessionFilterAndSorter.applyFilterAndSort(list, null, SessionFilter(sortOrder = SessionSortOrder.INTERACTIONS))
        assertEquals(listOf("3", "1", "2"), byInteractions.map { it.id })

        val byTitle = SessionFilterAndSorter.applyFilterAndSort(list, null, SessionFilter(sortOrder = SessionSortOrder.TITLE))
        assertEquals(listOf("3", "2", "1"), byTitle.map { it.id })
    }

    @Test
    fun computeGroups_groupsByWorkspacePathCorrectly() {
        val s1 = createSession("1", workspacePath = "/workspace/projectA")
        val s2 = createSession("2", workspacePath = "/workspace/projectA")
        val s3 = createSession("3", workspacePath = "/workspace/projectB")

        val groups = SessionFilterAndSorter.computeGroups(listOf(s1, s2, s3), collapsedKeys = emptySet(), isSearching = false)
        assertEquals(2, groups.size)
        val groupA = groups.find { it.fullPath == "/workspace/projectA" }
        assertNotNull(groupA)
        assertEquals(2, groupA.items.size)
        assertTrue(groupA.isExpanded)

        // Test collapsedKeys
        val collapsedGroups = SessionFilterAndSorter.computeGroups(
            listOf(s1, s2, s3),
            collapsedKeys = setOf("/workspace/projectA"),
            isSearching = false
        )
        val collapsedA = collapsedGroups.find { it.fullPath == "/workspace/projectA" }
        assertNotNull(collapsedA)
        assertFalse(collapsedA.isExpanded)

        // When searching, group is always expanded
        val searchGroups = SessionFilterAndSorter.computeGroups(
            listOf(s1, s2, s3),
            collapsedKeys = setOf("/workspace/projectA"),
            isSearching = true
        )
        val searchA = searchGroups.find { it.fullPath == "/workspace/projectA" }
        assertNotNull(searchA)
        assertTrue(searchA.isExpanded)
    }

    @Test
    fun groupAndSelectionToggles_updateUiStateAsExpected() {
        val s1 = createSession("s1", workspacePath = "/p1")
        val s2 = createSession("s2", workspacePath = "/p2")
        val initialState = SessionUiState(
            sessions = listOf(s1, s2),
            filteredSessions = listOf(s1, s2),
            groups = SessionFilterAndSorter.computeGroups(listOf(s1, s2), emptySet(), false)
        )

        // Toggle group expansion
        val collapsedState = SessionFilterAndSorter.toggleGroupExpanded(initialState, "/p1")
        assertTrue("/p1" in collapsedState.collapsedGroupKeys)

        val reExpandedState = SessionFilterAndSorter.toggleGroupExpanded(collapsedState, "/p1")
        assertFalse("/p1" in reExpandedState.collapsedGroupKeys)

        // Toggle all groups
        val allCollapsedState = SessionFilterAndSorter.toggleAllGroupsExpanded(initialState)
        assertTrue(allCollapsedState.groups.none { it.isExpanded })

        // Toggle select session
        val selectedState = SessionFilterAndSorter.toggleSelectSession(initialState, "s1")
        assertEquals(setOf("s1"), selectedState.selectedSessionIds)

        // Toggle select all visible
        val selectAllState = SessionFilterAndSorter.toggleSelectAllVisible(selectedState)
        assertEquals(setOf("s1", "s2"), selectAllState.selectedSessionIds)

        val unselectAllState = SessionFilterAndSorter.toggleSelectAllVisible(selectAllState)
        assertTrue(unselectAllState.selectedSessionIds.isEmpty())
    }

    @Test
    fun withLatestMetadata_updatesSummaryFieldsWhilePreservingStepCounts() {
        val oldSummary = createSession("test-id", title = "Old Title", updatedAt = 100L, stepCount = 5)
        val detail = SessionDetail(summary = oldSummary, messages = emptyList())
        val updatedSummary = oldSummary.copy(title = "New Title", updatedAtEpochMillis = 999L, stepCount = 12)

        val updatedDetail = SessionFilterAndSorter.withLatestMetadata(detail, updatedSummary)
        assertEquals("New Title", updatedDetail.summary.title)
        assertEquals(100L, updatedDetail.summary.updatedAtEpochMillis) // Preserved
        assertEquals(5, updatedDetail.summary.stepCount) // Preserved
    }
}
