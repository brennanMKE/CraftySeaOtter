// Checks the guidance for FeedKit 10.10.4.
// Run: checks/packages/run-swift.sh feedkit-check
// Every claim must start with "ok". expected.txt holds a recorded run.
import FeedKit
import Foundation

var failed = false
func check(_ claim: String, _ ok: Bool, _ got: Any) {
    print("\(ok ? "ok  " : "FAIL") \(claim)\n       got \(got)")
    if !ok { failed = true }
}
func rss(_ items: String) -> String {
    "<?xml version=\"1.0\"?><rss version=\"2.0\"><channel><title>T</title><link>https://example.com/</link><description>D</description>\(items)</channel></rss>"
}
func titles(_ text: String) -> String {
    do {
        guard case let .rss(feed) = try Feed(string: text) else { return "not rss" }
        return "\((feed.channel?.items ?? []).map { $0.title ?? "nil" })"
    } catch { return "throws \(type(of: error))" }
}

let good = "<item><title>one</title><pubDate>Mon, 21 Dec 2026 10:00:00 GMT</pubDate></item>"
let clean = titles(rss(good))
check("a clean feed is read", clean == "[\"one\"]", clean)
for (name, extra) in [
    ("one unreadable date (yesterday)", "<item><title>two</title><pubDate>yesterday</pubDate></item>"),
    ("one date without a time (2026-12-21)", "<item><title>two</title><pubDate>2026-12-21</pubDate></item>"),
    ("one date with a German month name", "<item><title>two</title><pubDate>Mo, 21 Dez 2026 10:00:00 +0100</pubDate></item>"),
    ("one HTML entity such as &nbsp;", "<item><title>two&nbsp;</title></item>"),
    ("one bare &", "<item><title>Q&A</title></item>"),
    ("one number that isn't a number (<ttl>)", "<ttl>daily</ttl>"),
] {
    let result = titles(rss(good + extra))
    check("\(name) loses the whole feed", result.hasPrefix("throws"), result)
}
let space = titles("\n" + rss(good))
check("an empty line before <?xml loses the whole feed", space.hasPrefix("throws"), space)
let trimmed = titles(("\n" + rss(good)).trimmingCharacters(in: .whitespacesAndNewlines))
check("trimming the text first repairs that", trimmed == "[\"one\"]", trimmed)
let markup = titles(rss("<item><title>a <b>bold</b> word</title></item>"))
check("unescaped markup in a title is dropped with its text, without an error", markup == "[\"a  word\"]", markup)

let made = RSSFeed(channel: .init(title: "A & B", link: "https://example.com/", description: "D", items: [.init(title: "x < y")]))
let xml = try made.toXMLString(formatted: false)
check("generated RSS is escaped and reads back", titles(xml) == "[\"x < y\"]" && xml.contains("A &amp; B"), xml)

exit(failed ? 1 : 0)
