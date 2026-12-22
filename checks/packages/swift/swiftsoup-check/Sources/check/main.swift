// Checks the guidance for SwiftSoup 2.15.1.
// Run: checks/packages/run-swift.sh swiftsoup-check
// Every claim must start with "ok". expected.txt holds a recorded run.
import Foundation
import SwiftSoup

var failed = false
func check(_ claim: String, _ ok: Bool, _ got: Any) {
    print("\(ok ? "ok  " : "FAIL") \(claim)\n       got \(got)")
    if !ok { failed = true }
}
func message(_ body: () throws -> Any) -> String { do { return "no error: \(try body())" } catch { return "throws \(error)" } }

// Untrusted text
let comment = "Hi &lt;img src=x onerror=alert(1)&gt;"
let text = try SwiftSoup.parseBodyFragment(comment).text()
check("text() decodes entities, so harmless text becomes a live tag when put into HTML", text == "Hi <img src=x onerror=alert(1)>", text)
let escaped = Entities.escape(text)
check("Entities.escape makes it safe to insert again", !escaped.contains("<img"), escaped)
let cleanedText = try SwiftSoup.clean(comment, Whitelist.none())!
check("clean with Whitelist.none() gives text that is still escaped", !cleanedText.contains("<img"), cleanedText)

// Links
let links = "<a href=\"/about\">About</a><a href=\"https://example.com/\">Home</a><a href=\"javascript:alert(1)\">Bad</a>"
let raw = OutputSettings().prettyPrint(pretty: false)
let noBase = try SwiftSoup.clean(links, "", Whitelist.basic(), raw)!
check("clean without a base URL drops the href of relative links", noBase == "<a rel=\"nofollow\">About</a><a href=\"https://example.com/\" rel=\"nofollow\">Home</a><a rel=\"nofollow\">Bad</a>", noBase)
let withBase = try SwiftSoup.clean(links, "https://example.com/", Whitelist.basic(), raw)!
check("with a base URL they are kept as absolute links, and javascript: is still dropped", withBase.contains("href=\"https://example.com/about\"") && !withBase.contains("javascript"), withBase)
let link = try SwiftSoup.parse("<a href=\"/a\">x</a>").select("a").first()!
let absolute = try link.absUrl("href")
check("absUrl gives an empty string, not an error, when parse got no base URL", absolute == "", absolute.debugDescription)

// White space
let lines = try SwiftSoup.parseBodyFragment("one<br>two<p>three</p>").text()
check("text() turns <br> and paragraph ends into a space: the lines are lost", !lines.contains("\n"), lines.debugDescription)
let pretty = try SwiftSoup.clean("<p>a</p><p>b</p>", Whitelist.basic())!
check("clean adds line breaks and indents unless prettyPrint is false", pretty.contains("\n"), pretty.debugDescription)

// Selectors
let table = "<table><tr><td>1</td></tr></table>"
let direct = try SwiftSoup.parse(table).select("table > tr").size(), any = try SwiftSoup.parse(table).select("table tr").size()
check("the HTML parser inserts <tbody>, so table > tr finds nothing", direct == 0 && any == 1, "table > tr: \(direct), table tr: \(any)")
let xhtml = "<?xml version=\"1.0\"?><html><body>\(table)<br><p>after</p></body></html>"
let auto = try SwiftSoup.parse(xhtml), html = try SwiftSoup.parse(xhtml, "", Parser.htmlParser())
let autoTable = try auto.select("tbody").size(), htmlTable = try html.select("tbody").size()
check("parse switches to the XML parser when the page starts with <?xml", autoTable == 0 && htmlTable == 1, "tbody: \(autoTable), with htmlParser(): \(htmlTable)")
let nested = try auto.select("br > p").size()
check("there an unclosed <br> swallows what follows", nested == 1, "br > p: \(nested)")
let missing = try SwiftSoup.parse("<a>x</a>").select("a").first()!.attr("href")
check("attr gives an empty string for a missing attribute", missing == "", missing.debugDescription)

// Depth
let deep = message { try SwiftSoup.parse(String(repeating: "<div>", count: 600)).select("div").size() }
check("more than 512 nested elements throw", deep.hasPrefix("throws"), deep)

// Broken feeds
let feed = "<rss><channel><item><title>Q&A&nbsp;1</title><pubDate>yesterday</pubDate></item><item><title>two</title></item></channel></rss>"
let items = try SwiftSoup.parseXML(feed).select("item > title").array().map { try $0.text() }
check("parseXML reads XML that XMLParser refuses, such as &nbsp; or a bare &", items == ["Q&A\u{a0}1", "two"] || items == ["Q&A 1", "two"], items)

exit(failed ? 1 : 0)
