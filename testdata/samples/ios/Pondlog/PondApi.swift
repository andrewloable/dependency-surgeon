import Foundation

struct PondApi {
    struct HttpError: Error, Equatable {
        let status: Int
    }

    let base: URL
    var session = URLSession.shared

    func observations() async throws -> [Observation] {
        try Observation.parseList(await get("observations"))
    }

    /// Gets all photos as one zip file and puts them into the folder.
    func downloadPhotos(to folder: URL) async throws -> [URL] {
        try PhotoArchive.unpack(await get("photos.zip"), into: folder)
    }

    private func get(_ path: String) async throws -> Data {
        var request = URLRequest(url: base.appendingPathComponent(path))
        request.timeoutInterval = 20
        let (data, response) = try await session.data(for: request)
        let status = (response as? HTTPURLResponse)?.statusCode ?? 0
        guard (200..<300).contains(status) else { throw HttpError(status: status) }
        return data
    }
}
