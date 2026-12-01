import KivoCore

extension BookSeriesRef {
    /// A book page's eyebrow: "The First Law · Book 2", or the name alone without a position.
    var eyebrow: String {
        position.map { String(localized: "\(name) · Book \($0)") } ?? name
    }
}

extension BookSeries {
    /// "Book 2" over a book's title on this page: "" where another book has
    /// a position and this one hasn't, so the cards line up, and nil when
    /// no book has one.
    func overline(of book: WorkSummary) -> String? {
        guard BookSeriesLayout.shared.hasPositions(series: self) else { return nil }
        return book.book.flatMap { BookSeriesLayout.shared.positionIn(book: $0, seriesId: id) }.map { String(localized: "Book \($0)") } ?? ""
    }
}
