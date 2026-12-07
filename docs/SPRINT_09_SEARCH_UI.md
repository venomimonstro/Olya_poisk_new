# S9 — safe and maintainable search UI

Separate HTML and CSS are embedded at compile time. No runtime asset filesystem or new dependency. SSR remains without JavaScript, tracking or external assets. Display the actual number of returned documents, not a purported total from the corpus. Add examples of supported operators, improved empty-result guidance, bounded retention of malformed user input, accessible search controls, keyboard focus and fallback to hostname for an empty title.

Highlight whole positive-query words case-insensitively in the title and snippet. Does not highlight terms solely from exclusions or the site filter. Preserves source text and capitalization; at most 32 marked spans per field; no claim of morphological or phrase-aware highlighting. All text passes through html/template escaping; only the static template emits mark elements. Existing CSP, no-store, no-referrer and search/publication semantics remain unchanged. No pagination or total-hit query; current ten-result contract preserved.

Local temporary Go 1.23.2 module with search, websearch and actual in-memory publication registry: go test -race -count=1 -v ./... and go vet ./... PASS (26 top-level tests, 14 named subtests). Five new tests cover whole-word matching, bounds, escaping, rendered counts, fallback title, invalid query retention and embedded stylesheet. HTTP index mock and preexisting ranking/SSR tests included; some unchanged correction files locally formatted differently from main. Exact changed local blob IDs:
- handler.go b1ff84eaef9e7932e8fb4943215c0862b1fa9adf
- highlight.go a26de35240a19809f3bc09c36b5c9a7070a65ecc
- highlight_test.go 58fca7636fac0ca2c955c1de32dd9bb122803d32
- search.html 4d2aa7f90c8862e096beb1fedb9ddbcc3f150cae
- search.css 30b691d0792746a394c80fb4bf1af93e7a16e77c

Visual browser acceptance, live Manticore/PostgreSQL and full Go 1.26 build remain pending. Production gate CLOSED.
