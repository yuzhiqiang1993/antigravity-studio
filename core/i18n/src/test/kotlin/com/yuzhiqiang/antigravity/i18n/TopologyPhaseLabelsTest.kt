package com.yuzhiqiang.antigravity.i18n

import com.yuzhiqiang.antigravity.domain.model.routing.SessionFlowPhase
import kotlin.test.*

class TopologyPhaseLabelsTest {
    @Test fun allPhasesHaveSeparateEnglishAndChineseLabels() {
        for (phase in SessionFlowPhase.entries) {
            val english = StringsEn.topologyPhaseLabel(phase)
            val chinese = StringsZh.topologyPhaseLabel(phase)
            assertTrue(english.isNotBlank())
            assertTrue(chinese.isNotBlank())
            assertNotEquals(english, chinese)
            assertFalse(english.any { it.code in 0x4e00..0x9fff })
        }
        assertEquals("回复已写出", StringsZh.topologyPhaseLabel(SessionFlowPhase.COMPLETED))
        assertEquals("回复回传中断", StringsZh.topologyPhaseLabel(SessionFlowPhase.INTERRUPTED))
    }
}
