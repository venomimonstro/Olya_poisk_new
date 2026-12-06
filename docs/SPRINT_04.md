# S4 — incremental implementation

HTTP transport validates DNS answers and dials the selected IP directly, disables environment proxies and connection reuse, requires a caller-supplied admission gate per redirect, rejects HTTPS downgrade, bounds response headers, decoded body and total duration. Conditional validators are sent only on the initial URL. Added deterministic crawl priority, smoothed yield, adaptive refresh interval and conservative robots HTTP status policy.

Not a complete crawler: gate integration, independent egress firewall, RFC 9309 rule parser, sitemap, global byte/request budgets, compressed-wire byte limit, MIME policy, persistence and worker loop remain required. Transport currently disables connection reuse for safety; optimize only after tests. Tests added but not executed in this iteration. Production gate closed.
