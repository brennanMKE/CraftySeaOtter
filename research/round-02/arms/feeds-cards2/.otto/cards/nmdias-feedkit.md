# FeedKit (nmdias/feedkit)
Reads RSS, RDF, Atom and JSON feeds. MIT. Release 10.10.4 (2026-12-03), commit 02a67fe6cba6aade0d430bb4d9956ed9104988ec. 1361 stars, active. Keywords: parsing, feeds.
Install: .package(url: "https://github.com/nmdias/FeedKit.git", exact: "10.10.4")
Use when: reading feeds of any of these types. `try Feed(data: data)` detects the type and returns .rss, .rdf, .atom or .json.
Guidance: read the README for the models.
Pitfalls (verified on 10.10.4): one unreadable date, such as `<pubDate>yesterday</pubDate>`, or one undeclared entity, such as `&nbsp;`, makes the whole feed throw, so no items are returned. There is no lenient mode.
Avoid when: you must accept feeds you do not control and cannot lose a whole feed to one bad item.
