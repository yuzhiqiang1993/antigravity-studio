package com.yuzhiqiang.antigravity.host.app

import com.yuzhiqiang.antigravity.core.file.AtomicFileWriter
import com.yuzhiqiang.antigravity.core.platform.DesktopPlatformService
import com.yuzhiqiang.antigravity.host.ownership.HostOwnershipStore
import com.yuzhiqiang.antigravity.host.windows.WindowsShimBinary
import com.yuzhiqiang.antigravity.logging.AppLog
import java.io.File
import java.io.IOException
import java.nio.file.Files
import com.yuzhiqiang.antigravity.host.app.AppHostManager.HostPermissionDeniedException

internal object AppHostShimManager {

    val isWindows get() = AppHostLocator.isWindows
    val isMac get() = AppHostLocator.isMac

    fun isShimScript(file: File): Boolean {
        if (!file.exists() || !file.isFile) return false
        return runCatching {
            file.inputStream().use { input ->
                val buffer = ByteArray(1024)
                val read = input.read(buffer)
                if (read > 0) {
                    val text = String(buffer, 0, read, Charsets.UTF_8)
                    text.contains("ANTIGRAVITY_STUDIO_MANAGED_SHIM")
                } else {
                    false
                }
            }
        }.getOrDefault(false)
    }

    /**
     * 检测指定文件是否是 Studio 托管的 Shim（macOS 脚本或 Windows PE 二进制）。
     */
    fun isShimFile(file: File): Boolean {
        if (!file.exists() || !file.isFile) return false
        return if (isWindows) {
            WindowsShimBinary.isShimBinary(file) || isShimScript(file)
        } else {
            isShimScript(file)
        }
    }


    fun isShimReady(customInstallation: String? = null): Boolean {
        val candidates = AppHostLocator.getCandidateInstallations(customInstallation)
        for (root in candidates) {
            if (!root.exists()) continue
            val files = AppHostLocator.languageServerFiles(root)
            if (!files.original.isFile) continue
            if (isWindows) {
                if (isShimFile(files.languageServer)) return true
            } else if (isShimScript(files.languageServer) && files.languageServer.canExecute()) {
                return true
            }
        }
        return false
    }

    fun hasOriginalLanguageServer(customInstallation: String? = null): Boolean {
        return AppHostLocator.getCandidateInstallations(customInstallation).any { root ->
            root.exists() && AppHostLocator.languageServerFiles(root).original.isFile
        }
    }

    fun readCurrentShimContent(customInstallation: String?): String? {
        val candidates = AppHostLocator.getCandidateInstallations(customInstallation)
        for (root in candidates) {
            if (!root.exists()) continue
            val files = AppHostLocator.languageServerFiles(root)
            if (isWindows) {
                if (files.endpointConfig.exists()) {
                    return runCatching { files.endpointConfig.readText(Charsets.UTF_8) }.getOrNull()
                }
            } else {
                if (isShimScript(files.languageServer)) {
                    return runCatching { files.languageServer.readText(Charsets.UTF_8) }.getOrNull()
                }
            }
        }
        return null
    }

    /**
     * 读取当前安装的 Shim 中所配置的目标代理端点。
     *
     * - Windows 平台：从 language_server_endpoint.txt 中读取；
     * - macOS / Linux 平台：从 language_server 脚本中解析 TARGET_URL 默认值或 --cloud_code_endpoint 参数。
     */
    fun readConfiguredShimEndpoint(customInstallation: String? = null): String? {
        val candidates = AppHostLocator.getCandidateInstallations(customInstallation)
        for (root in candidates) {
            if (!root.exists()) continue
            val files = AppHostLocator.languageServerFiles(root)
            if (isWindows) {
                if (files.endpointConfig.exists()) {
                    val content = runCatching { files.endpointConfig.readText(Charsets.UTF_8).trim() }.getOrNull()
                    if (!content.isNullOrBlank() && (content.startsWith("http://") || content.startsWith("https://"))) {
                        return content
                    }
                }
            } else {
                if (isShimScript(files.languageServer)) {
                    val content = runCatching { files.languageServer.readText(Charsets.UTF_8) }.getOrNull() ?: continue
                    val match = Regex("""TARGET_URL=["'](https?://[^"']+)["']""").findAll(content).lastOrNull()
                        ?: Regex("""--cloud_code_endpoint(?:=|\s+)["']?(https?://[^\s"']+)""").find(content)
                    val endpoint = match?.groupValues?.getOrNull(1)?.trim()
                    if (!endpoint.isNullOrBlank()) {
                        return endpoint
                    }
                }
            }
        }
        return null
    }

    fun restoreShimContent(content: String, customInstallation: String?): Boolean {
        val candidates = AppHostLocator.getCandidateInstallations(customInstallation)
        var restored = false
        for (root in candidates) {
            if (!root.exists()) continue
            val files = AppHostLocator.languageServerFiles(root)
            if (isWindows) {
                val writeResult = AtomicFileWriter.writeText(
                    target = files.endpointConfig,
                    content = content,
                    permissionPolicy = AtomicFileWriter.PermissionPolicy.PRESERVE_EXISTING,
                    disallowSymlinks = true
                )
                if (writeResult.isSuccess) restored = true
            } else {
                val writeResult = AtomicFileWriter.writeText(
                    target = files.languageServer,
                    content = content,
                    permissionPolicy = AtomicFileWriter.PermissionPolicy.PRESERVE_EXISTING,
                    disallowSymlinks = true
                )
                if (writeResult.isFailure) continue
                files.languageServer.setExecutable(true, false)
                restored = true
            }
        }
        return restored
    }

    /**
     * 检测 Shim 或其未完成接入残留，供还原/修复入口使用。
     */
    fun isShimInstalled(customInstallation: String? = null): Boolean {
        return isShimReady(customInstallation) || hasOriginalLanguageServer(customInstallation)
    }

    fun hasShimResidue(customInstallation: String? = null): Boolean {
        // 包括缺少包装入口的备份，以及缺少原始备份的损坏包装器。
        return !isShimReady(customInstallation) && AppHostLocator.getCandidateInstallations(customInstallation).any { root ->
            val files = AppHostLocator.languageServerFiles(root)
            files.original.isFile || isShimFile(files.languageServer) || files.legacyCmdShim.isFile || files.endpointConfig.isFile
        }
    }


    fun copyFile(source: File, target: File): Boolean {
        if (!source.exists() || !source.isFile) return false
        // 1. 优先 APFS 快速克隆 / 原生 Files.copy
        try {
            java.nio.file.Files.copy(
                source.toPath(),
                target.toPath(),
                java.nio.file.StandardCopyOption.REPLACE_EXISTING,
                java.nio.file.StandardCopyOption.COPY_ATTRIBUTES
            )
            if (target.isFile && target.length() == source.length()) {
                return true
            }
        } catch (error: Exception) {
            AppLog.w("Host/App", error) { "Files.copy 快速克隆失败，尝试流式读写降级：${source.absolutePath} -> ${target.absolutePath}" }
        }

        // 2. 一级降级：标准流式通道读写（规避 APFS clonefile 对签名二进制的限制）
        try {
            source.inputStream().use { input ->
                target.outputStream().use { output ->
                    input.copyTo(output)
                }
            }
            if (!isWindows) {
                target.setExecutable(source.canExecute(), false)
            }
            if (target.isFile && target.length() == source.length()) {
                return true
            }
        } catch (error: Exception) {
            AppLog.w("Host/App", error) { "流式复制失败，尝试系统原生 cp 命令降级：${source.absolutePath} -> ${target.absolutePath}" }
        }

        // 3. 二级降级：非 Windows 平台调用系统原生 cp 工具
        if (!isWindows) {
            try {
                val process = ProcessBuilder("cp", "-p", source.absolutePath, target.absolutePath).start()
                if (process.waitFor() == 0 && target.isFile && target.length() == source.length()) {
                    return true
                }
            } catch (error: Exception) {
                AppLog.e("Host/App", error) { "系统 cp 命令复制失败：${source.absolutePath} -> ${target.absolutePath}" }
            }
        }

        return false
    }

    fun moveOrReplaceFile(source: File, target: File): Boolean {
        if (!source.exists()) return false
        return try {
            try {
                java.nio.file.Files.move(
                    source.toPath(),
                    target.toPath(),
                    java.nio.file.StandardCopyOption.REPLACE_EXISTING,
                    java.nio.file.StandardCopyOption.ATOMIC_MOVE
                )
                true
            } catch (_: Exception) {
                java.nio.file.Files.move(
                    source.toPath(),
                    target.toPath(),
                    java.nio.file.StandardCopyOption.REPLACE_EXISTING
                )
                true
            }
        } catch (_: Exception) {
            try {
                java.nio.file.Files.copy(
                    source.toPath(),
                    target.toPath(),
                    java.nio.file.StandardCopyOption.REPLACE_EXISTING
                )
                source.delete()
                true
            } catch (_: Exception) {
                false
            }
        }
    }

    fun buildMacShimScript(targetEndpoint: String): String {
        return """
            #!/bin/bash
            # ANTIGRAVITY_STUDIO_MANAGED_SHIM
            DIR="$(cd "$(dirname "${'$'}{BASH_SOURCE[0]}")" && pwd)"
            ORIGINAL_BIN="${'$'}DIR/language_server.original"

            TARGET_URL="${'$'}{CLOUD_CODE_URL}"
            if [ -z "${'$'}TARGET_URL" ]; then
                TARGET_URL="$(launchctl getenv CLOUD_CODE_URL 2>/dev/null)"
            fi
            if [ -z "${'$'}TARGET_URL" ]; then
                TARGET_URL="$targetEndpoint"
            fi

            ARGS=()
            SKIP_NEXT=0
            HAS_ENDPOINT=0

            for arg in "${'$'}@"; do
                if [ "${'$'}SKIP_NEXT" -eq 1 ]; then
                    ARGS+=("${'$'}TARGET_URL")
                    SKIP_NEXT=0
                    HAS_ENDPOINT=1
                    continue
                fi
                if [ "${'$'}arg" = "--cloud_code_endpoint" ]; then
                    ARGS+=("${'$'}arg")
                    SKIP_NEXT=1
                    continue
                fi
                if [[ "${'$'}arg" =~ ^--cloud_code_endpoint= ]]; then
                    ARGS+=("--cloud_code_endpoint=${'$'}TARGET_URL")
                    HAS_ENDPOINT=1
                    continue
                fi
                ARGS+=("${'$'}arg")
            done

            if [ "${'$'}HAS_ENDPOINT" -eq 0 ] && [ "${'$'}SKIP_NEXT" -eq 0 ]; then
                ARGS+=("--cloud_code_endpoint" "${'$'}TARGET_URL")
            fi

            exec "${'$'}ORIGINAL_BIN" "${'$'}{ARGS[@]}"
        """.trimIndent()
    }


    fun isPermissionException(error: Throwable?): Boolean {
        if (error == null) return false
        if (error is java.nio.file.AccessDeniedException || error is SecurityException) return true
        val msg = error.message.orEmpty()
        return msg.contains("Operation not permitted", ignoreCase = true) ||
                msg.contains("Permission denied", ignoreCase = true) ||
                msg.contains("Access is denied", ignoreCase = true) ||
                isPermissionException(error.cause)
    }

    /**
     * 安装 Language Server Shim 包装（macOS Shell 脚本或 Windows PE 二进制），将写死的 --cloud_code_endpoint 动态重写为本地代理端口。
     */
    fun installLanguageServerShim(proxyPort: Int, customInstallation: String? = null): Boolean {
        return installLanguageServerShimDetailed(proxyPort, customInstallation).isSuccess
    }

    /**
     * 安装 Language Server Shim 并返回详细结果/权限异常。
     */
    fun installLanguageServerShimDetailed(proxyPort: Int, customInstallation: String? = null): Result<Unit> {
        val candidates = AppHostLocator.getCandidateInstallations(customInstallation)
        AppLog.w("Host/App") {
            "安装 Shim：port=$proxyPort custom=${customInstallation ?: "<auto>"} candidates=${candidates.map { it.absolutePath }}"
        }
        var anySuccess = false
        var lastPermissionFailure: HostPermissionDeniedException? = null

        for (root in candidates) {
            if (!root.exists()) {
                AppLog.w("Host/App") { "跳过不存在的候选目录：${root.absolutePath}" }
                continue
            }
            val files = AppHostLocator.languageServerFiles(root)
            val binDir = files.languageServer.parentFile ?: continue
            if (!binDir.exists() && !binDir.mkdirs()) {
                AppLog.e("Host/App") { "无法创建 bin 目录：${binDir.absolutePath}" }
                continue
            }

            if (!binDir.canWrite() && isMac) {
                lastPermissionFailure = HostPermissionDeniedException(
                    hostType = com.yuzhiqiang.antigravity.host.model.HostType.APP,
                    targetPath = files.languageServer.absolutePath,
                    isMacAppBundle = true
                )
            }

            val lsFile = files.languageServer
            val origFile = files.original
            val hadOriginal = origFile.exists()
            val hadShim = isShimFile(lsFile)
            AppLog.w("Host/App") {
                "候选 ${root.absolutePath} ls=${lsFile.exists()}/${lsFile.length()} orig=${origFile.exists()}/${origFile.length()} shim=$hadShim"
            }
            val previousShimContent = if (hadShim) {
                readCurrentShimContent(customInstallation)
            } else {
                null
            }

            // 1. 备份原生二进制。macOS 优先复制，避免 rename 正在/刚退出的可执行文件触发 ETXTBSY。
            if (!origFile.exists()) {
                if (!lsFile.exists() || isShimFile(lsFile)) {
                    AppLog.e("Host/App") {
                        "无法备份 language_server：exists=${lsFile.exists()} isShim=${isShimFile(lsFile)} path=${lsFile.absolutePath}"
                    }
                    continue
                }
                val backedUp = if (isWindows) {
                    moveOrReplaceFile(lsFile, origFile)
                } else {
                    copyFile(lsFile, origFile)
                }
                if (!backedUp) {
                    AppLog.e("Host/App") { "备份 language_server 失败：${lsFile.absolutePath}" }
                    if (!binDir.canWrite()) {
                        lastPermissionFailure = HostPermissionDeniedException(
                            hostType = com.yuzhiqiang.antigravity.host.model.HostType.APP,
                            targetPath = lsFile.absolutePath,
                            isMacAppBundle = isMac
                        )
                    }
                    continue
                }
            }
            if (!origFile.exists()) {
                AppLog.e("Host/App") { "备份后仍缺少 original：${origFile.absolutePath}" }
                continue
            }

            // 2. 安装包装脚本/二进制，避免 App 进程读取到半截文件
            val targetEndpoint = "http://127.0.0.1:$proxyPort"
            val ok = if (isWindows) {
                val writeEndpointResult = AtomicFileWriter.writeText(
                    target = files.endpointConfig,
                    content = targetEndpoint,
                    permissionPolicy = AtomicFileWriter.PermissionPolicy.PRESERVE_EXISTING,
                    disallowSymlinks = true
                )
                if (writeEndpointResult.isFailure) {
                    val ex = writeEndpointResult.exceptionOrNull()
                    if (isPermissionException(ex)) {
                        lastPermissionFailure = HostPermissionDeniedException(
                            hostType = com.yuzhiqiang.antigravity.host.model.HostType.APP,
                            targetPath = files.endpointConfig.absolutePath,
                            isMacAppBundle = false,
                            cause = ex
                        )
                    }
                    AppLog.e("Host/App", ex) {
                        "写入 Windows Shim endpoint 失败：${files.endpointConfig.absolutePath}"
                    }
                }
                val writeShimOk = WindowsShimBinary.writeShimBinary(lsFile)
                if (!writeShimOk) {
                    AppLog.e("Host/App") { "写入 Windows Shim 二进制失败：${lsFile.absolutePath}" }
                }
                if (files.legacyCmdShim.exists()) {
                    files.legacyCmdShim.delete()
                }
                writeEndpointResult.isSuccess && writeShimOk && isShimFile(lsFile)
            } else {
                val scriptContent = buildMacShimScript(targetEndpoint)
                val writeResult = AtomicFileWriter.writeText(
                    target = lsFile,
                    content = scriptContent + "\n",
                    permissionPolicy = AtomicFileWriter.PermissionPolicy.PRESERVE_EXISTING,
                    disallowSymlinks = true
                )
                if (writeResult.isFailure) {
                    val ex = writeResult.exceptionOrNull()
                    if (isPermissionException(ex) || !binDir.canWrite()) {
                        lastPermissionFailure = HostPermissionDeniedException(
                            hostType = com.yuzhiqiang.antigravity.host.model.HostType.APP,
                            targetPath = lsFile.absolutePath,
                            isMacAppBundle = true,
                            cause = ex
                        )
                    }
                    AppLog.e("Host/App", ex) {
                        "写入 macOS Shim 失败：${lsFile.absolutePath}"
                    }
                }
                val executable = lsFile.setExecutable(true, false) || lsFile.canExecute()
                writeResult.isSuccess && executable && isShimScript(lsFile)
            }
            if (ok) {
                anySuccess = true
                continue
            }

            // 写入失败时撤销本轮备份或保底恢复原生二进制，避免只剩 original 导致应用损坏与状态死锁。
            if (isWindows) {
                if (files.endpointConfig.exists()) files.endpointConfig.delete()
                if (files.legacyCmdShim.exists()) files.legacyCmdShim.delete()
            }
            if (lsFile.exists() && isShimFile(lsFile)) {
                lsFile.delete()
            }
            if (!hadOriginal && origFile.exists()) {
                when {
                    !lsFile.exists() -> {
                        moveOrReplaceFile(origFile, lsFile)
                        if (!isWindows) lsFile.setExecutable(true, false)
                    }
                    !isShimFile(lsFile) -> origFile.delete()
                }
            } else if (hadShim && previousShimContent != null) {
                restoreShimContent(previousShimContent, customInstallation)
            }
            // 保底自愈：若当前依然缺失主二进制但存在备份，无论先前状态如何，强制还原原生二进制
            if (!lsFile.exists() && origFile.exists()) {
                val recovered = moveOrReplaceFile(origFile, lsFile)
                if (recovered && !isWindows) {
                    lsFile.setExecutable(true, false)
                }
                AppLog.w("Host/App") { "安装 Shim 失败，已保底自愈还原原生二进制：recovered=$recovered path=${lsFile.absolutePath}" }
            }
        }

        return if (anySuccess) {
            Result.success(Unit)
        } else if (lastPermissionFailure != null) {
            Result.failure(lastPermissionFailure)
        } else {
            Result.failure(IllegalStateException("未能成功安装 Language Server Shim 包装"))
        }
    }

    /**
     * 还原原始 language_server 二进制文件（彻底清除包装器脚本与残留备份）。
     */
    fun restoreOriginalLanguageServer(customInstallation: String? = null): Boolean {
        val candidates = AppHostLocator.getCandidateInstallations(customInstallation)
        var anyRestoredOrClean = false
        for (root in candidates) {
            if (!root.exists()) continue
            val binDir = if (isWindows) File(root, "resources/bin") else File(root, "Contents/Resources/bin")
            if (!binDir.exists()) continue

            val files = AppHostLocator.languageServerFiles(root)
            if (isWindows) {
                if (files.endpointConfig.exists()) {
                    files.endpointConfig.delete()
                }
                if (files.legacyCmdShim.exists()) {
                    files.legacyCmdShim.delete()
                }
            }

            val lsFile = files.languageServer
            val origFile = files.original

            // 2. 如果 lsFile 存在且是 shim，则删除 shim
            if (lsFile.exists() && isShimFile(lsFile)) {
                lsFile.delete()
            }

            // 3. 还原 origFile
            if (origFile.exists()) {
                if (!lsFile.exists()) {
                    val moved = moveOrReplaceFile(origFile, lsFile)
                    if (moved) {
                        if (!isWindows) lsFile.setExecutable(true, false)
                        anyRestoredOrClean = true
                    }
                } else if (!isShimFile(lsFile)) {
                    // lsFile 存在且是正常二进制，origFile 只是多余备份，直接清理
                    origFile.delete()
                    anyRestoredOrClean = true
                }
            } else if (lsFile.exists() && !isShimFile(lsFile)) {
                anyRestoredOrClean = true
            }
        }
        return anyRestoredOrClean || candidates.none { it.exists() }
    }

    /**
     * 检测 Antigravity App 是否正在运行（精确匹配 App 进程并排除 IDE 进程）。
     */

    fun restoreLegacyIntegration(customInstallation: String?): Result<Unit> = runCatching {
        if (isShimReady(customInstallation) || hasShimResidue(customInstallation)) {
            check(!AppHostManager.isRunning(customInstallation)) { "请先退出 Antigravity App，再迁移历史包装器" }
            check(AppHostLocator.getCandidateInstallations(customInstallation).none { root ->
                val files = AppHostLocator.languageServerFiles(root)
                isShimFile(files.languageServer) && !files.original.isFile
            }) { "历史包装器缺少原始备份，请重新安装 Antigravity App" }
            check(restoreOriginalLanguageServer(customInstallation) &&
                    !isShimReady(customInstallation) && !hasShimResidue(customInstallation)) {
                "历史 App 包装器恢复失败，请手动恢复原始 Language Server 或重新安装 App"
            }
        }
    }

    /** 仅停用 App 专属启动设置，外部环境与 CLI 设置保持不变。 */

}
