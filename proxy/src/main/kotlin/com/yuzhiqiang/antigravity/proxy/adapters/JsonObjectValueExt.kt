package com.yuzhiqiang.antigravity.proxy.adapters

import kotlinx.serialization.json.JsonObject
import kotlinx.serialization.json.contentOrNull
import kotlinx.serialization.json.intOrNull
import kotlinx.serialization.json.jsonPrimitive

internal fun JsonObject.objectValue(vararg keys: String): JsonObject? =
    keys.firstNotNullOfOrNull { this[it] as? JsonObject }

internal fun JsonObject.stringValue(vararg keys: String): String? =
    keys.firstNotNullOfOrNull { this[it]?.jsonPrimitive?.contentOrNull }

internal fun JsonObject.intValue(vararg keys: String): Int? =
    keys.firstNotNullOfOrNull { this[it]?.jsonPrimitive?.intOrNull }
