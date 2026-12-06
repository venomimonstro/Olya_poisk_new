# S9 — initial SSR public search interface

Minimal server-rendered search form, responsive CSS, result list, no-result state and explicit 400/429/503 responses. Requires injected real Search Core; no demo listener or mock production backend. Dynamic responses are no-store, CSP is restrictive, template escapes untrusted text, no external scripts or assets. Query strings are bounded and duplicated query parameters rejected.

Two handler tests passed locally, together with four S7/S8 tests; race and vet passed for these modules in local equivalent copy. No full repository checkout, live database or Manticore test. Rendering not yet visually reviewed in browser. HTTP server wiring, trusted PostgreSQL snapshot/event pump, admission perimeter, pagination, telemetry, suggestions, caching and launch checks remain open. No public deployment.
