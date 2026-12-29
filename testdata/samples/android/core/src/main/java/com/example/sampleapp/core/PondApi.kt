package com.example.sampleapp.core

import java.io.IOException
import java.util.concurrent.TimeUnit
import okhttp3.HttpUrl.Companion.toHttpUrl
import okhttp3.OkHttpClient
import okhttp3.Request

/** Reads from the Pondlog server. The calls block: use a background thread. */
class PondApi(baseUrl: String, private val photos: PhotoCache? = null) {
    private val base = baseUrl.toHttpUrl()
    private val client = OkHttpClient.Builder()
        .callTimeout(20, TimeUnit.SECONDS)
        .build()

    @Throws(IOException::class)
    fun observations(): List<Observation> {
        val url = base.newBuilder().addPathSegment("observations").build()
        return ObservationJson.parseList(get(Request(url)).decodeToString())
    }

    @Throws(IOException::class)
    fun photo(url: String): ByteArray {
        photos?.get(url)?.let { return it }
        val bytes = get(Request(url.toHttpUrl()))
        photos?.put(url, bytes)
        return bytes
    }

    private fun get(request: Request): ByteArray =
        client.newCall(request).execute().use { response ->
            if (!response.isSuccessful) throw IOException("HTTP ${response.code}")
            response.body.bytes()
        }
}
