package com.yuzhiqiang.antigravity.host.app

import com.yuzhiqiang.antigravity.core.platform.ProcessCommand
import java.io.File

internal data class LanguageServerFiles(
    val languageServer: File,
    val original: File,
    val endpointConfig: File,
    val legacyCmdShim: File
)

internal object AppHostLocator {

    private val osName = System.getProperty("os.name", "").lowercase()
    val isWindows = osName.contains("win")
    val isMac = osName.contains("mac")

    fun isInstalled(customInstallation: String? = null): Boolean {
        if (!customInstallation.isNullOrBlank()) {
            val file = File(customInstallation.trim())
            if (file.exists()) {
                if (file.isFile) return true
                if (isInstallationComplete(file) || AppHostShimManager.isShimInstalled(customInstallation)) return true
            }
        }
        return getCandidateInstallations(customInstallation).any { root ->
            isInstallationComplete(root) || AppHostShimManager.isShimInstalled(root.absolutePath)
        }
    }

    fun getCandidateInstallations(customInstallation: String? = null): List<File> {
        val customRoot = customInstallation?.trim()
            ?.takeIf { it.isNotEmpty() }
            ?.let(::normalizeCustomInstallation)
        if (customRoot != null) {
            return listOf(customRoot)
        }
        val userHome = System.getProperty("user.home", "")
        val candidates = if (isWindows) {
            val localAppData = System.getenv("LOCALAPPDATA") ?: "$userHome/AppData/Local"
            val programFiles = System.getenv("ProgramFiles") ?: "C:\\Program Files"
            val standardList = buildList {
                add(File(localAppData, "Programs/Antigravity"))
                add(File(localAppData, "Programs/antigravity"))
                add(File(programFiles, "Antigravity"))
                System.getenv("ProgramFiles(x86)")?.let { add(File(it, "Antigravity")) }
            }
            // 优先直接检测标准路径是否存在，若已命中则直接返回，避免无谓启动 reg.exe 子进程查询注册表
            val existing = standardList.filter(File::exists)
            if (existing.isNotEmpty()) {
                existing
            } else {
                standardList + discoverWindowsInstallations("Antigravity.exe")
            }
        } else if (isMac) {
            val standardList = buildList {
                add(File("/Applications/Antigravity.app"))
                add(File("$userHome/Applications/Antigravity.app"))
                add(File("/Applications/Antigravity App.app"))
                add(File("$userHome/Applications/Antigravity App.app"))
            }
            val existing = standardList.filter(File::exists)
            if (existing.isNotEmpty()) {
                existing
            } else {
                standardList + discoverMacApplications("com.google.antigravity")
            }
        } else {
            buildList {
                add(File("/opt/antigravity"))
                add(File("/usr/share/antigravity"))
                add(File(userHome, ".local/share/antigravity"))
            }
        }
        return candidates.filterNot { file ->
            val path = file.absolutePath.replace('\\', '/')
            path.contains("/Antigravity IDE", ignoreCase = true) ||
                    path.contains("/Antigravity-IDE", ignoreCase = true) ||
                    path.contains("/Antigravity Studio", ignoreCase = true)
        }.distinct()
    }


    fun getLanguageServerFile(customInstallation: String? = null): File? {
        val candidates = getCandidateInstallations(customInstallation)
        for (root in candidates) {
            if (!root.exists()) continue
            val files = languageServerFiles(root)
            if (files.languageServer.exists() || files.original.exists()) {
                return files.languageServer
            }
        }
        return null
    }

    fun getOriginalLanguageServerFile(customInstallation: String? = null): File? {
        val candidates = getCandidateInstallations(customInstallation)
        for (root in candidates) {
            if (!root.exists()) continue
            val files = languageServerFiles(root)
            if (files.original.exists()) {
                return files.original
            }
        }
        return null
    }

    fun languageServerFiles(root: File): LanguageServerFiles {
        val binDir = if (isWindows) File(root, "resources/bin") else File(root, "Contents/Resources/bin")
        return LanguageServerFiles(
            languageServer = if (isWindows) File(binDir, "language_server.exe") else File(binDir, "language_server"),
            original = if (isWindows) File(binDir, "language_server.original.exe") else File(
                binDir,
                "language_server.original"
            ),
            endpointConfig = File(binDir, "language_server_endpoint.txt"),
            legacyCmdShim = File(binDir, "language_server.cmd")
        )
    }

    fun detectVersion(customInstallation: String? = null): String? {
        val candidates = getCandidateInstallations(customInstallation)
        for (root in candidates) {
            if (!root.exists()) continue
            val infoPlist = File(root, "Contents/Info.plist")
            if (infoPlist.exists()) {
                val content = runCatching { infoPlist.readText() }.getOrNull() ?: continue
                val match = Regex("<key>CFBundleShortVersionString</key>\\s*<string>([^<]+)</string>").find(content)
                    ?: Regex("<key>CFBundleVersion</key>\\s*<string>([^<]+)</string>").find(content)
                if (match != null) {
                    return match.groupValues[1].trim()
                }
            }
            val packageJson = File(root, "resources/app/package.json")
            if (packageJson.exists()) {
                val content = runCatching { packageJson.readText() }.getOrNull() ?: continue
                val match = Regex("\"version\"\\s*:\\s*\"([^\"]+)\"").find(content)
                if (match != null) {
                    return match.groupValues[1].trim()
                }
            }
        }
        return null
    }


    fun normalizeCustomInstallation(customInstallation: String): File {
        val customFile = File(customInstallation.trim())
        val appRoot = generateSequence(customFile) { it.parentFile }
            .firstOrNull { it.name.endsWith(".app", ignoreCase = true) }
        if (appRoot != null) return appRoot

        if (customFile.isDirectory) return customFile

        // macOS 的文件选择器也可能返回 App 主可执行文件，而测试/便携包不一定带 .app 后缀。
        val macContents = customFile.parentFile?.takeIf { it.name.equals("MacOS", ignoreCase = true) }
            ?.parentFile
            ?.takeIf { it.name.equals("Contents", ignoreCase = true) }
        if (!isWindows && macContents != null) {
            return macContents.parentFile ?: macContents
        }

        // Windows 可执行文件路径的父目录就是安装根目录。
        return customFile.parentFile ?: customFile
    }


    fun findApplicationRoot(customInstallation: String?): File? {
        val customPath = customInstallation?.trim()?.takeIf(String::isNotEmpty) ?: return null
        return normalizeCustomInstallation(customPath)
    }

    fun resolveCanonicalPath(file: File): String {
        return try {
            file.canonicalPath
        } catch (_: Exception) {
            file.absolutePath
        }
    }

    fun isInstallationComplete(root: File): Boolean {
        if (!root.exists() || !root.isDirectory) return false
        return when {
            isWindows -> File(root, "Antigravity.exe").isFile || File(root, "_/Antigravity.exe").isFile
            else -> File(root, "Contents/MacOS/Antigravity").isFile ||
                    File(root, "Contents/MacOS/Antigravity App").isFile ||
                    File(root, "Contents/MacOS/Electron").isFile ||
                    File(root, "antigravity").isFile
        }
    }

    fun discoverMacApplications(bundleId: String): List<File> {
        return try {
            val result = ProcessCommand.runCommand(
                "/usr/bin/mdfind", "-0", "kMDItemCFBundleIdentifier == '$bundleId'",
                timeoutSeconds = 3
            )
            if (!result.isSuccess && result.output.isBlank()) return emptyList()
            result.output
                .split('\u0000')
                .filter { it.isNotBlank() }
                .map(::File)
        } catch (_: Exception) {
            emptyList()
        }
    }

    internal fun parseRegistryAppPath(output: String): String? {
        return output.lineSequence()
            .firstOrNull { it.contains("REG_SZ") || it.contains("REG_EXPAND_SZ") }
            ?.let { line ->
                line.substringAfter("REG_EXPAND_SZ", "")
                    .ifBlank { line.substringAfter("REG_SZ", "") }
                    .trim()
                    .removeSurrounding("\"")
            }
            ?.takeIf { it.isNotEmpty() }
    }

    fun discoverWindowsInstallations(executableName: String): List<File> {
        if (!isWindows) return emptyList()
        return try {
            listOf(
                "HKCU\\Software\\Microsoft\\Windows\\CurrentVersion\\App Paths\\$executableName",
                "HKLM\\Software\\Microsoft\\Windows\\CurrentVersion\\App Paths\\$executableName"
            ).mapNotNull { key ->
                val result = ProcessCommand.runCommand("reg", "query", key, "/ve", timeoutSeconds = 3)
                if (!result.isSuccess && result.output.isBlank()) return@mapNotNull null
                parseRegistryAppPath(result.output)
                    ?.let(::File)
                    ?.let { if (it.isFile) it.parentFile else it }
            }
        } catch (_: Exception) {
            emptyList()
        }
    }
}
