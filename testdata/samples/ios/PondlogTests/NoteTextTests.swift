import XCTest
@testable import Pondlog

final class NoteTextTests: XCTestCase {
    func testPlainTextHasNoMarkup() throws {
        XCTAssertEqual(try NoteText.plain("<p>Two <b>newts</b> &amp; a frog</p>"), "Two newts & a frog")
    }

    func testSafeHtmlHasNoScript() throws {
        XCTAssertEqual(try NoteText.safeHtml("<b>Newt</b><script>alert(1)</script>"), "<b>Newt</b>")
    }

    func testSafeHtmlHasNoJavaScriptLink() throws {
        let html = try NoteText.safeHtml("<a href=\"javascript:alert(1)\" onclick=\"x()\">pond</a>")
        XCTAssertFalse(html.contains("javascript"))
        XCTAssertFalse(html.contains("onclick"))
        XCTAssertTrue(html.contains("pond"))
    }
}
