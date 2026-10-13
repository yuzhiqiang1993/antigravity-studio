plugins {
    `java-library`
    alias(libs.plugins.kotlinJvm)
}

kotlin {
    jvmToolchain(25)
}

dependencies {
    implementation(project(":core:model"))
    // Public dispatchers and inline logging expose these types to callers.
    api(libs.kotlinx.coroutines.core)
    api(libs.kermit)
    testImplementation(libs.bundles.jvm.test)
}
