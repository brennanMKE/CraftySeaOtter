// Checks the guidance for swift-markdown 0.9.0.
// Run: checks/packages/run-swift.sh swift-markdown-check
// Every claim must start with "ok". expected.txt holds a recorded run.
import Foundation
import Markdown
import SwiftSoup

var failed = false
func check(_ claim: String, _ ok: Bool, _ got: Any) {
    print("\(ok ? "ok  " : "FAIL") \(claim)\n       got \(got)")
    if !ok { failed = true }
}
func html(_ markdown: String) -> String { HTMLFormatter.format(markdown).trimmingCharacters(in: .newlines) }

let raw = html("Hi <img src=x onerror=alert(1)>")
check("raw HTML in the Markdown goes into the output", raw.contains("<img src=x onerror=alert(1)>"), raw)
let script = html("[click](javascript:alert(1))")
check("so do javascript: links", script.contains("href=\"javascript:alert(1)\""), script)
let code = html("Use `<b>` and `a && b`")
check("code isn't escaped: `<b>` starts bold text instead of being shown", code.contains("<code><b></code>"), code)
let text = html("1 &lt; 2, AT&amp;T")
check("nor is text: &lt; comes out as <", text == "<p>1 < 2, AT&T</p>", text)

/// Escapes the text that HTMLFormatter leaves as it is.
struct Escape: MarkupRewriter {
    func escape(_ text: String) -> String { Entities.escape(text) }
    mutating func visitText(_ text: Markdown.Text) -> Markup? { Markdown.Text(escape(text.string)) }
    mutating func visitInlineCode(_ code: InlineCode) -> Markup? { InlineCode(escape(code.code)) }
    mutating func visitCodeBlock(_ block: CodeBlock) -> Markup? { CodeBlock(language: block.language, escape(block.code)) }
}
func safeHTML(_ markdown: String) throws -> String {
    var escape = Escape()
    let html = HTMLFormatter.format(escape.visit(Markdown.Document(parsing: markdown))!)
    return try SwiftSoup.clean(html, "", Whitelist.relaxed(), OutputSettings().prettyPrint(pretty: false))!
}
let shown = try safeHTML("Use `<b>`, 1 &lt; 2")
check("escaping Text, InlineCode and CodeBlock in a MarkupRewriter shows them as written", shown.trimmingCharacters(in: .newlines) == "<p>Use <code>&lt;b&gt;</code>, 1 &lt; 2</p>", shown.debugDescription)
let attacks = [
    "<img src=x onerror=alert(1)>", "<script>alert(1)</script>", "[a](javascript:alert(1))", "[a](<https://example.com/\" onclick=\"alert(1)>)",
    "![a](https://example.com/a.png \"\\\" onerror=\\\"alert(1)\")", "^[a](b: '\" onclick=\"alert(1)')", "`<img src=x onerror=alert(1)>`", "&lt;script&gt;alert(1)&lt;/script&gt;",
]
let live = try attacks.filter { attack in
    let body = try SwiftSoup.parseBodyFragment(safeHTML(attack))
    return try !body.select("script, [onerror], [onclick], [href^=javascript]").isEmpty()
}
let before = try attacks.filter { attack in try !SwiftSoup.parseBodyFragment(html(attack)).select("script, [onerror], [onclick], [href^=javascript]").isEmpty() }
check("then SwiftSoup.clean on the result removes scripts, handlers and javascript: links", live.isEmpty && !before.isEmpty, "\(before.count) of \(attacks.count) samples are live without it, \(live.count) with it")

// Without HTML
let attributed = try AttributedString(markdown: "**bold** text")
let bold = attributed.runs.filter { $0.inlinePresentationIntent == .stronglyEmphasized }.map { String(attributed[$0.range].characters) }
check("Foundation's AttributedString(markdown:) reads inline Markdown for display without a package", bold == ["bold"], bold)

// Parsing
let lines = html("a\nb")
check("a line break in a paragraph is a soft break, not <br />", lines == "<p>a\nb</p>", lines.debugDescription)
let smart = Markdown.Document(parsing: "\"quoted\" -- it's").child(at: 0)!.child(at: 0) as! Markdown.Text
check("Document(parsing:) changes quotes and dashes in the text", smart.string != "\"quoted\" -- it's", smart.string)
let plain = Markdown.Document(parsing: "\"quoted\" -- it's", options: [.disableSmartOpts]).child(at: 0)!.child(at: 0) as! Markdown.Text
check(".disableSmartOpts keeps them", plain.string == "\"quoted\" -- it's", plain.string)

exit(failed ? 1 : 0)
