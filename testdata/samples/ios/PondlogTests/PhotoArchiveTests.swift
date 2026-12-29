import XCTest
import ZIPFoundation
@testable import Pondlog

final class PhotoArchiveTests: XCTestCase {
    private let files = FileManager.default
    private var folder: URL!

    override func setUpWithError() throws {
        folder = files.temporaryDirectory.appendingPathComponent(UUID().uuidString)
        try files.createDirectory(at: folder, withIntermediateDirectories: true)
    }

    override func tearDownWithError() throws {
        try files.removeItem(at: folder)
    }

    func testUnpacksAllFiles() throws {
        let photos = folder.appendingPathComponent("photos")
        try files.createDirectory(at: photos, withIntermediateDirectories: true)
        try Data("frog".utf8).write(to: photos.appendingPathComponent("a.txt"))
        try Data("newt".utf8).write(to: photos.appendingPathComponent("b.txt"))
        let zip = folder.appendingPathComponent("photos.zip")
        try files.zipItem(at: photos, to: zip, shouldKeepParent: false)

        let unpacked = try PhotoArchive.unpack(Data(contentsOf: zip), into: folder.appendingPathComponent("out"))

        XCTAssertEqual(unpacked.map(\.lastPathComponent), ["a.txt", "b.txt"])
        XCTAssertEqual(try String(contentsOf: unpacked[1], encoding: .utf8), "newt")
    }

    func testRefusesWhatIsNotAZipFile() {
        XCTAssertThrowsError(try PhotoArchive.unpack(Data("no zip".utf8), into: folder))
    }
}
