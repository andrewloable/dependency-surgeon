import Foundation

struct Observation: Codable, Equatable {
    let id: Int
    let takenAt: Date
    let waterCelsius: Double
    let latitude: Double
    let longitude: Double
    let noteHtml: String

    enum CodingKeys: String, CodingKey {
        case id, latitude, longitude
        case takenAt = "taken_at"
        case waterCelsius = "water_celsius"
        case noteHtml = "note_html"
    }

    static func parseList(_ json: Data) throws -> [Observation] {
        let decoder = JSONDecoder()
        decoder.dateDecodingStrategy = .iso8601
        return try decoder.decode([Observation].self, from: json)
    }
}
