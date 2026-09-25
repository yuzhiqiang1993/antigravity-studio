package com.yuzhiqiang.antigravity.studio

import org.junit.After
import org.junit.Before
import org.junit.Test
import kotlin.test.assertEquals

class MainSystemPropertiesTest {

    private val monitoredProperties = listOf(
        "skiko.gpu.resourceCacheLimit",
        "skiko.buffering",
        "skiko.vsync",
        "skiko.metal.gpu.priority",
        "skiko.renderApi",
        "apple.awt.application.appearance",
        "apple.awt.enableTemplateImages"
    )

    private val originalProperties = mutableMapOf<String, String?>()

    @Before
    fun setUp() {
        for (prop in monitoredProperties) {
            originalProperties[prop] = System.getProperty(prop)
        }
    }

    @After
    fun tearDown() {
        for (prop in monitoredProperties) {
            val orig = originalProperties[prop]
            if (orig != null) {
                System.setProperty(prop, orig)
            } else {
                System.clearProperty(prop)
            }
        }
    }

    @Test
    fun `testDefaultGpuResourceCacheLimitWhenUnset`() {
        System.clearProperty("skiko.gpu.resourceCacheLimit")
        configureDesktopSystemProperties()
        assertEquals("16777216", System.getProperty("skiko.gpu.resourceCacheLimit"))
    }

    @Test
    fun `testPreserveExternalGpuResourceCacheLimitWhenSpecified`() {
        System.setProperty("skiko.gpu.resourceCacheLimit", "33554432")
        configureDesktopSystemProperties()
        assertEquals("33554432", System.getProperty("skiko.gpu.resourceCacheLimit"))

        System.setProperty("skiko.gpu.resourceCacheLimit", "16M")
        configureDesktopSystemProperties()
        assertEquals("16M", System.getProperty("skiko.gpu.resourceCacheLimit"))
    }

    @Test
    fun `testDefaultBufferingWhenUnset`() {
        System.clearProperty("skiko.buffering")
        configureDesktopSystemProperties()
        assertEquals("DOUBLE", System.getProperty("skiko.buffering"))
    }

    @Test
    fun `testPreserveExternalBufferingWhenSpecified`() {
        System.setProperty("skiko.buffering", "TRIPLE")
        configureDesktopSystemProperties()
        assertEquals("TRIPLE", System.getProperty("skiko.buffering"))
    }

    @Test
    fun `testBlankPropertyFallbacks`() {
        System.setProperty("skiko.gpu.resourceCacheLimit", "   ")
        System.setProperty("skiko.buffering", "")
        configureDesktopSystemProperties()
        assertEquals("16777216", System.getProperty("skiko.gpu.resourceCacheLimit"))
        assertEquals("DOUBLE", System.getProperty("skiko.buffering"))
    }

    @Test
    fun `testCommonGraphicsPropertiesConfigured`() {
        configureDesktopSystemProperties()
        assertEquals("true", System.getProperty("skiko.vsync"))
        assertEquals("integrated", System.getProperty("skiko.metal.gpu.priority"))

        val osName = System.getProperty("os.name", "").lowercase()
        if (osName.contains("mac")) {
            assertEquals("METAL", System.getProperty("skiko.renderApi"))
            assertEquals("system", System.getProperty("apple.awt.application.appearance"))
            assertEquals("true", System.getProperty("apple.awt.enableTemplateImages"))
        } else if (osName.contains("win")) {
            assertEquals("DIRECT3D", System.getProperty("skiko.renderApi"))
        }
    }
}
