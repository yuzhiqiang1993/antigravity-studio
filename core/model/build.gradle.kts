plugins {
    alias(libs.plugins.kotlinJvm)
    alias(libs.plugins.kotlinSerialization)
}

kotlin {
    jvmToolchain(21)
}

dependencies {
    implementation(libs.kotlinx.coroutines.core)
    implementation(libs.kotlinx.serialization.json)
    implementation(libs.kotlinx.datetime)
    implementation(libs.kermit)

    testImplementation(libs.kotlin.test)
    testImplementation(libs.kotlin.testJunit)
    testImplementation(libs.junit)
    testImplementation(libs.kotlinx.coroutines.core)
    testImplementation(libs.kotlinx.datetime)
    testImplementation(libs.kotlinx.serialization.json)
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
