package com.example.sampleapp.core

import com.squareup.moshi.JsonDataException
import com.squareup.moshi.Moshi
import com.squareup.moshi.Types
import java.io.IOException

object ObservationJson {
    private val listAdapter = Moshi.Builder().build()
        .adapter<List<Observation>>(Types.newParameterizedType(List::class.java, Observation::class.java))

    @Throws(IOException::class)
    fun parseList(json: String): List<Observation> = try {
        listAdapter.fromJson(json) ?: emptyList()
    } catch (e: JsonDataException) {
        throw IOException("The answer has an unexpected form", e)
    }

    fun writeList(observations: List<Observation>): String = listAdapter.toJson(observations)
}
