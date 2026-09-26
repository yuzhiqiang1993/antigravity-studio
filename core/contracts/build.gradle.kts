plugins {
    `java-test-fixtures`
    `java-library`
    alias(libs.plugins.kotlinJvm)
}

kotlin {
    jvmToolchain(21)
}

dependencies {
    // Contract signatures expose model values and asynchronous streams.
    api(project(":core:model"))
    api(libs.kotlinx.coroutines.core)
}
