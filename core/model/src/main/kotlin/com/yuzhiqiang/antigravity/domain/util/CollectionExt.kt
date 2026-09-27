package com.yuzhiqiang.antigravity.domain.util

/**
 * 集合元素状态翻转扩展函数：若集合中包含该元素则移除，否则加入。
 */
fun <T> Set<T>.toggle(value: T): Set<T> = if (value in this) this - value else this + value
