package com.example.sampleapp

import org.jsoup.Jsoup
import org.jsoup.safety.Safelist

/** Notes come from the server as HTML that people wrote. */
object NoteText {
    /** The text without any markup. */
    fun plain(html: String): String = Jsoup.parse(html).text()

    /** HTML that is safe to show or to share: simple formatting and links only. */
    fun safeHtml(html: String): String = Jsoup.clean(html, Safelist.basic())
}
