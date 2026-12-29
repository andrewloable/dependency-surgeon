import Foundation
import ZIPFoundation

/// The server sends the photos of a pond as one zip file.
enum PhotoArchive {
    /// Unpacks the zip file into the folder and gives the files in it, sorted by name.
    static func unpack(_ zip: Data, into folder: URL) throws -> [URL] {
        let files = FileManager.default
        let packed = files.temporaryDirectory.appendingPathComponent(UUID().uuidString + ".zip")
        try zip.write(to: packed)
        defer { try? files.removeItem(at: packed) }

        try files.createDirectory(at: folder, withIntermediateDirectories: true)
        try files.unzipItem(at: packed, to: folder)
        return try files.contentsOfDirectory(at: folder, includingPropertiesForKeys: nil)
            .sorted { $0.lastPathComponent < $1.lastPathComponent }
    }
}
