import org.jetbrains.compose.desktop.application.dsl.TargetFormat

plugins {
    alias(libs.plugins.kotlinJvm)
    alias(libs.plugins.composeMultiplatform)
    alias(libs.plugins.composeCompiler)
    alias(libs.plugins.kotlinSerialization)
}

kotlin {
    jvmToolchain(21)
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
    // 极限收敛最大堆与软上限：小工具平稳运行仅需 80~120MB
    "-Xms32m",
    "-Xmx512m",
    "-XX:SoftMaxHeapSize=160m",

    // 压制 Metaspace 与类空间虚拟预留
    "-XX:MetaspaceSize=48m",
    "-XX:MaxMetaspaceSize=96m",
    "-XX:CompressedClassSpaceSize=32m",

    // 均衡归还空闲物理内存给操作系统内核（空闲 15 秒触发并发 GC 并立即 uncommit 归还物理内存，避免高频扫堆空转 CPU）
    "-XX:+UseG1GC",
    "-XX:G1PeriodicGCInterval=15000",
    "-XX:G1PeriodicGCSystemLoadThreshold=0.5",
    "-XX:+G1PeriodicGCInvokesConcurrent",
    "-XX:MinHeapFreeRatio=10",
    "-XX:MaxHeapFreeRatio=25",
    "-XX:-ShrinkHeapInSteps",

    // 避免启动预先提交物理页
    "-XX:-AlwaysPreTouch",

    // 线程栈、代码缓存与并发压制
    "-Xss384k",
    "-XX:CICompilerCount=2",
    "-XX:ParallelGCThreads=2",
    "-XX:ConcGCThreads=1",
    "-XX:ReservedCodeCacheSize=48m",
    "-XX:+UseCodeCacheFlushing",
    "-XX:+UseStringDeduplication",

    // Skiko 显存与图形缓冲（显存缓存限制 8M，兼顾双缓冲顺畅与极简显存开销）
    "-Dskiko.buffering=DOUBLE",
    "-Dskiko.gpu.resourceCacheLimit=8388608",
    "-Dskiko.metal.gpu.priority=integrated",
    "-Dapple.awt.application.appearance=system",
    "-Dapple.awt.enableTemplateImages=true",
    "-Dskiko.vsync=true"
)

compose.desktop {
    application {
        mainClass = "com.yuzhiqiang.antigravity.studio.MainKt"

        jvmArgs += studioJvmArgs

        nativeDistributions {
            modules("java.sql", "java.naming")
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

// 本地开发运行 (run 任务) 时注入 -Dapp.debug=true 及 JVM 优化参数
tasks.withType<JavaExec>().configureEach {
    systemProperty("app.debug", "true")
    jvmArgs(studioJvmArgs)
}
