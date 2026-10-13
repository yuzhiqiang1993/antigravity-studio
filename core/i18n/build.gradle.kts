plugins {
    alias(libs.plugins.kotlinJvm)
}

kotlin {
    jvmToolchain(25)
}

dependencies {
    implementation(project(":core:model"))
    testImplementation(libs.bundles.jvm.test)
}
