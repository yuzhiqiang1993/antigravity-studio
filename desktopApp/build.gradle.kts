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
    // 放开堆下限与收敛上限
    "-Xms32m",
    "-Xmx512m",
    "-XX:SoftMaxHeapSize=320m",

    // 压制 Metaspace 虚拟预留，降低 macOS 活动监视器 footprint 记账
    // 实测 Metaspace 稳定在 ~90M、class space ~9M，上限给足余量即可
    "-XX:MaxMetaspaceSize=192m",
    "-XX:CompressedClassSpaceSize=96m",

    // 积极归还空闲物理内存给 macOS（适度放宽比率，避免过低阈值造成高频 GC 丢帧）
    "-XX:+UseG1GC",
    "-XX:G1PeriodicGCInterval=10000",
    "-XX:+G1PeriodicGCInvokesConcurrent",
    "-XX:MinHeapFreeRatio=20",
    "-XX:MaxHeapFreeRatio=40",
    "-XX:-ShrinkHeapInSteps",

    // 线程栈、代码缓存与并发压制
    "-Xss384k",
    "-XX:CICompilerCount=2",
    "-XX:ParallelGCThreads=2",
    "-XX:ConcGCThreads=1",
    "-XX:ReservedCodeCacheSize=64m",
    "-XX:+UseCodeCacheFlushing",
    "-XX:+UseStringDeduplication",

    // Skiko 显存与图形缓冲（提升显存缓存至 64M，彻底避免高分屏/Retina 纹理颠簸丢帧）
    "-Dskiko.buffering=DOUBLE",
    "-Dskiko.gpu.resourceCacheLimit=64M",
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
            // 首次启用先保证反射、JNI 与 Compose 兼容；仍执行代码裁剪和名称混淆。
            optimize.set(false)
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
