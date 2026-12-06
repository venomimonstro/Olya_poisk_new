# S4 — incremental implementation

HTTP transport with DNS pinning, per-hop gate and body/time bounds; adaptive priority and refresh policy; conservative robots status decisions. Added bounded robots rule parser (group selection, wildcard, terminal anchor, percent octets, longest match, allow tie) and streaming sitemap XML parser with size, token, depth and entry limits. Sitemap callback is staging-only: discard on parse error. No external XML entities.

Remaining: RFC 9309 conformance against reference fixtures (including unusual group and wildcard cases), cache and policy gate integration, sitemap tree/gzip traversal, bounded sampling, wire-byte limits, independent egress firewall, worker loop and PostgreSQL integration. New tests are provided, not yet executed against the repository. Production gate closed.
