package com.example.sampleapp

import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Test

class NoteTextTest {
    @Test
    fun plainTextHasNoMarkup() {
        assertEquals("Two newts & a frog", NoteText.plain("<p>Two <b>newts</b> &amp; a frog</p>"))
    }

    @Test
    fun scriptsAreRemoved() {
        val safe = NoteText.safeHtml("<b>Clear</b><script>alert(1)</script>")
        assertEquals("<b>Clear</b>", safe)
    }

    @Test
    fun scriptLinksAreRemoved() {
        val safe = NoteText.safeHtml("<a href=\"javascript:alert(1)\">map</a>")
        assertFalse(safe.contains("javascript"))
    }
}
