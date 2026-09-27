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
            "host/src/main/kotlin/com/yuzhiqiang/antigravity/host/process/ProcessDetector.kt"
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
            Triple("core/model/src/main/kotlin/com/yuzhiqiang/antigravity/proxy/model/NeutralTypes.kt", "NeutralToolCall", "未使用的冗余中立 ToolCall 数据模型"),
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
            Triple("host/src/main/kotlin/com/yuzhiqiang/antigravity/session/data/source/AgyHubSummariesDecoder.kt", "fun sanitizeWorkspace(", "未使用的私有工作空间净化方法"),
            Triple("host/src/main/kotlin/com/yuzhiqiang/antigravity/session/data/sync/SessionHostSyncService.kt", "val httpClient", "未使用的私有 HTTP 客户端实例"),
            Triple("proxy/src/main/kotlin/com/yuzhiqiang/antigravity/proxy/adapters/ProviderAdapter.kt", "readLimitedResponseBytes", "已废弃未使用的响应读取包装方法"),
            Triple("proxy/src/main/kotlin/com/yuzhiqiang/antigravity/proxy/encoder/ResponseEncoder.kt", "encodeChunkToGeminiSse", "已废弃未使用的无状态流编码方法（已由 newStreamEncoder 替代）"),
            Triple("proxy/src/main/kotlin/com/yuzhiqiang/antigravity/proxy/server/OfficialPassthroughUsage.kt", "extractUsageFromSseBuffer", "已废弃未使用的包装方法"),
            Triple("ui/src/main/kotlin/com/yuzhiqiang/antigravity/ui/screens/usage/UsageComponents.kt", "TokenCompositionCard", "旧版用量五维构成卡片（已整合入 KPI 概览）"),
            Triple("ui/src/main/kotlin/com/yuzhiqiang/antigravity/ui/screens/usage/UsageComponents.kt", "TopConversationsCard", "旧版会话消耗排行卡片"),
            Triple("ui/src/main/kotlin/com/yuzhiqiang/antigravity/ui/screens/usage/UsageComponents.kt", "CustomDateRangeDialog", "旧版自定义日期弹窗（已由 UsageDateRangePicker 替代）"),
            Triple("ui/src/main/kotlin/com/yuzhiqiang/antigravity/ui/screens/usage/UsageKpiGrid.kt", "TokenCompositionBar", "未使用的废弃 Token 构成条组件"),
            Triple("ui/src/main/kotlin/com/yuzhiqiang/antigravity/ui/screens/usage/UsageSkeletonDashboard.kt", "ActivityHeatmapSkeleton", "废弃的热力图骨架"),
            Triple("ui/src/main/kotlin/com/yuzhiqiang/antigravity/ui/screens/usage/UsageSkeletonDashboard.kt", "TopConversationsSkeleton", "废弃的会话排行骨架")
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
        } else {
            println(" ✅ 检测完成：工程非常整洁，未发现任何冗余代码或资源！")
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
                        if (forbiddenImports.get().any { imported == it || imported.startsWith("$it.") }) {
                            violations += "${file.name}:${index + 1}: $imported"
                        }
                    } else {
                        forbiddenPatterns.get().forEach { pattern ->
                            if (line.contains(pattern)) {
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
    ":core:model" to listOf("domain", "doctor.model", "host.model", "proxy.model", "session.domain.model", "update.model", "core.util"),
    ":core:contracts" to listOf("contracts"),
    ":core:runtime" to listOf("core.concurrency", "core.file", "core.lifecycle", "core.platform", "core.protobuf", "logging"),
    ":core:network" to listOf("network"),
    ":core:i18n" to listOf("i18n"),
    ":data" to listOf("data", "proxy.activity.db", "session.domain.service.title", "update.engine"),
    ":host" to listOf("host", "services.events", "session.data"),
    ":proxy" to listOf("proxy"),
    ":application" to listOf(
        "doctor.engine",
        "services.account", "services.activity", "services.auth", "services.host",
        "services.models", "services.proxy", "services.quota", "services.session",
        "services.settings", "services.update", "services.usage"
    ),
    ":ui" to listOf("ui", "session.ui"),
    ":desktopApp" to listOf("studio")
)
val checkArchitecture = tasks.register("checkArchitecture") { group = "verification" }
subprojects {
    val allowed = architectureDependencies[path] ?: return@subprojects
    val moduleCheck = tasks.register<CheckModuleArchitecture>("checkModuleArchitecture") {
        contractsOnly.set(project.path == ":core:contracts")
        group = "verification"
        sources.from(fileTree("src/main/kotlin") { include("**/*.kt") })
        allowedProjects.set(allowed)
        allowedPackages.set(corePackageOwnership[project.path]?.map { "$applicationPackage.$it" }
            ?: listOf(applicationPackage))
        val noUi = listOf(
                "androidx.compose", "org.jetbrains.compose", "com.yuzhiqiang.antigravity.ui",
                "com.yuzhiqiang.antigravity.session.ui", "com.yuzhiqiang.antigravity.studio"
        )
        forbiddenImports.set(when (project.path) {
            ":core:contracts" -> noUi + listOf(
                "java.io", "java.nio", "java.net", "java.awt", "javax.swing", "io.ktor", "okhttp3",
                "androidx.room", "org.koin", "com.sun.jna", "co.touchlab",
                "$applicationPackage.data", "$applicationPackage.services", "$applicationPackage.network",
                "$applicationPackage.logging", "$applicationPackage.i18n", "$applicationPackage.di",
                "$applicationPackage.core.platform", "$applicationPackage.core.file",
                "$applicationPackage.core.lifecycle", "$applicationPackage.core.concurrency"
            )
            ":core:model" -> noUi + listOf(
                "$applicationPackage.domain.service.ModelIdentityRegistryHolder",
                "java.awt", "javax.swing", "java.io", "java.nio", "io.ktor", "androidx.room", "org.koin", "co.touchlab",
                "$applicationPackage.logging", "$applicationPackage.i18n", "$applicationPackage.core.platform",
                "$applicationPackage.core.file", "$applicationPackage.core.lifecycle", "$applicationPackage.core.concurrency"
            )
            ":core:network" -> noUi + listOf(
                "$applicationPackage.data", "$applicationPackage.services", "$applicationPackage.proxy",
                "$applicationPackage.host", "$applicationPackage.di", "$applicationPackage.i18n",
                "$applicationPackage.domain.model.account", "$applicationPackage.domain.model.Provider",
                "$applicationPackage.domain.model.AppConfig", "io.ktor.server", "androidx.room", "org.koin"
            )
            ":data" -> noUi + listOf(
                "$applicationPackage.host.credentials.OfficialCredentialsStore",
                "$applicationPackage.domain.service.ModelIdentityRegistryHolder",
                "$applicationPackage.services", "$applicationPackage.host.app",
                "$applicationPackage.proxy.server", "$applicationPackage.proxy.pool",
                "$applicationPackage.proxy.adapters", "$applicationPackage.proxy.activity.ActivityRecorder"
            )
            ":host" -> noUi + listOf(
                "$applicationPackage.data", "$applicationPackage.proxy", "$applicationPackage.di",
                "$applicationPackage.services.auth", "$applicationPackage.services.host",
                "$applicationPackage.update.engine", "io.ktor.server", "androidx.room", "org.koin"
            )
            ":proxy" -> noUi + listOf(
                "$applicationPackage.host", "$applicationPackage.data", "$applicationPackage.services",
                "$applicationPackage.ui", "$applicationPackage.i18n", "$applicationPackage.engine",
                "androidx.room", "org.koin"
            )
            ":application" -> noUi + listOf(
                "org.koin", "io.ktor.server", "io.ktor.client", "com.sun.jna", "java.sql",
                "$applicationPackage.update.engine",
                "$applicationPackage.data",
                "$applicationPackage.host.app", "$applicationPackage.host.cli",
                "$applicationPackage.host.ide", "$applicationPackage.host.extension",
                "$applicationPackage.host.credentials", "$applicationPackage.host.ipc",
                "$applicationPackage.host.process", "$applicationPackage.host.ownership",
                "$applicationPackage.host.version", "$applicationPackage.host.macos",
                "$applicationPackage.host.windows", "$applicationPackage.host.HostStatusInspector",
                "$applicationPackage.host.HostProcessOperations", "$applicationPackage.host.HostTestEnvironment",
                "$applicationPackage.proxy",
                "$applicationPackage.network"
            )
            ":core:i18n", ":core:runtime" -> noUi
            ":ui" -> listOf(
                "$applicationPackage.host.credentials",
                "$applicationPackage.host.app", "$applicationPackage.host.cli",
                "$applicationPackage.host.ide", "$applicationPackage.host.extension",
                "$applicationPackage.host.ipc", "$applicationPackage.host.process",
                "$applicationPackage.host.ownership", "$applicationPackage.host.version",
                "$applicationPackage.host.macos", "$applicationPackage.host.windows",
                "$applicationPackage.host.HostStatusInspector", "$applicationPackage.host.HostProcessOperations",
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
                "$applicationPackage.services.auth.GoogleAuthService",
                "$applicationPackage.services.auth.DefaultAccountAuthenticationService",
                "$applicationPackage.services.events",
                "$applicationPackage.services.auth.DefaultHostAccountService",
                "$applicationPackage.services.auth.HostAccountDetector",
                "$applicationPackage.services.auth.HostActiveStateHolder",
                "$applicationPackage.doctor.engine",
                "$applicationPackage.services.update",
                "$applicationPackage.services.usage.DefaultUsageService",
                "$applicationPackage.update.engine",
                "$applicationPackage.session.domain.repository",
                "com.yuzhiqiang.antigravity.proxy.activity.db", "androidx.room",
                "$applicationPackage.data.activity.DefaultActivityRepository",
                "$applicationPackage.data.activity.ManagedActivityRepository"
            )
            else -> emptyList()
        })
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
                "$applicationPackage.update.engine"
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
        moduleCheck.configure { dependsOn(accountSwitchCheck) }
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
                "$applicationPackage.services", "$applicationPackage.network", "$applicationPackage.di",
                "$applicationPackage.contracts.port", "$applicationPackage.ui.presentation.AppRuntime"
            ))
        }
        moduleCheck.configure { dependsOn(activityCheck) }
        val sessionCheck = tasks.register<CheckModuleArchitecture>("checkSessionPresentationArchitecture") {
            group = "verification"
            sources.from(fileTree("src/main/kotlin") { include("**/session/ui/**/*.kt") })
            allowedPackages.set(listOf("$applicationPackage.session.ui"))
            allowedProjects.set(emptyList())
            actualProjects.set(emptyList())
            forbiddenImports.set(listOf(
                "$applicationPackage.data", "$applicationPackage.proxy", "$applicationPackage.host",
                "$applicationPackage.services", "$applicationPackage.network", "$applicationPackage.di",
                "$applicationPackage.session.data", "$applicationPackage.session.domain.service",
                "$applicationPackage.session.domain.repository", "$applicationPackage.contracts.port",
                "$applicationPackage.ui.presentation.AppRuntime"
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
                "$applicationPackage.services", "$applicationPackage.network", "$applicationPackage.di",
                "$applicationPackage.contracts.port", "$applicationPackage.ui.presentation.AppRuntime"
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
                "$applicationPackage.data", "$applicationPackage.services", "$applicationPackage.update.engine",
                "$applicationPackage.contracts.port", "$applicationPackage.ui.presentation.AppRuntime"
            ))
        }
        moduleCheck.configure { dependsOn(updateCheck) }
        val doctorCheck = tasks.register<CheckModuleArchitecture>("checkDoctorPresentationArchitecture") {
            group = "verification"
            sources.from(fileTree("src/main/kotlin") {
                include("**/DoctorDelegate.kt", "**/DoctorDialog.kt", "**/ui/dialogs/doctor/**/*.kt")
            })
            allowedPackages.set(listOf("$applicationPackage.ui"))
            allowedProjects.set(emptyList())
            actualProjects.set(emptyList())
            forbiddenImports.set(listOf(
                "$applicationPackage.data", "$applicationPackage.proxy", "$applicationPackage.host",
                "$applicationPackage.services", "$applicationPackage.network", "$applicationPackage.doctor.engine",
                "$applicationPackage.di", "$applicationPackage.contracts.port", "$applicationPackage.ui.presentation.AppRuntime"
            ))
        }
        moduleCheck.configure { dependsOn(doctorCheck) }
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
                "$applicationPackage.network", "$applicationPackage.di", "$applicationPackage.contracts.port",
                "$applicationPackage.host.HostProcessOperations", "$applicationPackage.host.HostStatusInspector",
                "$applicationPackage.host.app", "$applicationPackage.host.cli", "$applicationPackage.host.ide",
                "$applicationPackage.host.extension", "$applicationPackage.host.ownership", "$applicationPackage.host.version",
                "$applicationPackage.ui.presentation.AppRuntime"
            ))
        }
        moduleCheck.configure { dependsOn(hostPresentationCheck) }
        val modelCheck = tasks.register<CheckModuleArchitecture>("checkModelPresentationArchitecture") {
            group = "verification"
            sources.from(fileTree("src/main/kotlin") {
                include("**/ModelViewModel.kt", "**/ProviderModelDelegate.kt", "**/ModelsScreen.kt", "**/ClaudeScreeningDialog.kt",
                    "**/ui/screens/models/**/*.kt", "**/ProviderEditorDialog.kt", "**/ui/dialogs/provider/**/*.kt")
            })
            allowedPackages.set(listOf("$applicationPackage.ui"))
            allowedProjects.set(emptyList())
            actualProjects.set(emptyList())
            forbiddenImports.set(listOf(
                "$applicationPackage.data.storage", "$applicationPackage.data.usage", "$applicationPackage.data.activity",
                "$applicationPackage.proxy", "$applicationPackage.host", "$applicationPackage.services",
                "$applicationPackage.network", "$applicationPackage.di", "$applicationPackage.domain.service",
                "$applicationPackage.contracts.port", "$applicationPackage.ui.presentation.AppRuntime"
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
                "$applicationPackage.ui.presentation.AppRuntime"
            ))
        }
        moduleCheck.configure { dependsOn(usageCheck) }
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
        val packagePattern = Regex("""^\s*package\s+([\w.]+)""")
        val packageToModules = mutableMapOf<String, MutableSet<String>>()
        val fileLocations = mutableMapOf<String, MutableList<String>>()

        sourceFiles.files.forEach { file ->
            val path = file.invariantSeparatorsPath
            val moduleMatch = ownershipMap.get().keys.firstOrNull { mod ->
                val modDir = mod.replace(':', '/').removePrefix("/")
                path.contains("/$modDir/src/main/kotlin/")
            } ?: return@forEach

            file.useLines { lines ->
                for (line in lines) {
                    val match = packagePattern.find(line)
                    if (match != null) {
                        val pkg = match.groupValues[1]
                        packageToModules.getOrPut(pkg) { mutableSetOf() }.add(moduleMatch)
                        fileLocations.getOrPut(pkg) { mutableListOf() }.add("${file.name} ($moduleMatch)")
                        break
                    }
                }
            }
        }

        val splitPackages = packageToModules.filter { it.value.size > 1 }
        if (splitPackages.isNotEmpty()) {
            val errorMsg = buildString {
                appendLine("❌ 架构门禁失败：发现跨模块分裂包 (Split Packages)！")
                splitPackages.forEach { (pkg, modules) ->
                    appendLine("  - 冲突包名: $pkg")
                    appendLine("    涉及模块: ${modules.joinToString(", ")}")
                    appendLine("    具体文件: ${fileLocations[pkg]?.joinToString(", ")}")
                }
                appendLine("Kotlin internal 可见性按模块生效，跨模块同名包会破坏封装性并导致实现归属混乱。必须使各模块包名互斥。")
            }
            throw GradleException(errorMsg)
        }
        println("✅ 独占包所有权门禁检查通过：全工程 0 分裂包 (${packageToModules.size} 个独立包均被独占声明)！")
    }
}

val checkExclusivePackageOwnership = tasks.register<CheckExclusivePackageOwnership>("checkExclusivePackageOwnership") {
    group = "verification"
    description = "验证所有生产代码包名具有独占排他性，禁止任何跨模块分裂包"
    ownershipMap.set(corePackageOwnership)
    sourceFiles.from(subprojects.map { it.fileTree("src/main/kotlin") { include("**/*.kt") } })
}
checkArchitecture.configure {
    dependsOn(checkExclusivePackageOwnership)
}
