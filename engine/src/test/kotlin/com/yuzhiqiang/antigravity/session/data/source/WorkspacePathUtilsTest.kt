package com.yuzhiqiang.antigravity.session.data.source

import com.yuzhiqiang.antigravity.session.data.source.WorkspacePathUtils.formatDisplayPath
import kotlin.test.*

class WorkspacePathUtilsTest {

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
    fun testFormatDisplayPathWindows() {
        val originalUserHome = System.getProperty("user.home")
        try {
            System.setProperty("user.home", """C:\Users\Tester""")
            val result = formatDisplayPath("file:///C:/Users/Tester/my_project")
            assertEquals("~/my_project", result)

            val resultBackslash = formatDisplayPath("""C:\Users\Tester\my_project""")
            assertEquals("~/my_project", resultBackslash)
        } finally {
            if (originalUserHome != null) {
                System.setProperty("user.home", originalUserHome)
            }
        }
    }
}
