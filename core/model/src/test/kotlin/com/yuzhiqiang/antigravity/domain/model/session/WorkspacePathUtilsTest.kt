package com.yuzhiqiang.antigravity.domain.model.session

import com.yuzhiqiang.antigravity.domain.model.session.WorkspacePathUtils.formatDisplayPath
import kotlin.test.*

class WorkspacePathUtilsTest {

    @Test
    fun fileNameSupportsBothSeparatorsWithoutReadingTheFileSystem() {
        assertEquals("project", WorkspacePathUtils.fileName("/Users/test/project/"))
        assertEquals("project", WorkspacePathUtils.fileName("""C:\Users\test\project\"""))
        assertEquals("project", WorkspacePathUtils.fileName("""C:\Users/test\project/"""))
        assertEquals("share", WorkspacePathUtils.fileName("""\\server\share\"""))
        assertEquals("notes.txt", WorkspacePathUtils.fileName("notes.txt"))
        assertEquals("", WorkspacePathUtils.fileName(""))
        assertEquals("", WorkspacePathUtils.fileName("/"))
        assertEquals("", WorkspacePathUtils.fileName("""\"""))
        assertEquals("", WorkspacePathUtils.fileName("C:/"))
        assertEquals("", WorkspacePathUtils.fileName("""C:\"""))
    }

    @Test
    fun testToFileUriWindowsPath() {
        // Windows 反斜杠绝对路径
        assertEquals("file:///C:/Users/John/project", WorkspacePathUtils.toFileUri("""C:\Users\John\project"""))
        // Windows 正斜杠绝对路径
        assertEquals("file:///C:/Users/John/project", WorkspacePathUtils.toFileUri("C:/Users/John/project"))
        // 纠正已带前导斜杠的 Windows 盘符路径
        assertEquals("file:///C:/Users/John/project", WorkspacePathUtils.toFileUri("/C:/Users/John/project"))
        // 纠正双斜杠非法 URI 为符合 RFC 8089 规范的三斜杠 URI
        assertEquals("file:///C:/Users/John/project", WorkspacePathUtils.toFileUri("file://C:/Users/John/project"))
        // 规范三斜杠 URI 保持不变
        assertEquals("file:///C:/Users/John/project", WorkspacePathUtils.toFileUri("file:///C:/Users/John/project"))
    }

    @Test
    fun testToFileUriMacUnixPath() {
        assertEquals("file:///Users/john/project", WorkspacePathUtils.toFileUri("/Users/john/project"))
        assertEquals("file:///Users/john/project", WorkspacePathUtils.toFileUri("file:///Users/john/project"))
    }

    @Test
    fun testToFileUriPreservesRemoteProtocols() {
        val sshUri = "vscode-remote://ssh-remote+myserver/home/user/code"
        assertEquals(sshUri, WorkspacePathUtils.toFileUri(sshUri))

        val plainSsh = "ssh://user@host/path"
        assertEquals(plainSsh, WorkspacePathUtils.toFileUri(plainSsh))
    }

    @Test
    fun testSanitizeWorkspacePathWindowsDriveLetter() {
        assertEquals("C:/Users/john/project", WorkspacePathUtils.sanitizeWorkspacePath("/C:/Users/john/project"))
        assertEquals("C:/Users/john/project", WorkspacePathUtils.sanitizeWorkspacePath("file:///C:/Users/john/project"))
        assertEquals("C:/Users/john/project", WorkspacePathUtils.sanitizeWorkspacePath("""C:\Users\john\project"""))
        assertEquals("C:/Users/john/c++_project", WorkspacePathUtils.sanitizeWorkspacePath("""C:\Users\john\c++_project"""))
    }

    @Test
    fun testNormalizeWorkspaceKey() {
        assertEquals("c:/Users/john/project", WorkspacePathUtils.normalizeWorkspaceKey("C:/Users/john/project"))
        assertEquals("c:/Users/john/project", WorkspacePathUtils.normalizeWorkspaceKey("c:/Users/john/project/"))
    }

    @Test
    fun testEscapedPathsAndRemotePlusSignsKeepExistingMeaning() {
        assertEquals("/Users/test/C++ project", WorkspacePathUtils.sanitizeWorkspacePath("file://localhost/Users/test/C%2B%2B%20project/"))
        assertEquals("vscode-remote://ssh-remote+host/code", WorkspacePathUtils.sanitizeWorkspacePath("vscode-remote://ssh-remote+host/code/"))
        assertEquals(WorkspacePathUtils.UNCATEGORIZED_WORKSPACE_KEY, WorkspacePathUtils.normalizeWorkspaceKey("  "))
        assertEquals("/Users/test/project", formatDisplayPath("file:///Users/test/project", ""))
    }

    @Test
    fun testFormatDisplayPathWindows() {
        val userHome = """C:\Users\Tester"""
        assertEquals("~/my_project", formatDisplayPath("file:///C:/Users/Tester/my_project", userHome))
        assertEquals("~/my_project", formatDisplayPath("""C:\Users\Tester\my_project""", userHome))
    }

    @Test
    fun testSanitizeWorkspacePathFiltersControlCharacters() {
        val dirtyPath = "file:///Users/john/project\u0000\u000b\u001f"
        assertEquals("/Users/john/project", WorkspacePathUtils.sanitizeWorkspacePath(dirtyPath))
    }

    @Test
    fun testPureKotlinPercentDecodeUtf8ChineseAndSpecialCharacters() {
        // UTF-8 多字节中文路径百分号解码
        val chineseUri = "file:///Users/dev/%E4%B8%AD%E6%96%87%E5%B7%A5%E7%A8%8B/%E6%B5%8B%E8%AF%95"
        assertEquals("/Users/dev/中文工程/测试", WorkspacePathUtils.sanitizeWorkspacePath(chineseUri))

        // 加号符号不被误替换为空格
        val plusUri = "file:///Users/dev/C%2B%2B_project+extra"
        assertEquals("/Users/dev/C++_project+extra", WorkspacePathUtils.sanitizeWorkspacePath(plusUri))

        // 孤立百分号或非法序列容错原样保留
        val incompleteUri = "file:///Users/dev/project%2"
        assertEquals("/Users/dev/project%2", WorkspacePathUtils.sanitizeWorkspacePath(incompleteUri))
        val invalidUri = "file:///Users/dev/project%ZZ"
        assertEquals("/Users/dev/project%ZZ", WorkspacePathUtils.sanitizeWorkspacePath(invalidUri))
    }
}
