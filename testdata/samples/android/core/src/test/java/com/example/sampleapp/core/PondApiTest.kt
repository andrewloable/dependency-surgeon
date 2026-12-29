package com.example.sampleapp.core

import java.io.IOException
import mockwebserver3.MockResponse
import mockwebserver3.MockWebServer
import okio.Buffer
import org.junit.After
import org.junit.Assert.assertArrayEquals
import org.junit.Assert.assertEquals
import org.junit.Assert.assertThrows
import org.junit.Before
import org.junit.Rule
import org.junit.Test
import org.junit.rules.TemporaryFolder

class PondApiTest {
    @get:Rule
    val folder = TemporaryFolder()
    private val server = MockWebServer()

    @Before
    fun start() = server.start()

    @After
    fun stop() = server.close()

    @Test
    fun loadsObservations() {
        server.enqueue(MockResponse(body = """[{"id":1,"taken_at":"2025-05-01T08:30:00Z","water_celsius":9.5}]"""))
        assertEquals(9.5, PondApi(server.url("/v1").toString()).observations().single().waterCelsius, 0.0)
        assertEquals("/v1/observations", server.takeRequest().url.encodedPath)
    }

    @Test
    fun serverErrorIsAnException() {
        server.enqueue(MockResponse(code = 503))
        assertThrows(IOException::class.java) { PondApi(server.url("/").toString()).observations() }
    }

    @Test
    fun photoComesFromTheCacheTheSecondTime() {
        val photo = byteArrayOf(1, 2, 3)
        server.enqueue(MockResponse.Builder().body(Buffer().write(photo)).build())
        PhotoCache(folder.newFolder(), 1_000).use { cache ->
            val api = PondApi(server.url("/").toString(), cache)
            val url = server.url("/1.jpg").toString()
            assertArrayEquals(photo, api.photo(url))
            assertArrayEquals(photo, api.photo(url))
        }
        assertEquals(1, server.requestCount)
    }
}
