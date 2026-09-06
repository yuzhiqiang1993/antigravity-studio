package com.yuzhiqiang.antigravity.i18n

import com.yuzhiqiang.antigravity.i18n.sections.ActivityStrings
import com.yuzhiqiang.antigravity.i18n.sections.AdvancedStrings
import com.yuzhiqiang.antigravity.i18n.sections.CoreStrings
import com.yuzhiqiang.antigravity.i18n.sections.DoctorStrings
import com.yuzhiqiang.antigravity.i18n.sections.ModelsStrings
import com.yuzhiqiang.antigravity.i18n.sections.ProviderStrings
import com.yuzhiqiang.antigravity.i18n.sections.SettingsStrings

interface Strings :
    CoreStrings,
    ModelsStrings,
    ProviderStrings,
    ActivityStrings,
    SettingsStrings,
    DoctorStrings,
    AdvancedStrings,
    com.yuzhiqiang.antigravity.i18n.sections.SessionStrings,
    com.yuzhiqiang.antigravity.i18n.sections.UsageStrings
