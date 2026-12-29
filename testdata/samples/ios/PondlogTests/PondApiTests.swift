import OHHTTPStubs
import OHHTTPStubsSwift
import XCTest
@testable import Pondlog

final class PondApiTests: XCTestCase {
    private let api = PondApi(base: URL(string: "https://pondlog.example.com/")!)

    override func tearDown() {
        HTTPStubs.removeAllStubs()
    }

    func testReadsObservations() async throws {
        let json = """
        [{"id": 7, "taken_at": "2024-03-20T12:00:00Z", "water_celsius": 11.5,
          "latitude": 52.0, "longitude": 5.0, "note_html": "<p>Newts</p>"}]
        """
        stub(condition: isHost("pondlog.example.com") && isPath("/observations")) { _ in
            HTTPStubsResponse(data: Data(json.utf8), statusCode: 200, headers: nil)
        }

        let observations = try await api.observations()

        XCTAssertEqual(observations.map(\.id), [7])
        XCTAssertEqual(observations[0].takenAt, Date(timeIntervalSince1970: 1_710_936_000))
        XCTAssertEqual(observations[0].noteHtml, "<p>Newts</p>")
    }

    func testReportsAnErrorOfTheServer() async {
        stub(condition: isHost("pondlog.example.com")) { _ in
            HTTPStubsResponse(data: Data(), statusCode: 503, headers: nil)
        }
        do {
            _ = try await api.observations()
            XCTFail("no error")
        } catch {
            XCTAssertEqual(error as? PondApi.HttpError, PondApi.HttpError(status: 503))
        }
    }
}
