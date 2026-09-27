package com.yuzhiqiang.antigravity.domain.util

/**
 * 确保数值非负，否则返回 null。
 */
fun Long?.nonNegativeOrNull(): Long? = this?.takeIf { it >= 0L }

/**
 * 确保数值非负，否则返回 null。
 */
fun Int?.nonNegativeOrNull(): Int? = this?.takeIf { it >= 0 }
