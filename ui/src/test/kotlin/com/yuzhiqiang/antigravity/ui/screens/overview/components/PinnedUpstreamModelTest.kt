package com.yuzhiqiang.antigravity.ui.screens.overview.components

import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertNull

class PinnedUpstreamModelTest {

    private val model = "DeepSeek V4.1 Flash (Max)"

    private fun PinnedUpstreamModel.confirm(upstream: String?) = observe(
        modelDisplayName = model,
        isPending = false,
        isUpstreamModelReported = true,
        upstreamModelName = upstream
    )

    private fun PinnedUpstreamModel.inFlight() = observe(
        modelDisplayName = model,
        isPending = true,
        isUpstreamModelReported = false,
        upstreamModelName = null
    )

    @Test
    fun confirmedUpstreamStaysAcrossFollowingRequests() {
        val confirmed = PinnedUpstreamModel().confirm("deepseek-reasoner")
        val nextRequest = confirmed.inFlight()

        assertEquals(model, nextRequest.modelKey)
        assertEquals("deepseek-reasoner", nextRequest.name)
    }

    @Test
    fun upstreamSilentResponseKeepsPreviousConclusion() {
        val confirmed = PinnedUpstreamModel().confirm("deepseek-reasoner")
        val silent = confirmed.observe(
            modelDisplayName = model,
            isPending = false,
            isUpstreamModelReported = false,
            upstreamModelName = null
        )

        assertEquals("deepseek-reasoner", silent.name)
    }

    @Test
    fun upstreamMatchingRuntimeModelClearsTheLabel() {
        val cleared = PinnedUpstreamModel().confirm("deepseek-reasoner").confirm(null)

        assertEquals(model, cleared.modelKey)
        assertNull(cleared.name)
    }

    @Test
    fun switchingRuntimeModelDropsStaleConclusion() {
        val switched = PinnedUpstreamModel().confirm("deepseek-reasoner").observe(
            modelDisplayName = "Claude 4.6 Opus (High)",
            isPending = false,
            isUpstreamModelReported = true,
            upstreamModelName = null
        )

        assertEquals("Claude 4.6 Opus (High)", switched.modelKey)
        assertNull(switched.name)
    }

    @Test
    fun changedUpstreamModelReplacesThePinnedValue() {
        val replaced = PinnedUpstreamModel().confirm("deepseek-reasoner").confirm("deepseek-v4")

        assertEquals("deepseek-v4", replaced.name)
    }

    @Test
    fun inFlightRequestWithReportedUpstreamImmediatelyUpdatesPinnedModel() {
        val inFlightWithUpstream = PinnedUpstreamModel().observe(
            modelDisplayName = model,
            isPending = true,
            isUpstreamModelReported = true,
            upstreamModelName = "deepseek-reasoner"
        )

        assertEquals(model, inFlightWithUpstream.modelKey)
        assertEquals("deepseek-reasoner", inFlightWithUpstream.name)
    }
}
