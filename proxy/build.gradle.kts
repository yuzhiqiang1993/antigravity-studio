plugins {
    alias(libs.plugins.kotlinJvm)
    alias(libs.plugins.kotlinSerialization)
    `java-test-fixtures`
}

kotlin {
    jvmToolchain(25)
}

dependencies {
    implementation(project(":core:contracts"))
    implementation(project(":core:model"))
    implementation(project(":core:runtime"))
    implementation(project(":core:network"))

    // Coroutines & Serialization
    implementation(libs.kotlinx.coroutines.core)
    implementation(libs.kotlinx.serialization.json)

    // Ktor Server & Client
    implementation(libs.ktor.server.core)
    implementation(libs.ktor.server.cio)
    implementation(libs.ktor.client.core)
    implementation(libs.ktor.client.okhttp)
    implementation(libs.ktor.client.content.negotiation)
    implementation(libs.ktor.serialization.kotlinx.json)

    // JTokkit for standard o200k_base tokenizer
    implementation(libs.jtokkit)

    testImplementation(libs.bundles.jvm.test)
    testImplementation(libs.kotlinx.coroutines.test)
    testImplementation(testFixtures(project(":core:contracts")))
    testImplementation(libs.ktor.client.cio)
}

tasks.test {
    systemProperty("updateGolden", System.getProperty("updateGolden") ?: "false")
}

