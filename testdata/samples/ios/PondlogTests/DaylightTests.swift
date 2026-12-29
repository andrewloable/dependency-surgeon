import XCTest
@testable import Pondlog

final class DaylightTests: XCTestCase {
    private func label(_ time: String, latitude: Double = 0, longitude: Double = 0) throws -> String {
        let date = try XCTUnwrap(ISO8601DateFormatter().date(from: time))
        return Daylight.label(at: date, latitude: latitude, longitude: longitude)
    }

    func testNoonAndMidnightAtTheEquator() throws {
        XCTAssertEqual(try label("2024-03-20T12:00:00Z"), "day")
        XCTAssertEqual(try label("2024-03-20T23:30:00Z"), "night")
    }

    func testPlaceThatDoesNotExist() throws {
        XCTAssertEqual(try label("2024-03-20T12:00:00Z", latitude: 100), "unknown")
    }
}
