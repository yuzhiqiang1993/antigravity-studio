plugins {
    alias(libs.plugins.kotlinJvm)
    alias(libs.plugins.kotlinSerialization)
}

kotlin {
    jvmToolchain(21)
}

dependencies {
    implementation(project(":core:contracts"))
    implementation(project(":core:model"))
    implementation(project(":core:runtime"))
    implementation(project(":core:network"))
    implementation(project(":core:i18n"))
    implementation(project(":data"))
    implementation(project(":host"))
    implementation(project(":proxy"))

    // Coroutines & Serialization
    implementation(libs.kotlinx.coroutines.core)
    implementation(libs.kotlinx.serialization.json)
    implementation(libs.kotlinx.datetime)

    // Remaining title and screening HTTP implementations are transitional.
    implementation(libs.ktor.client.core)
    implementation(libs.ktor.client.okhttp)
    implementation(libs.ktor.client.content.negotiation)
    implementation(libs.ktor.serialization.kotlinx.json)

    testImplementation(libs.bundles.jvm.test)
    testImplementation(testFixtures(project(":core:contracts")))
    testImplementation(testFixtures(project(":host")))
    testImplementation(libs.ktor.client.cio)
    testRuntimeOnly(libs.sqlite.jdbc)
}
