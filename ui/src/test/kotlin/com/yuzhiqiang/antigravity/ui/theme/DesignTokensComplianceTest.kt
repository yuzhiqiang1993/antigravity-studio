package com.yuzhiqiang.antigravity.ui.theme

import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.luminance
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.TextUnit
import androidx.compose.ui.unit.TextUnitType
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import com.yuzhiqiang.antigravity.ui.screens.usage.UsageVisualTokens
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertTrue

class DesignTokensComplianceTest {

    private fun assertEvenIntegerDp(name: String, value: Dp, allowOneException: Boolean = false) {
        val floatVal = value.value
        assertEquals(0f, floatVal % 1f, "[$name] $value must be an integer, but has decimal remainder")
        val intVal = floatVal.toInt()
        if (allowOneException && intVal == 1) {
            return
        }
        assertEquals(0, intVal % 2, "[$name] $value must be an even integer (received odd $intVal)")
        assertTrue(intVal >= 0, "[$name] $value must be non-negative")
    }

    private fun assertEvenIntegerSp(name: String, value: TextUnit, allowMd3SmallException: Boolean = false) {
        assertEquals(TextUnitType.Sp, value.type, "[$name] must be in sp units")
        val floatVal = value.value
        assertEquals(0f, floatVal % 1f, "[$name] $value must be an integer, but has decimal remainder")
        val intVal = floatVal.toInt()
        assertTrue(intVal >= 11, "[$name] $value must be at least 11.sp to guarantee readability on desktop (disallowed <= 10.sp)")
        if (allowMd3SmallException && intVal == 11) {
            return
        }
        assertEquals(0, intVal % 2, "[$name] $value must be an even integer (received odd $intVal)")
        assertTrue(intVal > 0, "[$name] $value must be strictly positive")
    }

    private fun assertValidTypographySp(name: String, value: TextUnit) {
        assertEquals(TextUnitType.Sp, value.type, "[$name] must be in sp units")
        val floatVal = value.value
        assertEquals(0f, floatVal % 1f, "[$name] $value must be an integer, but has decimal remainder")
        val intVal = floatVal.toInt()
        assertTrue(intVal >= 11, "[$name] $value must be at least 11.sp to guarantee readability on desktop (disallowed <= 10.sp)")
        assertTrue(intVal > 0, "[$name] $value must be strictly positive")
    }

    @Test
    fun `verify AppTokens Spacing tokens are all even integers`() {
        assertEvenIntegerDp("Spacing.none", AppTokens.Spacing.none)
        assertEvenIntegerDp("Spacing.xxs", AppTokens.Spacing.xxs)
        assertEvenIntegerDp("Spacing.xs", AppTokens.Spacing.xs)
        assertEvenIntegerDp("Spacing.sm", AppTokens.Spacing.sm)
        assertEvenIntegerDp("Spacing.md", AppTokens.Spacing.md)
        assertEvenIntegerDp("Spacing.lg", AppTokens.Spacing.lg)
        assertEvenIntegerDp("Spacing.xl", AppTokens.Spacing.xl)
        assertEvenIntegerDp("Spacing.xxl", AppTokens.Spacing.xxl)

        assertEvenIntegerDp("Spacing.pageHorizontal", AppTokens.Spacing.pageHorizontal)
        assertEvenIntegerDp("Spacing.pageVertical", AppTokens.Spacing.pageVertical)
        assertEvenIntegerDp("Spacing.pageSection", AppTokens.Spacing.pageSection)
        assertEvenIntegerDp("Spacing.section", AppTokens.Spacing.section)
        assertEvenIntegerDp("Spacing.card", AppTokens.Spacing.card)
        assertEvenIntegerDp("Spacing.content", AppTokens.Spacing.content)
        assertEvenIntegerDp("Spacing.control", AppTokens.Spacing.control)
        assertEvenIntegerDp("Spacing.compact", AppTokens.Spacing.compact)
    }

    @Test
    fun `verify AppTokens Size tokens are all even integers`() {
        assertEvenIntegerDp("Size.sidebarWidth", AppTokens.Size.sidebarWidth)
        assertEvenIntegerDp("Size.sidebarTopPadding", AppTokens.Size.sidebarTopPadding)
        assertEvenIntegerDp("Size.sidebarBottomPadding", AppTokens.Size.sidebarBottomPadding)
        assertEvenIntegerDp("Size.navigationItemHeight", AppTokens.Size.navigationItemHeight)
        assertEvenIntegerDp("Size.navigationItemIconSize", AppTokens.Size.navigationItemIconSize)

        assertEvenIntegerDp("Size.dialogWidth", AppTokens.Size.dialogWidth)
        assertEvenIntegerDp("Size.dialogHeight", AppTokens.Size.dialogHeight)
        assertEvenIntegerDp("Size.modelLatencyDialogWidth", AppTokens.Size.modelLatencyDialogWidth)
        assertEvenIntegerDp("Size.modelLatencyDialogMaxHeight", AppTokens.Size.modelLatencyDialogMaxHeight)
        assertEvenIntegerDp("Size.singleModelDialogHeight", AppTokens.Size.singleModelDialogHeight)
        assertEvenIntegerDp("Size.debugDialogWidth", AppTokens.Size.debugDialogWidth)
        assertEvenIntegerDp("Size.debugDialogMinHeight", AppTokens.Size.debugDialogMinHeight)
        assertEvenIntegerDp("Size.debugDialogMaxHeight", AppTokens.Size.debugDialogMaxHeight)

        assertEvenIntegerDp("Size.searchFieldWidth", AppTokens.Size.searchFieldWidth)
        assertEvenIntegerDp("Size.modelSearchFieldWidth", AppTokens.Size.modelSearchFieldWidth)
        assertEvenIntegerDp("Size.presetGridMinWidth", AppTokens.Size.presetGridMinWidth)
        assertEvenIntegerDp("Size.presetGridHeight", AppTokens.Size.presetGridHeight)

        assertEvenIntegerDp("Size.controlHeight", AppTokens.Size.controlHeight)
        assertEvenIntegerDp("Size.fieldHeight", AppTokens.Size.fieldHeight)
        assertEvenIntegerDp("Size.compactControlHeight", AppTokens.Size.compactControlHeight)

        assertEvenIntegerDp("Size.iconSmall", AppTokens.Size.iconSmall)
        assertEvenIntegerDp("Size.iconMedium", AppTokens.Size.iconMedium)
        assertEvenIntegerDp("Size.iconLarge", AppTokens.Size.iconLarge)
        assertEvenIntegerDp("Size.statusDot", AppTokens.Size.statusDot)
        assertEvenIntegerDp("Size.debugCodePadding", AppTokens.Size.debugCodePadding)
        assertEvenIntegerDp("Size.brandMark", AppTokens.Size.brandMark)
        assertEvenIntegerDp("Size.emptyStateHeight", AppTokens.Size.emptyStateHeight)
    }

    @Test
    fun `verify AppTokens Radius tokens are all even integers`() {
        assertEvenIntegerDp("Radius.none", AppTokens.Radius.none)
        assertEvenIntegerDp("Radius.xs", AppTokens.Radius.xs)
        assertEvenIntegerDp("Radius.small", AppTokens.Radius.small)
        assertEvenIntegerDp("Radius.medium", AppTokens.Radius.medium)
        assertEvenIntegerDp("Radius.large", AppTokens.Radius.large)
        assertEvenIntegerDp("Radius.xl", AppTokens.Radius.xl)
        assertEvenIntegerDp("Radius.dialog", AppTokens.Radius.dialog)
        assertEvenIntegerDp("Radius.pill", AppTokens.Radius.pill)
    }

    @Test
    fun `verify AppTokens Elevation tokens are all even integers`() {
        assertEvenIntegerDp("Elevation.level0", AppTokens.Elevation.level0)
        assertEvenIntegerDp("Elevation.level1", AppTokens.Elevation.level1)
        assertEvenIntegerDp("Elevation.level2", AppTokens.Elevation.level2)
        assertEvenIntegerDp("Elevation.level3", AppTokens.Elevation.level3)
        assertEvenIntegerDp("Elevation.level4", AppTokens.Elevation.level4)
        assertEvenIntegerDp("Elevation.level5", AppTokens.Elevation.level5)
        assertEvenIntegerDp("Elevation.card", AppTokens.Elevation.card)
        assertEvenIntegerDp("Elevation.floating", AppTokens.Elevation.floating)
        assertEvenIntegerDp("Elevation.dialog", AppTokens.Elevation.dialog)
    }

    @Test
    fun `verify AppTokens Typography tokens comply with desktop scale and even integer rule with MD3 exception`() {
        assertEvenIntegerSp("Typography.display", AppTokens.Typography.display)
        assertEvenIntegerSp("Typography.headline", AppTokens.Typography.headline)
        assertEvenIntegerSp("Typography.titleLarge", AppTokens.Typography.titleLarge)
        assertEvenIntegerSp("Typography.title", AppTokens.Typography.title)
        assertEvenIntegerSp("Typography.titleSmall", AppTokens.Typography.titleSmall)
        assertEvenIntegerSp("Typography.bodyLarge", AppTokens.Typography.bodyLarge)
        assertEvenIntegerSp("Typography.body", AppTokens.Typography.body)
        assertEvenIntegerSp("Typography.bodySmall", AppTokens.Typography.bodySmall)
        assertEvenIntegerSp("Typography.labelLarge", AppTokens.Typography.labelLarge)
        assertEvenIntegerSp("Typography.label", AppTokens.Typography.label)
        assertEvenIntegerSp("Typography.labelSmall", AppTokens.Typography.labelSmall, allowMd3SmallException = true)
        assertEvenIntegerSp("Typography.caption", AppTokens.Typography.caption, allowMd3SmallException = true)
        assertEvenIntegerSp("Typography.micro", AppTokens.Typography.micro, allowMd3SmallException = true)
    }

    @Test
    fun `verify AppTokens Motion tokens are all even duration integers`() {
        val durations = mapOf(
            "interaction" to AppTokens.Motion.interaction,
            "hover" to AppTokens.Motion.hover,
            "navigationEnter" to AppTokens.Motion.navigationEnter,
            "navigationExit" to AppTokens.Motion.navigationExit,
            "containerEnter" to AppTokens.Motion.containerEnter,
            "containerExit" to AppTokens.Motion.containerExit,
            "stepTransitionExit" to AppTokens.Motion.stepTransitionExit,
            "dataUpdate" to AppTokens.Motion.dataUpdate,
            "durationShort" to AppTokens.Motion.durationShort,
            "durationMedium" to AppTokens.Motion.durationMedium,
            "durationLong" to AppTokens.Motion.durationLong,
            "durationShimmer" to AppTokens.Motion.durationShimmer,
            "durationRotate" to AppTokens.Motion.durationRotate,
            "pulse" to AppTokens.Motion.pulse,
            "badgePulse" to AppTokens.Motion.badgePulse,
            "cardEnter" to AppTokens.Motion.cardEnter,
            "tabScroll" to AppTokens.Motion.tabScroll,
            "cardBreathing" to AppTokens.Motion.cardBreathing,
            "servingBorderCycle" to AppTokens.Motion.servingBorderCycle,
            "servingBorderBaseCycle" to AppTokens.Motion.servingBorderBaseCycle,
            "servingBorderBaseDuration" to AppTokens.Motion.servingBorderBaseDuration
        )

        for ((name, ms) in durations) {
            assertTrue(ms > 0, "Motion.$name must be positive")
            assertEquals(0, ms % 2, "Motion.$name must be even (received $ms)")
        }

        assertEvenIntegerDp("Motion.navigationOffset", AppTokens.Motion.navigationOffset)
        assertEvenIntegerDp("Motion.servingBorderSpeed", AppTokens.Motion.servingBorderSpeed)
        assertEvenIntegerDp("Motion.servingBorderBasePerimeter", AppTokens.Motion.servingBorderBasePerimeter)
    }

    @Test
    fun `verify StudioDesignTokens sizes and padding are all even integers`() {
        assertEvenIntegerDp("Sizes.searchFieldWidth", StudioDesignTokens.Sizes.searchFieldWidth)
        assertEvenIntegerDp("Sizes.searchFieldHeight", StudioDesignTokens.Sizes.searchFieldHeight)
        assertEvenIntegerDp("Sizes.topButtonHeight", StudioDesignTokens.Sizes.topButtonHeight)
        assertEvenIntegerDp("Sizes.topIconButtonSize", StudioDesignTokens.Sizes.topIconButtonSize)
        assertEvenIntegerDp("Sizes.topIconInnerSize", StudioDesignTokens.Sizes.topIconInnerSize)
        assertEvenIntegerDp("Sizes.chipHeight", StudioDesignTokens.Sizes.chipHeight)
        assertEvenIntegerDp("Sizes.cardActionSize", StudioDesignTokens.Sizes.cardActionSize)
        assertEvenIntegerDp("Sizes.cardActionIconSize", StudioDesignTokens.Sizes.cardActionIconSize)
        assertEvenIntegerDp("Sizes.progressBarHeight", StudioDesignTokens.Sizes.progressBarHeight)
        assertEvenIntegerDp("Sizes.checkboxSize", StudioDesignTokens.Sizes.checkboxSize)
        assertEvenIntegerDp("Sizes.avatarDotSize", StudioDesignTokens.Sizes.avatarDotSize)

        assertEvenIntegerDp("CornerRadius.xs", StudioDesignTokens.CornerRadius.xs)
        assertEvenIntegerDp("CornerRadius.sm", StudioDesignTokens.CornerRadius.sm)
        assertEvenIntegerDp("CornerRadius.md", StudioDesignTokens.CornerRadius.md)
        assertEvenIntegerDp("CornerRadius.card", StudioDesignTokens.CornerRadius.card)
        assertEvenIntegerDp("CornerRadius.pill", StudioDesignTokens.CornerRadius.pill)

        assertEvenIntegerDp("Padding.cardInner", StudioDesignTokens.Padding.cardInner)
        assertEvenIntegerDp("Padding.innerBlock", StudioDesignTokens.Padding.innerBlock)
        assertEvenIntegerDp("Padding.spaceBetweenRows", StudioDesignTokens.Padding.spaceBetweenRows)
        assertEvenIntegerDp("Padding.spaceBetweenColumns", StudioDesignTokens.Padding.spaceBetweenColumns)
        assertEvenIntegerDp("Padding.topBarHorizontal", StudioDesignTokens.Padding.topBarHorizontal)
        assertEvenIntegerDp("Padding.topBarVertical", StudioDesignTokens.Padding.topBarVertical)

        assertValidTypographySp("TextSize.pageTitle", StudioDesignTokens.TextSize.pageTitle)
        assertValidTypographySp("TextSize.sectionTitle", StudioDesignTokens.TextSize.sectionTitle)
        assertValidTypographySp("TextSize.cardTitle", StudioDesignTokens.TextSize.cardTitle)
        assertValidTypographySp("TextSize.bodyPrimary", StudioDesignTokens.TextSize.bodyPrimary)
        assertValidTypographySp("TextSize.body", StudioDesignTokens.TextSize.body)
        assertValidTypographySp("TextSize.bodySecondary", StudioDesignTokens.TextSize.bodySecondary)
        assertValidTypographySp("TextSize.bodySmall", StudioDesignTokens.TextSize.bodySmall)
        assertValidTypographySp("TextSize.label", StudioDesignTokens.TextSize.label)
        assertValidTypographySp("TextSize.micro", StudioDesignTokens.TextSize.micro)
        assertValidTypographySp("TextSize.badge", StudioDesignTokens.TextSize.badge)
        assertValidTypographySp("TextSize.caption", StudioDesignTokens.TextSize.caption)
        assertValidTypographySp("TextSize.resetCountdown", StudioDesignTokens.TextSize.resetCountdown)
    }

    @Test
    fun `verify all typography tokens eliminate under 10sp and meet minimum 11sp desktop readability threshold`() {
        val appTokens = listOf(
            "Typography.display" to AppTokens.Typography.display,
            "Typography.headline" to AppTokens.Typography.headline,
            "Typography.titleLarge" to AppTokens.Typography.titleLarge,
            "Typography.title" to AppTokens.Typography.title,
            "Typography.titleSmall" to AppTokens.Typography.titleSmall,
            "Typography.bodyLarge" to AppTokens.Typography.bodyLarge,
            "Typography.body" to AppTokens.Typography.body,
            "Typography.bodySmall" to AppTokens.Typography.bodySmall,
            "Typography.labelLarge" to AppTokens.Typography.labelLarge,
            "Typography.label" to AppTokens.Typography.label,
            "Typography.labelSmall" to AppTokens.Typography.labelSmall,
            "Typography.caption" to AppTokens.Typography.caption,
            "Typography.micro" to AppTokens.Typography.micro
        )
        for ((name, token) in appTokens) {
            assertTrue(
                token.value >= 11f,
                "[$name] $token must be at least 11.sp to guarantee readability on desktop (disallowed <= 10.sp)"
            )
        }

        val studioTokens = listOf(
            "TextSize.pageTitle" to StudioDesignTokens.TextSize.pageTitle,
            "TextSize.cardTitle" to StudioDesignTokens.TextSize.cardTitle,
            "TextSize.body" to StudioDesignTokens.TextSize.body,
            "TextSize.bodySmall" to StudioDesignTokens.TextSize.bodySmall,
            "TextSize.label" to StudioDesignTokens.TextSize.label,
            "TextSize.badge" to StudioDesignTokens.TextSize.badge,
            "TextSize.caption" to StudioDesignTokens.TextSize.caption,
            "TextSize.resetCountdown" to StudioDesignTokens.TextSize.resetCountdown
        )
        for ((name, token) in studioTokens) {
            assertTrue(
                token.value >= 11f,
                "[$name] $token must be at least 11.sp to guarantee readability on desktop (disallowed <= 10.sp)"
            )
        }

        // 验证 AntigravityTheme 中的 MD3 labelSmall 标准
        assertEquals(11.sp, AppTypography.labelSmall.fontSize, "AppTypography.labelSmall fontSize must be 11.sp")
        assertEquals(16.sp, AppTypography.labelSmall.lineHeight, "AppTypography.labelSmall lineHeight must be 16.sp")

        // 验证 UsageVisualTokens 图表令牌
        val usageTokens = listOf(
            "UsageVisualTokens.axisTime" to UsageVisualTokens.Typography.axisTime,
            "UsageVisualTokens.tooltipLabel" to UsageVisualTokens.Typography.tooltipLabel,
            "UsageVisualTokens.badgeText" to UsageVisualTokens.Typography.badgeText,
            "UsageVisualTokens.rankNumber" to UsageVisualTokens.Typography.rankNumber
        )
        for ((name, token) in usageTokens) {
            assertTrue(
                token.value >= 11f,
                "[$name] $token must be at least 11.sp to guarantee readability on desktop (disallowed <= 10.sp)"
            )
        }
    }

    @Test
    fun `verify ThemePalettes all dark schemes maintain low luminance and high contrast`() {
        for (palette in ThemePalette.entries) {
            val darkScheme = ThemePalettes.getColorScheme(palette, isDark = true)
            assertTrue(
                darkScheme.surface.luminance() < 0.20f,
                "[$palette Dark] surface luminance must be <= 0.20 to guarantee dark theme aesthetic (was ${darkScheme.surface.luminance()})"
            )
            assertTrue(
                darkScheme.background.luminance() < 0.20f,
                "[$palette Dark] background luminance must be <= 0.20 (was ${darkScheme.background.luminance()})"
            )
            assertTrue(
                darkScheme.onSurface.luminance() > 0.80f,
                "[$palette Dark] onSurface text luminance must be >= 0.80 for high accessibility contrast"
            )
            assertEquals(Color.White, darkScheme.onError, "[$palette Dark] onError must be pure white")
        }
    }

    @Test
    fun `verify ThemePalettes all light schemes maintain high surface luminance and crisp text`() {
        for (palette in ThemePalette.entries) {
            val lightScheme = ThemePalettes.getColorScheme(palette, isDark = false)
            assertTrue(
                lightScheme.surface.luminance() > 0.85f,
                "[$palette Light] surface luminance must be >= 0.85 for crisp clean light appearance (was ${lightScheme.surface.luminance()})"
            )
            assertTrue(
                lightScheme.onSurface.luminance() < 0.20f,
                "[$palette Light] onSurface text must be dark ink for maximum readability (was ${lightScheme.onSurface.luminance()})"
            )
            assertEquals(Color.White, lightScheme.onError, "[$palette Light] onError must be pure white")
        }
    }

    @Test
    fun `verify StudioTextColors provide WCAG compliant high contrast in light and dark modes`() {
        val light = AppTokens.lightTextColors
        assertTrue(light.primary.luminance() < 0.05f, "Light primary text must be deep ink Slate-900 (was ${light.primary.luminance()})")
        assertTrue(light.secondary.luminance() < 0.15f, "Light secondary text must have high contrast Slate-700 (was ${light.secondary.luminance()})")
        assertTrue(light.tertiary.luminance() < 0.25f, "Light tertiary text must maintain readability Slate-600 (was ${light.tertiary.luminance()})")

        val dark = AppTokens.darkTextColors
        assertTrue(dark.primary.luminance() > 0.90f, "Dark primary text must be crisp white Slate-50 (was ${dark.primary.luminance()})")
        assertTrue(dark.secondary.luminance() > 0.60f, "Dark secondary text must be bright light slate Slate-300 (was ${dark.secondary.luminance()})")
        assertTrue(dark.tertiary.luminance() > 0.25f, "Dark tertiary text must be clearly readable Slate-400 (was ${dark.tertiary.luminance()})")
    }
}
