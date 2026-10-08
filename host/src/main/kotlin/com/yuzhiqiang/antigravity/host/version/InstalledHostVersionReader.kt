package com.yuzhiqiang.antigravity.host.version

import java.io.File

private val MACOS_SHORT_VERSION_REGEX = Regex("<key>CFBundleShortVersionString</key>\\s*<string>([^<]+)</string>")
private val MACOS_BUNDLE_VERSION_REGEX = Regex("<key>CFBundleVersion</key>\\s*<string>([^<]+)</string>")
private val PACKAGE_JSON_VERSION_REGEX = Regex("\"version\"\\s*:\\s*\"([^\"]+)\"")

internal fun readInstalledHostVersion(root: File): String? {
    if (!root.exists()) return null

    val infoPlist = File(root, "Contents/Info.plist")
    if (infoPlist.exists()) {
        val content = runCatching { infoPlist.readText() }.getOrNull() ?: return null
        val match = MACOS_SHORT_VERSION_REGEX.find(content)
            ?: MACOS_BUNDLE_VERSION_REGEX.find(content)
        if (match != null) return match.groupValues[1].trim()
    }

    val packageJson = File(root, "resources/app/package.json")
    if (packageJson.exists()) {
        val content = runCatching { packageJson.readText() }.getOrNull() ?: return null
        val match = PACKAGE_JSON_VERSION_REGEX.find(content)
        if (match != null) return match.groupValues[1].trim()
    }

    return null
}
