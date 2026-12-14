package com.loslisang.fuckadhd

import com.loslisang.fuckadhd.util.TimeFormat
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test

class TimeFormatTest {
    @Test
    fun parseCustomIntervals() {
        assertEquals(15, TimeFormat.parseCustomIntervalMin("15m"))
        assertEquals(60, TimeFormat.parseCustomIntervalMin("1H"))
        assertEquals(360, TimeFormat.parseCustomIntervalMin("6h"))
        assertEquals(1440, TimeFormat.parseCustomIntervalMin("1D"))
        assertEquals(4320, TimeFormat.parseCustomIntervalMin("3d"))
        assertEquals(90, TimeFormat.parseCustomIntervalMin("1.5h"))
        assertEquals(2880, TimeFormat.parseCustomIntervalMin("2天"))
        assertEquals(30, TimeFormat.parseCustomIntervalMin("30"))
        assertNull(TimeFormat.parseCustomIntervalMin(""))
        assertNull(TimeFormat.parseCustomIntervalMin("abc"))
    }

    @Test
    fun formatShortIntervals() {
        assertEquals("常驻", TimeFormat.formatIntervalShort(0))
        assertEquals("15M", TimeFormat.formatIntervalShort(15))
        assertEquals("1H", TimeFormat.formatIntervalShort(60))
        assertEquals("6H", TimeFormat.formatIntervalShort(360))
        assertEquals("1D", TimeFormat.formatIntervalShort(1440))
        assertEquals("3D", TimeFormat.formatIntervalShort(4320))
        assertEquals("1H30M", TimeFormat.formatIntervalShort(90))
        assertEquals("1D12H", TimeFormat.formatIntervalShort(2160))
    }

    @Test
    fun formatCountdownDisplay() {
        val now = 1_000_000L
        val due = TimeFormat.formatCountdown(now - 1000L, 60, now)
        assertEquals("已到期", due.label)
        assertTrue(due.urgent)

        val longDay = TimeFormat.formatCountdown(now + 2L * 86_400_000L, 4320, now)
        assertEquals("2D · 3D", longDay.label)
        assertFalse(longDay.urgent)
    }
}
