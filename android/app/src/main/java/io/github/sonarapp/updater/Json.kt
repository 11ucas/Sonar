package io.github.sonarapp.updater

internal class JsonParseException(message: String) : Exception(message)

/** Small JSON reader/writer so the update pipeline stays dependency-free and JVM-testable. */
internal object Json {
    fun parse(text: String): Any? {
        val parser = Parser(text)
        val value = parser.parseValue()
        parser.skipWhitespace()
        if (!parser.atEnd()) throw JsonParseException("JSON 末尾存在多余内容")
        return value
    }

    fun stringify(value: Any?): String = buildString { writeValue(this, value) }

    fun quote(value: String): String = buildString {
        append('"')
        for (ch in value) {
            when (ch) {
                '"' -> append("\\\"")
                '\\' -> append("\\\\")
                '\b' -> append("\\b")
                '\u000C' -> append("\\f")
                '\n' -> append("\\n")
                '\r' -> append("\\r")
                '\t' -> append("\\t")
                else -> if (ch < ' ') {
                    append("\\u")
                    append(ch.code.toString(16).padStart(4, '0'))
                } else {
                    append(ch)
                }
            }
        }
        append('"')
    }

    private fun writeValue(out: StringBuilder, value: Any?) {
        when (value) {
            null -> out.append("null")
            is String -> out.append(quote(value))
            is Boolean -> out.append(if (value) "true" else "false")
            is Int, is Long -> out.append(value.toString())
            is Float, is Double -> out.append(value.toString())
            is Map<*, *> -> {
                out.append('{')
                var first = true
                for ((key, item) in value) {
                    if (key !is String) throw JsonParseException("JSON 对象的键必须是字符串")
                    if (!first) out.append(',')
                    first = false
                    out.append(quote(key)).append(':')
                    writeValue(out, item)
                }
                out.append('}')
            }
            is Iterable<*> -> {
                out.append('[')
                var first = true
                for (item in value) {
                    if (!first) out.append(',')
                    first = false
                    writeValue(out, item)
                }
                out.append(']')
            }
            else -> throw JsonParseException("无法序列化类型 ${value::class.simpleName}")
        }
    }

    private class Parser(private val text: String) {
        private var index = 0

        fun atEnd(): Boolean = index >= text.length

        fun skipWhitespace() {
            while (index < text.length && text[index] in " \t\r\n") index++
        }

        fun parseValue(): Any? {
            skipWhitespace()
            if (index >= text.length) throw JsonParseException("JSON 内容为空")
            return when (val ch = text[index]) {
                '{' -> parseObject()
                '[' -> parseArray()
                '"' -> parseString()
                't' -> parseLiteral("true", true)
                'f' -> parseLiteral("false", false)
                'n' -> parseLiteral("null", null)
                else -> if (ch == '-' || ch.isDigit()) parseNumber() else throw JsonParseException("意外的字符: $ch")
            }
        }

        private fun parseObject(): Map<String, Any?> {
            index++ // {
            val result = LinkedHashMap<String, Any?>()
            skipWhitespace()
            if (peek() == '}') { index++; return result }
            while (true) {
                skipWhitespace()
                if (peek() != '"') throw JsonParseException("对象的键必须是字符串")
                val key = parseString()
                skipWhitespace()
                if (peek() != ':') throw JsonParseException("对象缺少冒号")
                index++
                result[key] = parseValue()
                skipWhitespace()
                when (peek()) {
                    ',' -> index++
                    '}' -> { index++; return result }
                    else -> throw JsonParseException("对象缺少逗号或右括号")
                }
            }
        }

        private fun parseArray(): List<Any?> {
            index++ // [
            val result = ArrayList<Any?>()
            skipWhitespace()
            if (peek() == ']') { index++; return result }
            while (true) {
                result.add(parseValue())
                skipWhitespace()
                when (peek()) {
                    ',' -> index++
                    ']' -> { index++; return result }
                    else -> throw JsonParseException("数组缺少逗号或右括号")
                }
            }
        }

        private fun parseString(): String {
            if (peek() != '"') throw JsonParseException("字符串缺少左引号")
            index++
            val out = StringBuilder()
            while (index < text.length) {
                val ch = text[index++]
                when (ch) {
                    '"' -> return out.toString()
                    '\\' -> {
                        if (index >= text.length) throw JsonParseException("字符串转义不完整")
                        when (val escaped = text[index++]) {
                            '"' -> out.append('"')
                            '\\' -> out.append('\\')
                            '/' -> out.append('/')
                            'b' -> out.append('\b')
                            'f' -> out.append('\u000C')
                            'n' -> out.append('\n')
                            'r' -> out.append('\r')
                            't' -> out.append('\t')
                            'u' -> {
                                if (index + 4 > text.length) throw JsonParseException("Unicode 转义不完整")
                                val hex = text.substring(index, index + 4)
                                val code = hex.toIntOrNull(16) ?: throw JsonParseException("无效的 Unicode 转义")
                                index += 4
                                out.append(code.toChar())
                            }
                            else -> throw JsonParseException("不支持的转义字符: $escaped")
                        }
                    }
                    else -> {
                        if (ch < ' ') throw JsonParseException("字符串中存在控制字符")
                        out.append(ch)
                    }
                }
            }
            throw JsonParseException("字符串缺少右引号")
        }

        private fun parseNumber(): Any {
            val start = index
            if (text[index] == '-') index++
            while (index < text.length && (text[index].isDigit() || text[index] in ".eE+-")) index++
            val raw = text.substring(start, index)
            return if (raw.contains('.') || raw.contains('e') || raw.contains('E')) {
                raw.toDoubleOrNull() ?: throw JsonParseException("无效的数字: $raw")
            } else {
                raw.toLongOrNull() ?: throw JsonParseException("无效的数字: $raw")
            }
        }

        private fun parseLiteral(literal: String, value: Any?): Any? {
            if (!text.startsWith(literal, index)) throw JsonParseException("无效的字面量")
            index += literal.length
            return value
        }

        private fun peek(): Char = if (index < text.length) text[index] else '\u0000'
    }
}

@Suppress("UNCHECKED_CAST")
internal fun Any?.jsonObject(): Map<String, Any?> =
    this as? Map<String, Any?> ?: throw JsonParseException("JSON 不是对象")

internal fun Any?.jsonArray(): List<Any?> =
    this as? List<Any?> ?: throw JsonParseException("JSON 不是数组")

internal fun Map<String, Any?>.string(key: String): String? = this[key] as? String

internal fun Map<String, Any?>.requiredString(key: String): String =
    string(key) ?: throw JsonParseException("缺少字段 $key")

internal fun Map<String, Any?>.long(key: String): Long? = (this[key] as? Number)?.toLong()

internal fun Map<String, Any?>.bool(key: String): Boolean? = this[key] as? Boolean

internal fun Map<String, Any?>.array(key: String): List<Any?>? = this[key] as? List<*>
