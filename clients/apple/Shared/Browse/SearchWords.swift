import Foundation
import KivoCore

enum SearchWords {
    static func title(_ category: SearchCategory) -> String {
        switch category {
        case .movies: String(localized: "Movies")
        case .shows: String(localized: "Shows")
        case .episodes: String(localized: "Episodes")
        case .videos: String(localized: "Other videos")
        case .people: String(localized: "People")
        case .collections: String(localized: "Collections")
        case .books: String(localized: "Books")
        }
    }

    /// "Actor · 23 titles".
    static func detail(_ person: PersonSummary) -> String {
        let n = Int(person.workCount)
        let titles = n == 1 ? String(localized: "1 title") : String(localized: "\(n) titles")
        return "\(Words.role(person.knownRole, person.role)) · \(titles)"
    }
}
