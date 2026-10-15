package com.yuzhiqiang.antigravity.host.version

import com.yuzhiqiang.antigravity.core.platform.ProcessCommand
import java.io.File
import java.io.RandomAccessFile
import java.nio.ByteBuffer
import java.nio.ByteOrder

private val MACOS_SHORT_VERSION_REGEX = Regex("<key>CFBundleShortVersionString</key>\\s*<string>([^<]+)</string>")
private val MACOS_BUNDLE_VERSION_REGEX = Regex("<key>CFBundleVersion</key>\\s*<string>([^<]+)</string>")
private val PACKAGE_JSON_VERSION_REGEX = Regex("\"version\"\\s*:\\s*\"([^\"]+)\"")

internal fun readInstalledHostVersion(target: File): String? {
    if (!target.exists()) return null

    val isWindows = System.getProperty("os.name", "").lowercase().contains("win")

    // 若 target 直接是指向可执行文件
    if (target.isFile) {
        if (isWindows && target.extension.equals("exe", ignoreCase = true)) {
            readPeVersion(target)?.let { return it }
        }
        val parent = target.parentFile ?: return null
        return readInstalledHostVersion(parent)
    }

    // 1. macOS App Bundle 优先：Contents/Info.plist
    val infoPlist = File(target, "Contents/Info.plist")
    if (infoPlist.exists()) {
        val content = runCatching { infoPlist.readText() }.getOrNull()
        if (content != null) {
            val match = MACOS_SHORT_VERSION_REGEX.find(content)
                ?: MACOS_BUNDLE_VERSION_REGEX.find(content)
            if (match != null) return match.groupValues[1].trim()
        }
    }

    // 2. 解包 Electron 应用：resources/app/package.json
    val packageJsonCandidates = listOf(
        File(target, "resources/app/package.json"),
        File(target, "Contents/Resources/app/package.json")
    )
    for (pkgJson in packageJsonCandidates) {
        if (pkgJson.exists()) {
            val content = runCatching { pkgJson.readText() }.getOrNull()
            if (content != null) {
                val match = PACKAGE_JSON_VERSION_REGEX.find(content)
                if (match != null) return match.groupValues[1].trim()
            }
        }
    }

    // 3. 打包 Electron 归档：resources/app.asar（跨平台支持 Windows/Linux/macOS）
    val asarCandidates = listOf(
        File(target, "resources/app.asar"),
        File(target, "Contents/Resources/app.asar")
    )
    for (asar in asarCandidates) {
        if (asar.exists()) {
            readVersionFromAsar(asar)?.let { return it }
        }
    }

    // 4. Windows 平台特有：从主可执行文件 (.exe) 提取 PE VERSIONINFO（零子进程 JNA 极速提取）
    if (isWindows) {
        val exeCandidates = listOf(
            File(target, "Antigravity.exe"),
            File(target, "_/Antigravity.exe"),
            File(target, "Antigravity IDE.exe"),
            File(target, "_/Antigravity IDE.exe")
        ) + (target.listFiles { f -> f.isFile && f.extension.equals("exe", ignoreCase = true) }?.toList() ?: emptyList())

        for (exe in exeCandidates.distinct()) {
            if (exe.exists()) {
                readPeVersion(exe)?.let { return it }
            }
        }

        // 5. Windows 平台终极兜底：PowerShell 查询 VersionInfo
        for (exe in exeCandidates.distinct()) {
            if (exe.exists()) {
                readVersionViaPowershell(exe)?.let { return it }
            }
        }
    }

    return null
}

/**
 * 从 Electron asar 归档中提取 package.json 内声明的 version 字段。
 *
 * asar 格式（Pickle 规范）：
 * - 0..3: uint32 (4)
 * - 4..7: uint32 headerSize
 * - 8..11: uint32 headerPayloadSize
 * - 12..15: uint32 jsonSize
 * - 16..16+jsonSize: JSON 描述头（记录各文件的 offset 和 size）
 * - 紧接其后为文件数据区（dataOffset = 8 + headerSize）
 */
internal fun readVersionFromAsar(asarFile: File): String? {
    if (!asarFile.exists() || !asarFile.isFile || asarFile.length() < 16) return null
    return runCatching {
        RandomAccessFile(asarFile, "r").use { raf ->
            val headerBytes = ByteArray(16)
            raf.readFully(headerBytes)
            val buf = ByteBuffer.wrap(headerBytes).order(ByteOrder.LITTLE_ENDIAN)
            val magic = buf.int
            if (magic != 4) return null
            val headerSize = buf.int
            val payloadSize = buf.int
            val jsonSize = buf.int
            if (jsonSize <= 0 || jsonSize > 20 * 1024 * 1024) return null

            val jsonBytes = ByteArray(jsonSize)
            raf.readFully(jsonBytes)
            val jsonStr = String(jsonBytes, Charsets.UTF_8)

            val dataOffset = 8L + headerSize

            val match = Regex(""""package\.json"\s*:\s*\{[^}]*?"size"\s*:\s*(\d+)[^}]*?"offset"\s*:\s*"(\d+)"""").find(jsonStr)
                ?: Regex(""""package\.json"\s*:\s*\{[^}]*?"offset"\s*:\s*"(\d+)"[^}]*?"size"\s*:\s*(\d+)"""").find(jsonStr)

            if (match != null) {
                val sizeVal: Int
                val offsetVal: Long
                if (match.value.indexOf("size") < match.value.indexOf("offset")) {
                    sizeVal = match.groupValues[1].toIntOrNull() ?: 0
                    offsetVal = match.groupValues[2].toLongOrNull() ?: -1L
                } else {
                    offsetVal = match.groupValues[1].toLongOrNull() ?: -1L
                    sizeVal = match.groupValues[2].toIntOrNull() ?: 0
                }

                if (sizeVal in 1..65536 && offsetVal >= 0) {
                    val targetPos = dataOffset + offsetVal
                    if (targetPos + sizeVal <= raf.length()) {
                        raf.seek(targetPos)
                        val pkgBytes = ByteArray(sizeVal)
                        raf.readFully(pkgBytes)
                        val pkgText = String(pkgBytes, Charsets.UTF_8)
                        val verMatch = PACKAGE_JSON_VERSION_REGEX.find(pkgText)
                        if (verMatch != null) {
                            return verMatch.groupValues[1].trim()
                        }
                    }
                }
            }
            null
        }
    }.getOrNull()
}

/**
 * 通过 Windows API (JNA VersionUtil) 零子进程直接读取 PE 可执行文件的 VERSIONINFO 资源。
 */
internal fun readPeVersion(exeFile: File): String? {
    if (!exeFile.exists() || !exeFile.isFile) return null
    if (!System.getProperty("os.name", "").lowercase().contains("win")) return null
    return runCatching {
        val info = com.sun.jna.platform.win32.VersionUtil.getFileVersionInfo(exeFile.absolutePath) ?: return null
        val pMajor = info.productVersionMajor
        val pMinor = info.productVersionMinor
        val pRev = info.productVersionRevision
        val pBuild = info.productVersionBuild

        val (major, minor, rev, build) = if (pMajor != 0 || pMinor != 0 || pRev != 0 || pBuild != 0) {
            listOf(pMajor, pMinor, pRev, pBuild)
        } else {
            listOf(info.fileVersionMajor, info.fileVersionMinor, info.fileVersionRevision, info.fileVersionBuild)
        }

        if (major != 0 || minor != 0 || rev != 0) {
            if (build == 0) "$major.$minor.$rev" else "$major.$minor.$rev.$build"
        } else null
    }.getOrNull()
}

/**
 * 通过 PowerShell 提取可执行文件元数据 ProductVersion（Windows 终极兜底）。
 */
internal fun readVersionViaPowershell(exeFile: File): String? {
    if (!exeFile.exists() || !exeFile.isFile) return null
    if (!System.getProperty("os.name", "").lowercase().contains("win")) return null
    return runCatching {
        val result = ProcessCommand.runCommand(
            "powershell.exe", "-NoProfile", "-NonInteractive", "-ExecutionPolicy", "Bypass", "-Command",
            "(Get-Item -LiteralPath '${exeFile.absolutePath}').VersionInfo.ProductVersion",
            timeoutSeconds = 3
        )
        if (result.isSuccess && result.output.isNotBlank()) {
            val ver = result.output.trim().lines().firstOrNull()?.trim()
            ver?.takeIf { it.isNotEmpty() && it.first().isDigit() }
        } else null
    }.getOrNull()
}
