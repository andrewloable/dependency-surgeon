package com.example.sampleapp.core

import com.squareup.moshi.Json
import com.squareup.moshi.JsonClass

@JsonClass(generateAdapter = true)
data class Observation(
    val id: Long,
    @param:Json(name = "taken_at") val takenAt: String,
    @param:Json(name = "water_celsius") val waterCelsius: Double,
    @param:Json(name = "note_html") val noteHtml: String = "",
    @param:Json(name = "photo_url") val photoUrl: String? = null,
)
