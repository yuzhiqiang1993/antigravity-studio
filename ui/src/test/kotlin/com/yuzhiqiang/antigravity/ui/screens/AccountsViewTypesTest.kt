package com.yuzhiqiang.antigravity.ui.screens

import kotlin.test.Test
import kotlin.test.assertEquals

class AccountsViewTypesTest {

    @Test
    fun testDefaultSortDirections() {
        assertEquals(AccountsSortDirection.DESC, AccountsSortMode.DEFAULT.defaultDirection)
        assertEquals(AccountsSortDirection.DESC, AccountsSortMode.CLAUDE_PRIORITY.defaultDirection)
        assertEquals(AccountsSortDirection.DESC, AccountsSortMode.GEMINI_FIVE_HOUR_QUOTA_DESC.defaultDirection)
        assertEquals(AccountsSortDirection.DESC, AccountsSortMode.GEMINI_WEEKLY_QUOTA_DESC.defaultDirection)

        assertEquals(AccountsSortDirection.ASC, AccountsSortMode.GEMINI_FIVE_HOUR_RESET_ASC.defaultDirection)
        assertEquals(AccountsSortDirection.ASC, AccountsSortMode.GEMINI_WEEKLY_RESET_ASC.defaultDirection)
        assertEquals(AccountsSortDirection.ASC, AccountsSortMode.CLAUDE_AVAILABILITY.defaultDirection)
        assertEquals(AccountsSortDirection.ASC, AccountsSortMode.EMAIL_ASC.defaultDirection)
    }

    @Test
    fun testSortDirectionOpposite() {
        assertEquals(AccountsSortDirection.DESC, AccountsSortDirection.ASC.opposite)
        assertEquals(AccountsSortDirection.ASC, AccountsSortDirection.DESC.opposite)
    }

    @Test
    fun testCalculateAccountsBadge() {
        // 无搜索、无标签过滤：显示总数
        assertEquals("10", calculateAccountsBadge(totalCount = 10, displayCount = 10, searchQuery = "", selectedTag = null))
        assertEquals("10", calculateAccountsBadge(totalCount = 10, displayCount = 10, searchQuery = "   ", selectedTag = null))

        // 有搜索查询：显示 匹配数/总数
        assertEquals("3/10", calculateAccountsBadge(totalCount = 10, displayCount = 3, searchQuery = "test", selectedTag = null))

        // 有标签过滤：显示 匹配数/总数
        assertEquals("5/10", calculateAccountsBadge(totalCount = 10, displayCount = 5, searchQuery = "", selectedTag = "Work"))

        // 同时有搜索与标签：显示 匹配数/总数
        assertEquals("2/10", calculateAccountsBadge(totalCount = 10, displayCount = 2, searchQuery = "dev", selectedTag = "Work"))
    }
}
