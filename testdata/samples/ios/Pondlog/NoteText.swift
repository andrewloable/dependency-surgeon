import SwiftSoup

/// Notes come from the server as HTML that people wrote.
enum NoteText {
    /// The text without any markup.
    static func plain(_ html: String) throws -> String {
        try SwiftSoup.parse(html).text()
    }

    /// HTML that is safe to show or to share: simple formatting and links only.
    static func safeHtml(_ html: String) throws -> String {
        try SwiftSoup.clean(html, Whitelist.basic()) ?? ""
    }
}
