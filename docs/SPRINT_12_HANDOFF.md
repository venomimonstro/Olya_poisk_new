# S12 — AIONET Metrics: implementation handoff

## Implemented source scope
- Verified-property counter creation, default home key, registration of up to 32 explicit pageview/goal keys.
- Owner-only reversible counter and individual key activation. Disabling prevents subsequent collection through the existing transactional checks; it preserves historical counts, event IDs and quotas.
- Separate collector and retention processes/roles. Explicit browser API, no cookies or browser storage, no collection of URL/referrer/IP in analytics tables. Collection is not a unique-user or verified-human metric.
- Daily aggregate report and per-key totals including disabled keys and zero counts; owner/SEO/analyst scoped 7/30/90 days.
- Workspace installation snippet uses independently configured collector origin. No automatic tracking; site owner invokes methods after consent as applicable.
- Nginx dedicated collector locations and bounded per-IP request rate, isolated loopback listener; no access log or forwarded Cookie/Authorization. Nginx error logs and external network systems still require operator privacy review.

## Installation
1. Apply core migrations through 0053, provision metrics and workspace roles. Use existing systemd units and separate private DSN files. Configure the workspace's metrics_origin to the actual dedicated HTTPS host, e.g. https://metrics.aionet.ru if provisioned; not assumed live.
2. Install deploy/nginx/aionet-metrics-zone.conf in http context and aionet-metrics-locations.conf inside that host's reviewed TLS server. Copy private-proxy.inc to its documented path. Collector listens on 127.0.0.1:8082. Check real client-address behavior behind any trusted reverse proxy. Configure TLS and validate nginx before reload.
3. In Webmaster verify a property, open Reports, create counter, register keys, copy installation code, invoke OLYMetrics.pageview("home") or OLYMetrics.goal("lead") after the script loads and any required consent. No automatic tracking, no cross-site identity.
4. Disable/re-enable keys or the counter through report page. Historical rows remain subject to existing retention, not deleted on disable. New key registration does not reactivate an old disabled key.
5. Acceptance later on isolated target server: SQL role isolation, collector/owner concurrency and revoke races, CSP/CORS, real TLS, rate limiting, retention, duplicate-event and quota tests. This is implementation handoff, not VERIFIED or public production authorization.

Current design: one counter/property, 32 registered keys including disabled, 5000 events/counter/day, 50000 global/day default cap; no unique visitors or attribution. No claim to full Yandex Metrica feature parity. No new paid service.
