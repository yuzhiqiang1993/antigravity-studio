import org.gradle.language.jvm.tasks.ProcessResources
import org.jetbrains.compose.desktop.application.dsl.TargetFormat

plugins {
    alias(libs.plugins.kotlinJvm)
    alias(libs.plugins.composeMultiplatform)
    alias(libs.plugins.composeCompiler)
}

kotlin {
    jvmToolchain(21)
}

val appVersion = providers.gradleProperty("app.version").get()

dependencies {
    implementation(project(":shared"))

    implementation(compose.desktop.currentOs)
    implementation(libs.kotlinx.coroutinesSwing)
    implementation(libs.kotlinx.datetime)
    implementation(libs.compose.components.uiToolingPreview)
    implementation(libs.koin.core)
    implementation("org.slf4j:slf4j-nop:2.0.16")
}

val studioJvmArgs = listOf(
    "-Dapple.awt.application.appearance=system",
    "-Dskiko.vsync=true",
    "-Xmx768m",
    "-Xms256m",
    "-XX:+UseG1GC",
    "-XX:G1PeriodicGCInterval=15000",
    "-XX:+G1PeriodicGCInvokesConcurrent",
    "-XX:MinHeapFreeRatio=10",
    "-XX:MaxHeapFreeRatio=30",
    "-Dskiko.gpu.resourceCacheLimit=64M",
    "-Dskiko.metal.gpu.priority=integrated"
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
            isEnabled.set(false)
        }
    }
}

// 本地开发运行 (run 任务) 时注入 -Dapp.debug=true 及 JVM 优化参数
tasks.withType<JavaExec>().configureEach {
    systemProperty("app.debug", "true")
    jvmArgs(studioJvmArgs)
}


