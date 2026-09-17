plugins {
    alias(libs.plugins.kotlinJvm)
    alias(libs.plugins.composeMultiplatform)
    alias(libs.plugins.composeCompiler)
    alias(libs.plugins.kotlinSerialization)
    alias(libs.plugins.ksp)
    alias(libs.plugins.androidxRoom)
}

kotlin {
    jvmToolchain(21)
}

compose.resources {
    packageOfResClass = "antigravity_studio.shared.generated.resources"
    generateResClass = always
}

dependencies {
    implementation(libs.compose.runtime)
    implementation(libs.compose.foundation)
    implementation(libs.compose.material3)
    implementation(libs.compose.material.icons.extended)
    implementation(libs.compose.ui)
    implementation(libs.compose.components.resources)
    implementation(libs.compose.components.uiToolingPreview)
    implementation(libs.androidx.lifecycle.viewmodelCompose)
    implementation(libs.androidx.lifecycle.runtimeCompose)

    // Coroutines & Serialization
    implementation(libs.kotlinx.coroutines.core)
    implementation(libs.kotlinx.serialization.json)
    implementation(libs.kotlinx.datetime)

    // Logging (Kermit)
    implementation(libs.kermit)

    // Koin DI
    implementation(libs.koin.core)
    implementation(libs.koin.compose)
    implementation(libs.koin.compose.viewmodel)

    // Settings
    implementation(libs.multiplatform.settings)
    implementation(libs.multiplatform.settings.noarg)

    // Ktor Server & Client
    implementation(libs.ktor.server.core)
    implementation(libs.ktor.server.cio)
    implementation(libs.ktor.server.cors)
    implementation(libs.ktor.server.content.negotiation)
    implementation(libs.ktor.server.sse)
    implementation(libs.ktor.client.core)
    implementation(libs.ktor.client.cio)
    implementation(libs.ktor.client.okhttp)
    implementation(libs.ktor.client.content.negotiation)
    implementation(libs.ktor.client.logging)
    implementation(libs.ktor.serialization.kotlinx.json)

    // SQLite Database for host detection
    implementation(libs.sqlite.jdbc)

    // JNA for native Windows Credential Manager
    implementation(libs.jna)
    implementation(libs.jna.platform)

    // JTokkit for standard o200k_base tokenizer
    implementation(libs.jtokkit)

    // Room JVM
    implementation(libs.androidx.room.runtime)
    implementation(libs.androidx.sqlite.bundled)

    testImplementation(libs.kotlin.test)
    testImplementation(libs.kotlin.testJunit)
    testRuntimeOnly(compose.desktop.currentOs)
    testImplementation(libs.kotlinx.coroutines.core)
    testImplementation(libs.kotlinx.datetime)
    testImplementation(libs.kotlinx.serialization.json)
    ksp(libs.androidx.room.compiler)
}

room {
    schemaDirectory("$projectDir/schemas")
}

// ---------------------------------------------------------------------------
// 利用 Gradle 原生 Task 生成 BuildInfo (类似 Android BuildConfig，零外部插件依赖)
// ---------------------------------------------------------------------------
abstract class GenerateBuildConfigTask : DefaultTask() {
    @get:Input
    abstract val debugMode: Property<Boolean>

    @get:Input
    abstract val buildType: Property<String>

    @get:Input
    abstract val versionName: Property<String>

    @get:Input
    abstract val versionCode: Property<Int>

    @get:OutputDirectory
    abstract val outputDir: DirectoryProperty

    @TaskAction
    fun generate() {
        val out = outputDir.get().asFile
        val packageDir = File(out, "com/yuzhiqiang/antigravity")
        packageDir.mkdirs()
        val isDebug = debugMode.get()
        File(packageDir, "BuildInfo.kt").writeText(
            """
            package com.yuzhiqiang.antigravity

            /**
             * 由 Gradle 原生任务自动生成的构建环境信息（对标 Android BuildConfig）
             */
            object BuildInfo {
                const val DEBUG: Boolean = $isDebug
                const val BUILD_TYPE: String = "${buildType.get()}"
                const val VERSION_NAME: String = "${versionName.get()}"
                const val VERSION_CODE: Int = ${versionCode.get()}
                val IS_RELEASE: Boolean = !$isDebug
            }
            """.trimIndent() + "\n"
        )
    }
}

// 所有入口使用同一显式构建类型；附带打包任务不会再改变测试配置。
val effectiveBuildType = providers.gradleProperty("buildType").orElse("debug").get()
require(effectiveBuildType in setOf("debug", "release")) { "buildType 必须为 debug 或 release" }

val generateBuildConfig = tasks.register<GenerateBuildConfigTask>("generateBuildConfig") {
    debugMode.set(effectiveBuildType == "debug")
    buildType.set(effectiveBuildType)
    versionName.set(providers.gradleProperty("app.version"))
    versionCode.set(providers.gradleProperty("app.versionCode").map(String::toInt))
    outputDir.set(layout.buildDirectory.dir("generated/source/buildConfig/main/kotlin"))
}

kotlin.sourceSets.named("main") {
    kotlin.srcDir(generateBuildConfig.map { it.outputDir.get().asFile })
}
