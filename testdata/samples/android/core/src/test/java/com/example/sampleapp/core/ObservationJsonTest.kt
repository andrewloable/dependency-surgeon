package com.example.sampleapp.core

import java.io.IOException
import org.junit.Assert.assertEquals
import org.junit.Assert.assertThrows
import org.junit.Test

class ObservationJsonTest {
    @Test
    fun readsNamesAndDefaults() {
        val list = ObservationJson.parseList(
            """[{"id":7,"taken_at":"2025-05-01T08:30:00Z","water_celsius":11.5,"depth":3}]""",
        )
        assertEquals(listOf(Observation(7, "2025-05-01T08:30:00Z", 11.5)), list)
    }

    @Test
    fun writesWhatItReads() {
        val list = listOf(Observation(1, "2025-05-01T08:30:00Z", 4.0, "<i>ice</i>", "https://example.com/1.jpg"))
        assertEquals(list, ObservationJson.parseList(ObservationJson.writeList(list)))
    }

    @Test
    fun missingFieldIsAnError() {
        assertThrows(IOException::class.java) { ObservationJson.parseList("""[{"id":7}]""") }
    }
}
