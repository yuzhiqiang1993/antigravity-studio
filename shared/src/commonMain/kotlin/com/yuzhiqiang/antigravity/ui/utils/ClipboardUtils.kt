package com.yuzhiqiang.antigravity.ui.utils

import com.yuzhiqiang.antigravity.core.platform.DesktopPlatformService

/**
 * 将文本复制到系统剪贴板。
 * 委托至底层平台抽象契约 DesktopPlatformService，commonMain 不再直接强耦合 java.awt 类型。
 *
 * @return 是否成功写入，调用方应仅在成功时展示“已复制”反馈
 */
fun copyToClipboard(text: String): Boolean {
    return DesktopPlatformService.copyToClipboard(text)
}

/**
 * 从系统剪贴板读取纯文本内容
 */
fun readFromClipboard(): String? {
    return DesktopPlatformService.readFromClipboard()
}

/** 兼容旧函数名，并保持原有 Unit 返回类型。 */
fun copyTextToClipboard(text: String) {
    copyToClipboard(text)
}
