import org.jetbrains.compose.desktop.application.dsl.TargetFormat

plugins {
    alias(libs.plugins.kotlinJvm)
    alias(libs.plugins.composeMultiplatform)
    alias(libs.plugins.composeCompiler)
    alias(libs.plugins.kotlinSerialization)
}

kotlin {
    jvmToolchain(25)
}

val appVersion = providers.gradleProperty("app.version").get()

dependencies {
    implementation(project(":core:contracts"))
    implementation(project(":core:model"))
    implementation(project(":core:runtime"))
    implementation(project(":core:network"))
    implementation(project(":core:i18n"))
    implementation(project(":data"))
    implementation(project(":host"))
    implementation(project(":proxy"))
    implementation(project(":application"))
    implementation(project(":ui"))

    implementation(compose.desktop.currentOs)
    implementation(libs.kotlinx.coroutinesSwing)
    implementation(libs.compose.components.resources)
    implementation(libs.compose.components.uiToolingPreview)
    implementation(libs.koin.core)
    implementation(libs.koin.compose)
    implementation(libs.koin.compose.viewmodel)
    runtimeOnly(libs.slf4j.nop)

    testImplementation(libs.bundles.jvm.test)
    testImplementation(testFixtures(project(":core:contracts")))
    testImplementation(libs.androidx.lifecycle.viewmodelCompose)
    testImplementation(libs.kotlinx.serialization.json)
}

val studioJvmArgs = listOf(
    // JDK 24+ 原生访问授权（允许 Skiko、JNA 与 SQLite Native 无警告加载本地库）
    "--enable-native-access=ALL-UNNAMED",

    // JDK 25 紧凑对象头（JEP 519）：将 64 位对象头压缩至 64-bit，降低 10%~20% 堆内存与 CPU 缓存开销
    "-XX:+UseCompactObjectHeaders",

    // 线程栈深度优化：由默认 1024k 降至 384k，大幅缩减 100+ 线程的物理栈与虚拟地址空间
    "-Xss384k",

    // 堆内存配置：512MB 最大堆兜底，96MB 紧凑软上限配合并发周期 GC 积极将未用物理页还给 OS
    "-Xms32m",
    "-Xmx512m",
    "-XX:SoftMaxHeapSize=96m",

    // G1 并发周期回收与线程收紧：空闲 15 秒无条件并发归还未用物理页，限制后台 GC 线程数量（2 并行 1 并发足够 40MB 堆秒级回收）
    "-XX:+UseG1GC",
    "-XX:ConcGCThreads=1",
    "-XX:ParallelGCThreads=2",
    "-XX:G1PeriodicGCInterval=15000",
    "-XX:G1PeriodicGCSystemLoadThreshold=0",
    "-XX:+G1PeriodicGCInvokesConcurrent",
    "-XX:MinHeapFreeRatio=15",
    "-XX:MaxHeapFreeRatio=35",

    // 代码缓存与元空间精简：由 128m 削减至 48m，按需分配，杜绝过量内存预留
    "-XX:InitialCodeCacheSize=4m",
    "-XX:ReservedCodeCacheSize=48m",
    "-XX:+UseCodeCacheFlushing",
    "-XX:MaxMetaspaceSize=96m",
    "-XX:+UseStringDeduplication",

    // Skiko 显存与图形缓冲（32MB 显存缓存，足够保障 Retina/4K 与 CJK 字体流畅，削减 Metal 纹理开销）
    "-Dskiko.buffering=DOUBLE",
    "-Dskiko.gpu.resourceCacheLimit=33554432",
    "-Dskiko.metal.gpu.priority=integrated",
    "-Dapple.awt.application.appearance=system",
    "-Dapple.awt.enableTemplateImages=true",
    "-Dskiko.vsync=true",

    // 协程调度器全方位收紧：核心计算线程 4 个，总并发上限 16 个，IO 并行度 8 个，杜绝高配 Mac 上默认 64+ 线程膨胀
    "-Dkotlinx.coroutines.scheduler.core.pool.size=4",
    "-Dkotlinx.coroutines.scheduler.max.pool.size=16",
    "-Dkotlinx.coroutines.io.parallelism=8"
)

compose.desktop {
    application {
        mainClass = "com.yuzhiqiang.antigravity.studio.MainKt"
        javaHome = javaToolchains.launcherFor(java.toolchain).get().metadata.installationPath.asFile.absolutePath

        jvmArgs += studioJvmArgs

        nativeDistributions {
            modules("java.sql", "java.naming", "java.management", "jdk.management")
            targetFormats(TargetFormat.Dmg, TargetFormat.Pkg, TargetFormat.Msi, TargetFormat.Exe, TargetFormat.Deb, TargetFormat.Rpm)
            packageName = "Antigravity Studio"
            packageVersion = appVersion
            description = "All-in-one desktop hub and productivity studio for Antigravity AI tools"
            vendor = "yuzhiqiang"

            macOS {
                bundleID = "com.yuzhiqiang.antigravity.studio"
                iconFile.set(project.file("src/main/resources/icon.icns"))
                infoPlist {
                    // 由 LaunchServices 在系统层拒绝同一 Bundle 的二次启动，兜底文件锁的时序窗口。
                    extraKeysRawXml = """
                        <key>LSMultipleInstancesProhibited</key>
                        <true/>
                    """.trimIndent()
                }
            }
            windows {
                menuGroup = "Antigravity Studio"
                iconFile.set(project.file("src/main/resources/icon.ico"))
            }
            linux {
                menuGroup = "Development"
                iconFile.set(project.file("src/main/resources/drawable/app-icon.png"))
            }
        }

        buildTypes.release.proguard {
            version.set("7.10.0")
            isEnabled.set(true)
            obfuscate.set(true)
            // 开启 ProGuard 深度字节码优化（方法内联、常量折叠与死代码消除），打破控制流边界，对抗 AI 逆向
            optimize.set(true)
            configurationFiles.from(project.file("proguard-rules.pro"))
        }
    }
}

// 报告单独留存，不进入安装包；缺失报告时 Gradle 会重新执行混淆。
tasks.withType<org.jetbrains.compose.desktop.application.tasks.AbstractProguardTask>().configureEach {
    val reports = layout.buildDirectory.dir("reports/proguard/release")
    val buildType = providers.gradleProperty("buildType").orElse("debug")
    inputs.property("studioBuildType", buildType)
    outputs.dir(reports)
    doFirst {
        check(buildType.get() == "release") {
            "Release 混淆必须使用 -PbuildType=release，避免将 Debug 日志编入正式包"
        }
        reports.get().asFile.mkdirs()
    }
}

// 本地开发运行 (run 任务) 时注入 -Dapp.debug=true 及 JVM 参数
tasks.withType<JavaExec>().configureEach {
    systemProperty("app.debug", "true")
    jvmArgs(studioJvmArgs)
}

val releaseJars = layout.buildDirectory.dir("compose/tmp/main-release/proguard")
val releaseMapping = layout.buildDirectory.file("reports/proguard/release/mapping.txt")
val usageVerification = rootProject.layout.projectDirectory.file("scripts/VerifyReleaseUsage.java")

tasks.register<JavaExec>("verifyReleaseUsage") {
    group = "verification"
    description = "Verify ProGuard-processed usage bytecode without starting the desktop app"
    dependsOn("proguardReleaseJars")
    javaLauncher.set(javaToolchains.launcherFor(java.toolchain))
    classpath = files(releaseJars.map {
        it.asFileTree.matching { include("*.jar") }
    })
    mainClass.set(usageVerification.asFile.absolutePath)
    args(releaseMapping.get().asFile.absolutePath)
    jvmArgs("-Xverify:all")
    inputs.file(usageVerification)
    inputs.file(releaseMapping)
}
