plugins {
    // this is necessary to avoid the plugins to be loaded multiple times
    // in each subproject's classloader
    alias(libs.plugins.composeMultiplatform) apply false
    alias(libs.plugins.composeCompiler) apply false
    alias(libs.plugins.kotlinJvm) apply false
    alias(libs.plugins.kotlinSerialization) apply false
    alias(libs.plugins.ksp) apply false
    alias(libs.plugins.androidxRoom) apply false
}


abstract class CheckUnusedTask : DefaultTask() {
    @get:Internal
    abstract val rootDirProp: DirectoryProperty

    @TaskAction
    fun check() {
        println("==================================================")
        println(" 🔍 开始通过 Gradle 检测项目中冗余资源与代码...")
        println("==================================================")

        val projectDir = rootDirProp.get().asFile
        val moduleDirs = listOf(
            File(projectDir, "core/model"),
            File(projectDir, "core/contracts"),
            File(projectDir, "core/runtime"),
            File(projectDir, "core/network"),
            File(projectDir, "core/i18n"),
            File(projectDir, "data"),
            File(projectDir, "proxy"),
            File(projectDir, "application"),
            File(projectDir, "host"),
            File(projectDir, "ui"),
            File(projectDir, "desktopApp")
        )

        val ktFiles = moduleDirs.flatMap { dir ->
            dir.walkTopDown()
                .filter { it.isFile && it.extension == "kt" && !it.path.contains("/build/") }
                .toList()
        }
        val allKtContent = ktFiles.associate { it to it.readText(Charsets.UTF_8) }

        // 1. Compose 资源检测 (ui/src/main/composeResources/drawable)
        println("\n[1/4] 检测 Compose Resources 资源使用情况...")
        val composeDrawableDir = File(projectDir, "ui/src/main/composeResources/drawable")
        val unusedComposeResources = mutableListOf<File>()

        if (composeDrawableDir.exists() && composeDrawableDir.isDirectory) {
            val resourceFiles = composeDrawableDir.listFiles()?.filter { it.isFile }.orEmpty()
            for (resFile in resourceFiles) {
                val baseName = resFile.nameWithoutExtension.replace('-', '_').replace('.', '_')
                val accessorRef = "Res.drawable.$baseName"

                // Compose 资源必须通过 Res.drawable.* 进行类型安全访问
                val hasAccessorUsage = allKtContent.values.any { it.contains(accessorRef) }

                if (!hasAccessorUsage) {
                    unusedComposeResources.add(resFile)
                    println("  ❌ 未使用的 Compose 资源: ${resFile.relativeTo(projectDir).path} (代码无 $accessorRef 引用)")
                } else {
                    println("  ✅ 正在使用: ${resFile.name} (引用: $accessorRef)")
                }
            }
        }
        if (unusedComposeResources.isEmpty()) {
            println("  🎉 未发现多余无用的 Compose 资源！")
        }

        // 2. 垃圾与崩溃日志检测
        println("\n[2/4] 检测系统与编译临时垃圾文件...")
        val junkFiles = mutableListOf<File>()
        projectDir.walkTopDown()
            .filter { file ->
                val path = file.path
                !path.contains("/.git/") && !path.contains("/build/") && !path.contains("/.gradle/") &&
                (file.name == ".DS_Store" || file.name.startsWith("hs_err_pid"))
            }
            .forEach { junk ->
                junkFiles.add(junk)
                println("  ❌ 临时垃圾文件: ${junk.relativeTo(projectDir).path}")
            }
        if (junkFiles.isEmpty()) {
            println("  🎉 未发现系统垃圾/崩溃日志文件！")
        }

        // 3. 废弃文件黑名单检测（防死灰复燃）
        println("\n[3/4] 检测已废弃代码文件黑名单（防死灰复燃）...")
        val forbiddenRemovedFiles = listOf(
            "ui/src/main/kotlin/com/yuzhiqiang/antigravity/ui/components/CompactDualQuotaBar.kt",
            "ui/src/main/kotlin/com/yuzhiqiang/antigravity/ui/components/AccountHealthDotList.kt",
            "ui/src/main/kotlin/com/yuzhiqiang/antigravity/ui/components/ModelQuotaBar.kt",
            "ui/src/main/kotlin/com/yuzhiqiang/antigravity/ui/components/DetailedQuotaPoolBlock.kt",
            "ui/src/main/kotlin/com/yuzhiqiang/antigravity/ui/screens/usage/UsageActivityHeatmap.kt",
            "proxy/src/main/kotlin/com/yuzhiqiang/antigravity/proxy/server/ProxyAccessTokenStore.kt",
            "proxy/src/main/kotlin/com/yuzhiqiang/antigravity/proxy/server/ProxyEndpoint.kt",
            "proxy/src/main/kotlin/com/yuzhiqiang/antigravity/proxy/checkpoint/Checkpointer.kt",
            "host/src/main/kotlin/com/yuzhiqiang/antigravity/host/process/ProcessDetector.kt",
            "ui/src/main/kotlin/com/yuzhiqiang/antigravity/ui/screens/usage/UsageComponents.kt"
        )
        val orphanFiles = mutableListOf<File>()
        for (relPath in forbiddenRemovedFiles) {
            val file = File(projectDir, relPath)
            if (file.exists()) {
                orphanFiles.add(file)
                println("  ❌ 废弃文件死灰复燃: $relPath (该文件已被重构废弃，禁止重新引入)")
            }
        }
        if (orphanFiles.isEmpty()) {
            println("  🎉 未发现已废弃文件死灰复燃！")
        }

        // 4. 死代码/废弃函数检测
        println("\n[4/4] 检测私有死函数与废弃方法...")
        val deadFunctions = mutableListOf<String>()
        val deadCodeSignatures = listOf(
            Triple("ui/src/main/kotlin/com/yuzhiqiang/antigravity/ui/theme/StudioThemeColors.kt", "claudeStatusBadge", "未使用的 Claude 状态徽章计算方法"),
            Triple("data/src/main/kotlin/com/yuzhiqiang/antigravity/data/network/AccountHttpClientRegistry.kt", "invalidate", "未使用的代理失效清理方法"),
            Triple("core/model/src/main/kotlin/com/yuzhiqiang/antigravity/domain/model/proxy/NeutralTypes.kt", "NeutralToolCall", "未使用的冗余中立 ToolCall 数据模型"),
            Triple("core/model/src/main/kotlin/com/yuzhiqiang/antigravity/domain/model/usage/UsageModels.kt", "WeekdayUsageBucket", "未使用的星期分布聚合桶模型"),
            Triple("host/src/main/kotlin/com/yuzhiqiang/antigravity/host/app/AppHostManager.kt", "buildWindowsShimScript", "废弃的 Windows 命令脚本生成（已由 WindowsShimBinary 替代）"),
            Triple("host/src/main/kotlin/com/yuzhiqiang/antigravity/host/ownership/HostOwnershipStore.kt", "buildEnvironmentReceipt", "未使用的私有收据构建方法（已内联构建）"),
            Triple("host/src/main/kotlin/com/yuzhiqiang/antigravity/host/credentials/SystemCredentialInjector.kt", "ERROR_NOT_FOUND", "未使用的私有常量定义"),
            Triple("core/model/src/main/kotlin/com/yuzhiqiang/antigravity/domain/model/ReasoningMappingSupport.kt", "parseLevel", "未使用的私有推理等级解析方法"),
            Triple("core/model/src/main/kotlin/com/yuzhiqiang/antigravity/domain/model/ModelCompressionPolicy.kt", "preset200k", "废弃的 Checkpointer 压缩预设工厂方法"),
            Triple("core/model/src/main/kotlin/com/yuzhiqiang/antigravity/domain/model/ModelIdentity.kt", "configuredModelDisplayName", "废弃的模型展示名称方法（已由 ModelDisplayNameResolver 替代）"),
            Triple("core/model/src/main/kotlin/com/yuzhiqiang/antigravity/domain/model/ModelIdentity.kt", "reasoningLabel", "未使用的私有推理等级展示方法"),
            Triple("data/src/main/kotlin/com/yuzhiqiang/antigravity/data/auth/GoogleAuthService.kt", "clearOAuthFlow", "未使用的私有 OAuth 清理方法"),
            Triple("data/src/main/kotlin/com/yuzhiqiang/antigravity/data/auth/GoogleAuthService.kt", "GoogleTokenResponse", "未使用的 Google 响应反序列化类（已由手动提取替代）"),
            Triple("host/src/main/kotlin/com/yuzhiqiang/antigravity/host/credentials/HostAccountDetector.kt", "isMacOs", "未使用的私有操作系统探测方法"),
            Triple("host/src/main/kotlin/com/yuzhiqiang/antigravity/host/credentials/HostAccountDetector.kt", "detectIdeActiveEmail", "未使用的废弃 IDE 邮箱探测方法"),
            Triple("host/src/main/kotlin/com/yuzhiqiang/antigravity/host/credentials/HostAccountDetector.kt", "resolveSharedExternalCredentialsFile", "废弃的共享凭据文件定位方法"),
            Triple("host/src/main/kotlin/com/yuzhiqiang/antigravity/host/session/source/AgyHubSummariesDecoder.kt", "fun sanitizeWorkspace(", "未使用的私有工作空间净化方法"),
            Triple("host/src/main/kotlin/com/yuzhiqiang/antigravity/host/session/sync/SessionHostSyncService.kt", "val httpClient", "未使用的私有 HTTP 客户端实例"),
            Triple("proxy/src/main/kotlin/com/yuzhiqiang/antigravity/proxy/adapters/ProviderAdapter.kt", "readLimitedResponseBytes", "已废弃未使用的响应读取包装方法"),
            Triple("proxy/src/main/kotlin/com/yuzhiqiang/antigravity/proxy/encoder/ResponseEncoder.kt", "encodeChunkToGeminiSse", "已废弃未使用的无状态流编码方法（已由 newStreamEncoder 替代）"),
            Triple("proxy/src/main/kotlin/com/yuzhiqiang/antigravity/proxy/server/OfficialPassthroughUsage.kt", "extractUsageFromSseBuffer", "已废弃未使用的包装方法"),
            Triple("ui/src/main/kotlin/com/yuzhiqiang/antigravity/ui/screens/usage/UsageKpiGrid.kt", "TokenCompositionBar", "未使用的废弃 Token 构成条组件"),
            Triple("ui/src/main/kotlin/com/yuzhiqiang/antigravity/ui/screens/usage/UsageSkeletonDashboard.kt", "ActivityHeatmapSkeleton", "废弃的热力图骨架"),
            Triple("ui/src/main/kotlin/com/yuzhiqiang/antigravity/ui/screens/usage/UsageSkeletonDashboard.kt", "TopConversationsSkeleton", "废弃的会话排行骨架"),
            Triple("ui/src/main/kotlin/com/yuzhiqiang/antigravity/ui/components/StudioAccountCardBadges.kt", "servingBorder", "已由 studioMarqueeBorder 替代的废弃修饰符"),
            Triple("ui/src/main/kotlin/com/yuzhiqiang/antigravity/ui/dialogs/policy/PolicyPresetTab.kt", "minCapacity", "未使用的枚举容量属性"),
            Triple("ui/src/main/kotlin/com/yuzhiqiang/antigravity/ui/screens/ActivityLogBadges.kt", "formatLogTime", "未使用的日志时间包装函数"),
            Triple("ui/src/main/kotlin/com/yuzhiqiang/antigravity/ui/screens/ActivityLogBadges.kt", "MetricPill", "已废弃的指标胶囊组件"),
            Triple("ui/src/main/kotlin/com/yuzhiqiang/antigravity/ui/screens/ActivityLogBadges.kt", "ActivityTokenMetricsRow", "已被新指标栏替代的内部组件"),
            Triple("ui/src/main/kotlin/com/yuzhiqiang/antigravity/ui/screens/overview/OverviewTopologySection.kt", "rememberAnimatedOffset", "未接入拓扑图连线的私有动画函数"),
            Triple("proxy/src/main/kotlin/com/yuzhiqiang/antigravity/proxy/activity/ClientSourceDetector.kt", "NON_ALPHANUMERIC_REGEX", "未使用的客户端探测正则常量"),
            Triple("proxy/src/main/kotlin/com/yuzhiqiang/antigravity/proxy/server/OfficialPassthroughRequestSupport.kt", "containsAsciiBytes", "未使用的 ASCII 字节比对工具方法"),
            Triple("proxy/src/main/kotlin/com/yuzhiqiang/antigravity/proxy/server/LocalProxyServer.kt", "PayloadTooLargeException", "已被临时文件自适应溢出替代的废弃异常类"),
            Triple("data/src/main/kotlin/com/yuzhiqiang/antigravity/data/session/title/LlmTitleResponseParser.kt", "parseLlmTitleStream", "未引用的单数流式标题解析函数"),
            Triple("application/src/main/kotlin/com/yuzhiqiang/antigravity/services/routing/RouteTopologyCoordinator.kt", "parseHostType", "未使用的宿主类型解析私有函数")
        )

        for ((relPath, symbol, reason) in deadCodeSignatures) {
            val file = File(projectDir, relPath)
            if (file.exists() && file.readText().contains(symbol)) {
                deadFunctions.add("$relPath -> $symbol ($reason)")
                println("  ❌ 死代码/废弃函数: $symbol in $relPath")
                println("     原因: $reason")
            }
        }
        if (deadFunctions.isEmpty()) {
            println("  🎉 未发现死代码/废弃函数！")
        }

        println("\n==================================================")
        val totalIssues = unusedComposeResources.size + junkFiles.size + orphanFiles.size + deadFunctions.size
        if (totalIssues > 0) {
            println(" ⚠️ 检测完成：共发现 $totalIssues 处冗余项目：")
            println("   - 未使用的 Compose 资源: ${unusedComposeResources.size} 个")
            println("   - 垃圾与崩溃日志文件: ${junkFiles.size} 个")
            println("   - 孤立废弃代码文件: ${orphanFiles.size} 个")
            println("   - 私有死代码/废弃函数: ${deadFunctions.size} 处")
            println("==================================================")
            throw GradleException("checkUnused 检测到 $totalIssues 处违反资源、临时文件或废弃代码规则的问题")
        } else {
            println(" ✅ 检测完成：未发现违反已配置规则的资源、临时文件或废弃代码！")
            println("==================================================")
        }
    }
}

tasks.register<CheckUnusedTask>("checkUnused") {
    group = "verification"
    description = "检测项目中冗余无用的代码、Compose 资源及临时文件"
    rootDirProp.set(layout.projectDirectory)
}

abstract class CheckModuleArchitecture : DefaultTask() {
    @get:Input
    val contractsOnly: Property<Boolean> = project.objects.property(Boolean::class.java).convention(false)
    @get:InputFiles
    @get:PathSensitive(PathSensitivity.RELATIVE)
    abstract val sources: ConfigurableFileCollection

    @get:Input
    abstract val forbiddenImports: ListProperty<String>

    /**
     * 精确到完整符号名的例外清单（如 `java.text.Normalizer`）。
     * 命中例外时不再对同名前缀的 import 报错；仅用于经论证必须保留的 JVM 专有能力。
     */
    @get:Input
    val forbiddenImportExceptions: ListProperty<String> = project.objects.listProperty(String::class.java).convention(emptyList())

    @get:Input
    val forbiddenPatterns: ListProperty<String> = project.objects.listProperty(String::class.java).convention(emptyList())

    @get:Input
    abstract val allowedPackages: ListProperty<String>

    @get:Input
    abstract val allowedProjects: ListProperty<String>

    @get:Input
    abstract val actualProjects: ListProperty<String>

    @TaskAction
    fun check() {
        val violations = mutableListOf<String>()
        actualProjects.get().filterNot { it in allowedProjects.get() }.forEach {
            violations += "Forbidden project dependency: $it"
        }
        val importPattern = Regex("^\\s*import\\s+([^\\s;]+)")
        val packagePattern = Regex("^\\s*package\\s+([\\w.]+)")
        val exemptPrefixes = forbiddenImportExceptions.get()
        val forbiddenReferencePatterns = forbiddenImports.get().map { forbidden ->
            forbidden to Regex("(?<![\\w.])${Regex.escape(forbidden)}(?=\\.|\\b)")
        }
        // 从代码中剔除被豁免的完整符号，剩余部分仍参与违规检测，避免同行其它违规被掩盖。
        fun stripExemptSymbols(code: String): String =
            exemptPrefixes.fold(code) { acc, exempt ->
                acc.replace(Regex("(?<![\\w.])${Regex.escape(exempt)}(?=\\.|\\b)"), "")
            }
        sources.files.forEach { file ->
            file.useLines { lines ->
                lines.forEachIndexed { index, line ->
                    if (contractsOnly.get() && (
                        Regex("^\\s*(?:(?:public|internal)\\s+)?(?:class|object)\\s+").containsMatchIn(line) ||
                        Regex("\\bvar\\s+\\w+\\s*[:=]").containsMatchIn(line)
                    )) {
                        violations += "${file.name}:${index + 1}: Contract cannot own mutable state or implementation"
                    }
                    val declaredPackage = packagePattern.find(line)?.groupValues?.get(1)
                    val pathPackage = file.invariantSeparatorsPath.substringAfter("/src/main/kotlin/")
                        .substringBeforeLast('/').replace('/', '.')
                    if (declaredPackage != null && declaredPackage != pathPackage) {
                        violations += "${file.name}:${index + 1}: package $declaredPackage does not match directory $pathPackage"
                    }
                    if (declaredPackage != null && allowedPackages.get().none {
                        declaredPackage == it || declaredPackage.startsWith("$it.")
                    }) {
                        violations += "${file.name}:${index + 1}: package $declaredPackage is outside this module"
                    }
                    val imported = importPattern.find(line)?.groupValues?.get(1)
                    if (imported != null) {
                        val isExempt = exemptPrefixes.any { imported == it || imported.startsWith("$it.") }
                        if (!isExempt && forbiddenImports.get().any { imported == it || imported.startsWith("$it.") }) {
                            violations += "${file.name}:${index + 1}: $imported"
                        }
                    } else {
                        val code = line.substringBefore("//")
                        // 注释文本不属于代码依赖，避免文档说明触发误报。
                        if (line.trimStart().startsWith("//") || line.trimStart().startsWith("*") ||
                            line.trimStart().startsWith("/*")
                        ) return@forEachIndexed
                        val scannable = stripExemptSymbols(code)
                        forbiddenReferencePatterns.firstOrNull { (_, pattern) -> pattern.containsMatchIn(scannable) }
                            ?.let { (reference, _) ->
                                violations += "${file.name}:${index + 1}: $reference"
                            }
                        forbiddenPatterns.get().forEach { pattern ->
                            if (code.contains(pattern)) {
                                violations += "${file.name}:${index + 1}: $pattern"
                            }
                        }
                    }
                }
            }
        }
        check(violations.isEmpty()) { violations.joinToString("\n") }
    }
}

val architectureDependencies = mapOf(
    ":core:model" to emptyList(),
    ":core:contracts" to listOf(":core:model"),
    ":core:runtime" to listOf(":core:model"),
    ":core:network" to listOf(":core:model", ":core:runtime"),
    ":core:i18n" to listOf(":core:model"),
    ":data" to listOf(":core:model", ":core:runtime", ":core:contracts", ":core:network"),
    ":host" to listOf(":core:model", ":core:runtime", ":core:contracts"),
    ":proxy" to listOf(":core:model", ":core:runtime", ":core:contracts", ":core:network"),
    ":application" to listOf(":core:model", ":core:contracts", ":core:runtime", ":core:i18n"),
    ":ui" to listOf(":core:model", ":core:contracts", ":core:runtime", ":core:i18n"),
    ":desktopApp" to listOf(":host", ":proxy", ":core:network", ":core:model", ":core:contracts", ":core:runtime", ":core:i18n", ":data", ":application", ":ui")
)
val applicationPackage = "com.yuzhiqiang.antigravity"
val corePackageOwnership = mapOf(
    ":core:model" to listOf("domain"),
    ":core:contracts" to listOf("contracts"),
    ":core:runtime" to listOf("core", "logging"),
    ":core:network" to listOf("network"),
    ":core:i18n" to listOf("i18n"),
    ":data" to listOf("data"),
    ":host" to listOf("host"),
    ":proxy" to listOf("proxy"),
    ":application" to listOf("services"),
    ":ui" to listOf("ui"),
    ":desktopApp" to listOf("studio")
)
val checkArchitecture = tasks.register("checkArchitecture") { group = "verification" }
subprojects {
    plugins.withType<JavaBasePlugin> {
        extensions.configure<JavaPluginExtension> {
            toolchain.vendor.set(JvmVendorSpec.AZUL)
        }
    }
    val allowed = architectureDependencies[path] ?: return@subprojects
    val moduleCheck = tasks.register<CheckModuleArchitecture>("checkModuleArchitecture") {
        contractsOnly.set(project.path == ":core:contracts")
        group = "verification"
        sources.from(fileTree("src/main/kotlin") { include("**/*.kt") })
        allowedProjects.set(allowed)
        allowedPackages.set(corePackageOwnership[project.path]?.map { "$applicationPackage.$it" }
            ?: listOf(applicationPackage))
        // ProcessBuilder 仅允许出现在 :core:runtime 的 ProcessCommand。
        // 注意：本门禁只扫描生产源码（src/main/kotlin）；测试源码为保真度可直接使用 ProcessBuilder。
        val platformBoundaries = listOf(":ui", ":application")
        forbiddenPatterns.set(buildList {
            if (project.path != ":core:runtime") add("ProcessBuilder(")
            if (project.path in platformBoundaries) {
                addAll(listOf("Runtime.getRuntime(", "System.getProperty(", "System.getenv("))
            }
        })
        val noUi = listOf(
                "androidx.compose", "org.jetbrains.compose", "com.yuzhiqiang.antigravity.ui",
                "com.yuzhiqiang.antigravity.studio"
        )
        val noPlatformImplementation = listOf(
            "java.io", "java.nio", "java.awt", "javax.swing", "java.lang.Runtime",
            "$applicationPackage.core.platform", "$applicationPackage.core.file"
        )
        // 纯 Kotlin 核心层（model/contracts/i18n）禁止 JVM 专有 API，防止平台侵入静默回流。
        // 例外仅限经论证无法用纯 Kotlin 等价替代的能力，见 forbiddenImportExceptions。
        val noJvmCoreApis = listOf(
            "java.util", "java.text", "java.time", "java.security", "java.lang.reflect"
        )
        forbiddenImports.set(when (project.path) {
            ":core:contracts" -> noUi + listOf(
                "java.io", "java.nio", "java.net", "java.awt", "javax.swing", "io.ktor", "okhttp3",
                "androidx.room", "org.koin", "com.sun.jna", "co.touchlab",
                "$applicationPackage.data", "$applicationPackage.services", "$applicationPackage.network",
                "$applicationPackage.logging", "$applicationPackage.i18n",
                "$applicationPackage.core.platform", "$applicationPackage.core.file",
                "$applicationPackage.core.lifecycle", "$applicationPackage.core.concurrency"
            ) + noJvmCoreApis
            ":core:model" -> noUi + listOf(
                "$applicationPackage.services.models.ModelIdentityRegistryHolder",
                "java.awt", "javax.swing", "java.io", "java.nio", "io.ktor", "androidx.room", "org.koin", "co.touchlab",
                "$applicationPackage.logging", "$applicationPackage.i18n", "$applicationPackage.core.platform",
                "$applicationPackage.core.file", "$applicationPackage.core.lifecycle", "$applicationPackage.core.concurrency"
            ) + noJvmCoreApis
            ":core:network" -> noUi + listOf(
                "$applicationPackage.data", "$applicationPackage.services", "$applicationPackage.proxy",
                "$applicationPackage.host", "$applicationPackage.i18n",
                "$applicationPackage.domain.model.account", "$applicationPackage.domain.model.Provider",
                "$applicationPackage.domain.model.AppConfig", "io.ktor.server", "androidx.room", "org.koin"
            )
            ":data" -> noUi + listOf(
                "$applicationPackage.host.credentials.OfficialCredentialsStore",
                "$applicationPackage.services.models.ModelIdentityRegistryHolder",
                "$applicationPackage.services", "$applicationPackage.host.app",
                "$applicationPackage.proxy.server", "$applicationPackage.proxy.pool",
                "$applicationPackage.proxy.adapters", "$applicationPackage.proxy.activity.ActivityRecorder"
            )
            ":host" -> noUi + listOf(
                "$applicationPackage.data", "$applicationPackage.proxy",
                "$applicationPackage.services.auth", "$applicationPackage.services.host",
                "$applicationPackage.data.update", "io.ktor.server", "androidx.room", "org.koin"
            )
            ":proxy" -> noUi + listOf(
                "$applicationPackage.core.platform.ProcessCommand", "java.lang.ProcessHandle",
                "$applicationPackage.host", "$applicationPackage.data", "$applicationPackage.services",
                "$applicationPackage.ui", "$applicationPackage.i18n",
                "androidx.room", "org.koin"
            )
            ":application" -> noUi + noPlatformImplementation + listOf(
                "org.koin", "io.ktor.server", "io.ktor.client", "com.sun.jna", "java.sql",
                "$applicationPackage.data.update",
                "$applicationPackage.data",
                "$applicationPackage.host.app", "$applicationPackage.host.cli",
                "$applicationPackage.host.ide", "$applicationPackage.host.extension",
                "$applicationPackage.host.credentials", "$applicationPackage.host.ipc",
                "$applicationPackage.host.process", "$applicationPackage.host.ownership",
                "$applicationPackage.host.version", "$applicationPackage.host.macos",
                "$applicationPackage.host.windows", "$applicationPackage.host.HostStatusInspector",
                "$applicationPackage.host.HostProcessOperations",
                "$applicationPackage.proxy",
                "$applicationPackage.network"
            )
            ":core:i18n" -> noUi + noJvmCoreApis
            ":core:runtime" -> noUi
            ":ui" -> noPlatformImplementation + listOf(
                "$applicationPackage.host.credentials",
                "$applicationPackage.host.app", "$applicationPackage.host.cli",
                "$applicationPackage.host.ide", "$applicationPackage.host.extension",
                "$applicationPackage.host.ipc", "$applicationPackage.host.process",
                "$applicationPackage.host.ownership", "$applicationPackage.host.version",
                "$applicationPackage.host.macos", "$applicationPackage.host.windows",
                "$applicationPackage.host.HostStatusInspector", "$applicationPackage.host.HostProcessOperations",
                "$applicationPackage.host.events",
                "$applicationPackage.network.PlatformNetworkConfig",
                "$applicationPackage.network.StudioHttpClientFactory",
                "$applicationPackage.data.storage.AccountStore",
                "$applicationPackage.data.storage.ConfigStore",
                "$applicationPackage.contracts.port",
                "$applicationPackage.services.activity",
                "$applicationPackage.services.session",
                "$applicationPackage.services.settings",
                "$applicationPackage.services.models",
                "$applicationPackage.services.host",
                "$applicationPackage.services.account",
                "$applicationPackage.services.auth.HotSwitchCoordinator",
                "$applicationPackage.services.auth.TokenRenewalManager",
                "$applicationPackage.data.auth.GoogleAuthService",
                "$applicationPackage.services.auth.DefaultAccountAuthenticationService",
                "$applicationPackage.services.auth.DefaultHostAccountService",
                "$applicationPackage.services.auth.HostActiveStateHolder",
                "$applicationPackage.services.update",
                "$applicationPackage.services.usage.DefaultUsageService",
                "$applicationPackage.data.update",
                "$applicationPackage.host.session.repository",
                "com.yuzhiqiang.antigravity.data.activity.db", "androidx.room",
                "$applicationPackage.data.activity.DefaultActivityRepository",
                "$applicationPackage.data.activity.ManagedActivityRepository"
            )
            ":desktopApp" -> listOf(
                "org.junit", "org.testng", "kotlin.test", "io.mockk"
            )
            else -> emptyList()
        })
        // 经论证必须保留的 JVM 专有能力，逐项精确豁免：
        // - java.text.Normalizer：NFKC 完整兼容映射无纯 Kotlin 等价实现，手工重写会静默改变标题去重语义
        // - java.util.concurrent.ConcurrentHashMap：比较器实例可能被 Compose 合成期与并发选号路径共享
        forbiddenImportExceptions.set(
            if (project.path == ":core:model") {
                listOf("java.text.Normalizer", "java.util.concurrent.ConcurrentHashMap")
            } else {
                emptyList()
            }
        )
    }
    afterEvaluate {
        moduleCheck.configure {
            actualProjects.set(configurations.flatMap {
                it.dependencies.withType<ProjectDependency>().map { dependency -> dependency.path }
                    .filterNot { dependencyPath -> dependencyPath == project.path }
            }.distinct())
        }
    }
    tasks.matching { it.name == "check" }.configureEach { dependsOn(moduleCheck) }
    checkArchitecture.configure { dependsOn(moduleCheck) }
    if (path == ":application") {
        val updateServiceCheck = tasks.register<CheckModuleArchitecture>("checkUpdateServiceArchitecture") {
            group = "verification"
            sources.from(fileTree("src/main/kotlin") {
                include("**/services/update/**/*.kt")
            })
            allowedPackages.set(listOf("$applicationPackage.services.update"))
            allowedProjects.set(emptyList())
            actualProjects.set(emptyList())
            forbiddenImports.set(listOf(
                "java.io", "java.nio", "java.net", "io.ktor", "okhttp3",
                "$applicationPackage.data.update"
            ))
        }
        val accountSwitchCheck = tasks.register<CheckModuleArchitecture>("checkAccountSwitchArchitecture") {
            group = "verification"
            sources.from(fileTree("src/main/kotlin") {
                include("**/services/auth/**/*.kt")
            })
            allowedPackages.set(listOf("$applicationPackage.services.auth"))
            allowedProjects.set(emptyList())
            actualProjects.set(emptyList())
            forbiddenImports.set(listOf(
                "$applicationPackage.host.ide",
                "$applicationPackage.host.app",
                "$applicationPackage.host.extension",
                "$applicationPackage.host.credentials"
            ))
            forbiddenPatterns.set(listOf(
                "$applicationPackage.host.ide",
                "$applicationPackage.host.app",
                "$applicationPackage.host.extension",
                "$applicationPackage.host.credentials"
            ))
        }
        moduleCheck.configure { dependsOn(updateServiceCheck, accountSwitchCheck) }
    }
    if (path == ":ui") {
        val activityCheck = tasks.register<CheckModuleArchitecture>("checkActivityPresentationArchitecture") {
            group = "verification"
            sources.from(fileTree("src/main/kotlin") {
                include("**/ActivityDelegate.kt", "**/ActivityViewModel.kt")
            })
            allowedPackages.set(listOf("$applicationPackage.ui.presentation"))
            allowedProjects.set(emptyList())
            actualProjects.set(emptyList())
            forbiddenImports.set(listOf(
                "$applicationPackage.data", "$applicationPackage.proxy", "$applicationPackage.host",
                "$applicationPackage.services", "$applicationPackage.network", "$applicationPackage.studio.di",
                "$applicationPackage.contracts.port", "$applicationPackage.studio.AppRuntime"
            ))
        }
        moduleCheck.configure { dependsOn(activityCheck) }
        val sessionCheck = tasks.register<CheckModuleArchitecture>("checkSessionPresentationArchitecture") {
            group = "verification"
            sources.from(fileTree("src/main/kotlin") { include("**/ui/session/**/*.kt") })
            allowedPackages.set(listOf("$applicationPackage.ui.session"))
            allowedProjects.set(emptyList())
            actualProjects.set(emptyList())
            forbiddenImports.set(listOf(
                "$applicationPackage.data", "$applicationPackage.proxy", "$applicationPackage.host",
                "$applicationPackage.services", "$applicationPackage.network", "$applicationPackage.studio.di",
                "$applicationPackage.host.session", "$applicationPackage.contracts.port",
                "$applicationPackage.studio.AppRuntime"
            ))
        }
        moduleCheck.configure { dependsOn(sessionCheck) }
        val settingsCheck = tasks.register<CheckModuleArchitecture>("checkSettingsPresentationArchitecture") {
            group = "verification"
            sources.from(fileTree("src/main/kotlin") {
                include("**/SettingsViewModel.kt", "**/SettingsScreen.kt", "**/ui/screens/settings/**/*.kt")
            })
            allowedPackages.set(listOf("$applicationPackage.ui.presentation", "$applicationPackage.ui.screens"))
            allowedProjects.set(emptyList())
            actualProjects.set(emptyList())
            forbiddenImports.set(listOf(
                "$applicationPackage.data", "$applicationPackage.proxy", "$applicationPackage.host",
                "$applicationPackage.services", "$applicationPackage.network", "$applicationPackage.studio.di",
                "$applicationPackage.contracts.port", "$applicationPackage.studio.AppRuntime"
            ))
        }
        moduleCheck.configure { dependsOn(settingsCheck) }
        val updateCheck = tasks.register<CheckModuleArchitecture>("checkUpdatePresentationArchitecture") {
            group = "verification"
            sources.from(fileTree("src/main/kotlin") {
                include("**/UpdateDelegate.kt", "**/UpdateViewModel.kt")
            })
            allowedPackages.set(listOf("$applicationPackage.ui.presentation"))
            allowedProjects.set(emptyList())
            actualProjects.set(emptyList())
            forbiddenImports.set(listOf(
                "java.io", "java.nio",
                "$applicationPackage.data", "$applicationPackage.services",
                "$applicationPackage.contracts.port", "$applicationPackage.studio.AppRuntime"
            ))
        }
        moduleCheck.configure { dependsOn(updateCheck) }
        val hostPresentationCheck = tasks.register<CheckModuleArchitecture>("checkHostPresentationArchitecture") {
            group = "verification"
            sources.from(fileTree("src/main/kotlin") {
                include("**/HostLifecycleManager.kt", "**/HostLifecycleDelegate.kt", "**/HostViewModel.kt", "**/OverviewScreen.kt", "**/ui/screens/overview/**/*.kt", "**/CustomHostPathDialog.kt", "**/HostDiscoveryDialog.kt")
            })
            allowedPackages.set(listOf("$applicationPackage.ui"))
            allowedProjects.set(emptyList())
            actualProjects.set(emptyList())
            forbiddenImports.set(listOf(
                "$applicationPackage.data", "$applicationPackage.proxy", "$applicationPackage.services",
                "$applicationPackage.network", "$applicationPackage.studio.di", "$applicationPackage.contracts.port",
                "$applicationPackage.host.HostProcessOperations", "$applicationPackage.host.HostStatusInspector",
                "$applicationPackage.host.app", "$applicationPackage.host.cli", "$applicationPackage.host.ide",
                "$applicationPackage.host.extension", "$applicationPackage.host.ownership", "$applicationPackage.host.version",
                "$applicationPackage.studio.AppRuntime"
            ))
        }
        moduleCheck.configure { dependsOn(hostPresentationCheck) }
        val modelCheck = tasks.register<CheckModuleArchitecture>("checkModelPresentationArchitecture") {
            group = "verification"
            sources.from(fileTree("src/main/kotlin") {
                include("**/ModelViewModel.kt", "**/ProviderModelDelegate.kt", "**/ModelsScreen.kt",
                    "**/ui/screens/models/**/*.kt", "**/ProviderEditorDialog.kt", "**/ui/dialogs/provider/**/*.kt")
            })
            allowedPackages.set(listOf("$applicationPackage.ui"))
            allowedProjects.set(emptyList())
            actualProjects.set(emptyList())
            forbiddenImports.set(listOf(
                "$applicationPackage.data.storage", "$applicationPackage.data.usage", "$applicationPackage.data.activity",
                "$applicationPackage.proxy", "$applicationPackage.host", "$applicationPackage.services",
                "$applicationPackage.network", "$applicationPackage.studio.di", "$applicationPackage.domain.service",
                "$applicationPackage.contracts.port", "$applicationPackage.studio.AppRuntime"
            ))
        }
        moduleCheck.configure { dependsOn(modelCheck) }
        val usageCheck = tasks.register<CheckModuleArchitecture>("checkUsagePresentationArchitecture") {
            group = "verification"
            sources.from(fileTree("src/main/kotlin") {
                include("**/UsageDelegate.kt", "**/UsageViewModel.kt", "**/UsageScreen.kt")
            })
            allowedPackages.set(listOf("$applicationPackage.ui.presentation", "$applicationPackage.ui.screens"))
            allowedProjects.set(emptyList())
            actualProjects.set(emptyList())
            forbiddenImports.set(listOf(
                "$applicationPackage.data", "$applicationPackage.services", "$applicationPackage.proxy",
                "$applicationPackage.network", "$applicationPackage.host", "$applicationPackage.contracts.port",
                "$applicationPackage.studio.AppRuntime"
            ))
        }
        moduleCheck.configure { dependsOn(usageCheck) }
    }
    if (path == ":desktopApp") {
        val trayCheck = tasks.register<CheckModuleArchitecture>("checkTrayArchitecture") {
            group = "verification"
            sources.from(fileTree("src/main/kotlin") {
                include("**/studio/tray/**/*.kt")
            })
            allowedPackages.set(listOf("$applicationPackage.studio.tray"))
            allowedProjects.set(emptyList())
            actualProjects.set(emptyList())
            forbiddenImports.set(listOf(
                "$applicationPackage.data", "$applicationPackage.proxy", "$applicationPackage.host",
                "$applicationPackage.services", "$applicationPackage.network"
            ))
        }
        val shellCheck = tasks.register<CheckModuleArchitecture>("checkDesktopShellArchitecture") {
            group = "verification"
            sources.from(fileTree("src/main/kotlin") {
                include("**/studio/main.kt", "**/studio/tray/**/*.kt", "**/studio/update/**/*.kt")
            })
            allowedPackages.set(listOf("$applicationPackage.studio"))
            allowedProjects.set(emptyList())
            actualProjects.set(emptyList())
            forbiddenImports.set(listOf(
                "$applicationPackage.host",
                "$applicationPackage.proxy",
                "$applicationPackage.services",
                "$applicationPackage.data.storage.AccountStore",
                "$applicationPackage.data.storage.ConfigStore",
                "$applicationPackage.data.auth",
                "$applicationPackage.data.quota",
                "$applicationPackage.data.session",
                "$applicationPackage.data.usage",
                "$applicationPackage.data.activity.DefaultActivityRepository",
                "$applicationPackage.data.activity.ManagedActivityRepository"
            ))
        }
        moduleCheck.configure { dependsOn(trayCheck, shellCheck) }
    }
}

gradle.projectsEvaluated {
    val modules = subprojects.filter { it.childProjects.isEmpty() }.map { it.path }.toSet()
    check(modules == architectureDependencies.keys) { "Update architectureDependencies when adding or removing a module: $modules" }
}

abstract class CheckExclusivePackageOwnership : DefaultTask() {
    @get:Input
    abstract val ownershipMap: MapProperty<String, List<String>>

    @get:InputFiles
    @get:PathSensitive(PathSensitivity.RELATIVE)
    abstract val sourceFiles: ConfigurableFileCollection

    @TaskAction
    fun check() {
        val basePrefix = "com.yuzhiqiang.antigravity."
        val packagePattern = Regex("""^\s*package\s+([\w.]+)""")
        val packageToModules = mutableMapOf<String, MutableSet<String>>()
        val topLevelPrefixToModules = mutableMapOf<String, MutableSet<String>>()
        val fileLocations = mutableMapOf<String, MutableList<String>>()

        // 1. 校验 ownershipMap 声明中的顶层包前缀是否跨模块重叠
        val configuredPrefixToModules = mutableMapOf<String, MutableSet<String>>()
        ownershipMap.get().forEach { (mod, prefixes) ->
            prefixes.forEach { p ->
                val topSeg = p.substringBefore('.')
                configuredPrefixToModules.getOrPut(topSeg) { mutableSetOf() }.add(mod)
            }
        }
        val configuredOverlaps = configuredPrefixToModules.filter { it.value.size > 1 }
        if (configuredOverlaps.isNotEmpty()) {
            throw GradleException(
                "❌ 架构门禁失败：corePackageOwnership 配置存在跨模块顶层前缀重叠：$configuredOverlaps"
            )
        }

        // 2. 扫描全量源码（main / test / testFixtures），校验包目录对齐、精确包名独占与顶层命名空间前缀独占
        val sourceRoots = listOf("/src/main/kotlin/", "/src/test/kotlin/", "/src/testFixtures/kotlin/")
        val directoryMismatches = mutableListOf<String>()
        val unownedPackages = mutableListOf<String>()
        sourceFiles.files.forEach { file ->
            val path = file.invariantSeparatorsPath
            val matchedRoot = sourceRoots.firstOrNull { path.contains(it) } ?: return@forEach
            val moduleMatch = ownershipMap.get().keys.firstOrNull { mod ->
                val modDir = mod.replace(':', '/').removePrefix("/")
                path.contains("/$modDir$matchedRoot")
            } ?: return@forEach
            val pathPackage = path.substringAfter(matchedRoot).substringBeforeLast('/').replace('/', '.')
            val allowedPrefixes = ownershipMap.get()[moduleMatch].orEmpty().map { "$basePrefix$it" }

            file.useLines { lines ->
                for (line in lines) {
                    val match = packagePattern.find(line)
                    if (match != null) {
                        val pkg = match.groupValues[1]
                        if (pkg != pathPackage) {
                            directoryMismatches += "${file.name} ($moduleMatch): package $pkg != directory $pathPackage"
                        }
                        if (allowedPrefixes.none { pkg == it || pkg.startsWith("$it.") }) {
                            unownedPackages += "${file.name} ($moduleMatch): package $pkg is outside $allowedPrefixes"
                        }
                        packageToModules.getOrPut(pkg) { mutableSetOf() }.add(moduleMatch)
                        fileLocations.getOrPut(pkg) { mutableListOf() }.add("${file.name} ($moduleMatch)")
                        if (pkg.startsWith(basePrefix)) {
                            val topSeg = pkg.removePrefix(basePrefix).substringBefore('.')
                            topLevelPrefixToModules.getOrPut(topSeg) { mutableSetOf() }.add(moduleMatch)
                        }
                        break
                    }
                }
            }
        }

        val splitPackages = packageToModules.filter { it.value.size > 1 }
        val overlappingPrefixes = topLevelPrefixToModules.filter { it.value.size > 1 }
        if (splitPackages.isNotEmpty() || overlappingPrefixes.isNotEmpty() || directoryMismatches.isNotEmpty() || unownedPackages.isNotEmpty()) {
            val errorMsg = buildString {
                if (splitPackages.isNotEmpty()) {
                    appendLine("❌ 架构门禁失败：发现跨模块分裂包 (Split Packages)！")
                    splitPackages.forEach { (pkg, modules) ->
                        appendLine("  - 冲突包名: $pkg -> ${modules.joinToString(", ")} (${fileLocations[pkg]?.joinToString(", ")})")
                    }
                }
                if (overlappingPrefixes.isNotEmpty()) {
                    appendLine("❌ 架构门禁失败：发现跨模块命名空间前缀重叠 (Namespace Prefix Overlap)！")
                    overlappingPrefixes.forEach { (prefix, modules) ->
                        appendLine("  - 冲突顶层前缀: $basePrefix$prefix.* -> ${modules.joinToString(", ")}")
                    }
                }
                if (directoryMismatches.isNotEmpty()) {
                    appendLine("❌ 架构门禁失败：发现包声明与源码目录不匹配！")
                    directoryMismatches.forEach { appendLine("  - $it") }
                }
                if (unownedPackages.isNotEmpty()) {
                    appendLine("❌ 架构门禁失败：发现源码包名越界！")
                    unownedPackages.forEach { appendLine("  - $it") }
                }
                appendLine("各模块（含 main/test/testFixtures）必须独占其顶层包命名空间与子包，严禁跨模块同名包或共享顶层前缀。")
            }
            throw GradleException(errorMsg)
        }
        println("✅ 独占包与命名空间前缀门禁检查通过：全工程 main/test/testFixtures 0 分裂包、0 前缀重叠 (${packageToModules.size} 个独立包，${topLevelPrefixToModules.size} 个独占顶层域)！")
    }
}

val checkExclusivePackageOwnership = tasks.register<CheckExclusivePackageOwnership>("checkExclusivePackageOwnership") {
    group = "verification"
    description = "验证所有 main/test/testFixtures 代码包名与顶层命名空间前缀均具有模块独占排他性"
    ownershipMap.set(corePackageOwnership)
    sourceFiles.from(
        subprojects.map {
            it.files(
                it.fileTree("src/main/kotlin") { include("**/*.kt") },
                it.fileTree("src/test/kotlin") { include("**/*.kt") },
                it.fileTree("src/testFixtures/kotlin") { include("**/*.kt") }
            )
        }
    )
}
checkArchitecture.configure {
    dependsOn(checkExclusivePackageOwnership)
}

subprojects {
    tasks.withType<Test>().configureEach {
        maxParallelForks = (Runtime.getRuntime().availableProcessors() / 2).coerceAtLeast(1)
        forkEvery = 100
    }
}
