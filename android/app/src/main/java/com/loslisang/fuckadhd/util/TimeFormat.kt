package com.loslisang.fuckadhd.util

import kotlin.math.ceil
import kotlin.math.roundToLong

object TimeFormat {
    fun formatIntervalShort(mins: Int): String {
        if (mins <= 0) return "常驻"
        if (mins >= 1440 && mins % 1440 == 0) return "${mins / 1440}D"
        if (mins >= 1440) {
            val d = mins / 1440
            val h = (mins % 1440) / 60
            return if (h > 0) "${d}D${h}H" else "${d}D"
        }
        if (mins >= 60 && mins % 60 == 0) return "${mins / 60}H"
        if (mins >= 60) return "${mins / 60}H${mins % 60}M"
        return "${mins}M"
    }

    fun parseCustomIntervalMin(raw: String): Int? {
        val s = raw.trim().lowercase()
        if (s.isEmpty()) return null

        val (numStr, mult) = when {
            s.endsWith("分钟") -> s.removeSuffix("分钟").trim() to 1.0
            s.endsWith("min") -> s.removeSuffix("min").trim() to 1.0
            s.endsWith("分") -> s.removeSuffix("分").trim() to 1.0
            s.endsWith("m") -> s.removeSuffix("m").trim() to 1.0
            s.endsWith("小时") -> s.removeSuffix("小时").trim() to 60.0
            s.endsWith("hr") -> s.removeSuffix("hr").trim() to 60.0
            s.endsWith("时") -> s.removeSuffix("时").trim() to 60.0
            s.endsWith("h") -> s.removeSuffix("h").trim() to 60.0
            s.endsWith("day") -> s.removeSuffix("day").trim() to 1440.0
            s.endsWith("天") -> s.removeSuffix("天").trim() to 1440.0
            s.endsWith("日") -> s.removeSuffix("日").trim() to 1440.0
            s.endsWith("d") -> s.removeSuffix("d").trim() to 1440.0
            else -> s to 1.0
        }

        val parsed = numStr.toDoubleOrNull() ?: return null
        if (!parsed.isFinite() || parsed <= 0.0) return null
        val mins = (parsed * mult).roundToLong().coerceIn(1L, 525_600L)
        return mins.toInt()
    }

    data class CountdownResult(val label: String, val urgent: Boolean)

    fun formatCountdown(nextRemindAt: Long?, intervalMin: Int, nowMs: Long): CountdownResult {
        if (nextRemindAt == null) return CountdownResult("常驻", false)
        val diff = nextRemindAt - nowMs
        if (diff <= 0L) return CountdownResult("已到期", true)

        val totalSec = ceil(diff / 1000.0).toLong()
        val totalMins = totalSec / 60L
        val secs = totalSec % 60L
        val urgent = totalMins < 3L
        val timePart = when {
            totalMins < 60L -> "%02d:%02d".format(totalMins, secs)
            totalMins < 1440L -> "%dH %02dM".format(totalMins / 60L, totalMins % 60L)
            else -> {
                val d = totalMins / 1440L
                val h = (totalMins % 1440L) / 60L
                if (h > 0L) "${d}D ${h}H" else "${d}D"
            }
        }
        val label = if (intervalMin > 0) {
            "$timePart · ${formatIntervalShort(intervalMin)}"
        } else {
            timePart
        }
        return CountdownResult(label, urgent)
    }
}
