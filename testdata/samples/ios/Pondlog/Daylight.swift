import CoreLocation
import Solar

/// Water is warmer by day, so the list says when an observation was made.
enum Daylight {
    static func label(at date: Date, latitude: Double, longitude: Double) -> String {
        let place = CLLocationCoordinate2D(latitude: latitude, longitude: longitude)
        guard let sun = Solar(for: date, coordinate: place) else { return "unknown" }
        return sun.isDaytime ? "day" : "night"
    }
}
