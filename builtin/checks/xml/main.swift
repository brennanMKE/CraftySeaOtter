// Checks the guidance for XMLParser and XMLDocument.
// Run: swift builtin/checks/xml/main.swift
// Every line must start with "ok". expected.txt holds a recorded run.
import Foundation

var failed = false
func check(_ claim: String, _ ok: Bool, _ got: Any) {
    print("\(ok ? "ok  " : "FAIL") \(claim)\n       got \(got)")
    if !ok { failed = true }
}

final class Collector: NSObject, XMLParserDelegate {
    var text = "", pieces = 0
    func parser(_ parser: XMLParser, foundCharacters string: String) { text += string; pieces += 1 }
}
func parse(_ xml: String) -> (ok: Bool, text: String, pieces: Int) {
    let parser = XMLParser(data: Data(xml.utf8)), c = Collector()
    parser.delegate = c
    return (parser.parse(), c.text, c.pieces)
}

// 1. Named entities.
let undeclared = parse("<a>5&nbsp;km</a>")
check("&nbsp; without a declaration stops the parser", !undeclared.ok && undeclared.text == "5", undeclared)
let doctype = parse("<!DOCTYPE html PUBLIC \"-//W3C//DTD XHTML 1.0 Strict//EN\" \"x.dtd\"><a>5&nbsp;km</a>")
check("with an external DOCTYPE it is dropped without an error", doctype.ok && doctype.text == "5km", doctype)
let declared = parse("<!DOCTYPE a [<!ENTITY co \"Acme\">]><a>[&co;]</a>")
check("an entity declared in the document is dropped as well", declared.ok && declared.text == "[]", declared)
let fixed = parse("<a>5&nbsp;km</a>".replacingOccurrences(of: "&nbsp;", with: "&#160;"))
check("replaced by a numeric reference before parsing, it is kept", fixed.ok && fixed.text == "5\u{a0}km", fixed)

// 2. Text in pieces.
let split = parse("<a>Tom &amp; Ann</a>")
check("foundCharacters is called several times for one text", split.pieces > 1 && split.text == "Tom & Ann", split)

// 3. White space before the declaration.
let blank = parse("\n<?xml version=\"1.0\"?><a/>")
check("a blank line before the XML declaration is an error", !blank.ok, blank)

// 4. External entities.
let secret = FileManager.default.temporaryDirectory.appending(path: "otto-check-\(UUID().uuidString)")
try Data("SECRET".utf8).write(to: secret)
let attack = "<!DOCTYPE a [<!ENTITY e SYSTEM \"\(secret.absoluteString)\">]><a>[&e;]</a>"
let parserText = parse(attack).text
check("XMLParser does not read a local file named by an entity", !parserText.contains("SECRET"), parserText)
let open = try XMLDocument(data: Data(attack.utf8)).rootElement()!.stringValue!
check("XMLDocument does, by default", open == "[SECRET]", open)
let never = try XMLDocument(data: Data(attack.utf8), options: .nodeLoadExternalEntitiesNever).rootElement()!.stringValue!
check("with .nodeLoadExternalEntitiesNever it does not", never == "[]", never)
let internalEntity = try XMLDocument(xmlString: "<!DOCTYPE a [<!ENTITY co \"Acme\">]><a>[&co;]</a>", options: .nodeLoadExternalEntitiesNever).rootElement()!.stringValue!
check("and it still expands entities declared in the document", internalEntity == "[Acme]", internalEntity)
try FileManager.default.removeItem(at: secret)

print("macOS \(ProcessInfo.processInfo.operatingSystemVersionString)")
exit(failed ? 1 : 0)
