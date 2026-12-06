# S2/S3 — foundation (partial)
Added deny-by-default project permission policy, initial identity/workspace schema with RLS read policies, and conservative URL normalization for S3.
The SQL is a draft migration, not an installed database. Runtime role provisioning, transaction-local context, session authentication, membership mutations and PostgreSQL integration tests remain required. Normalization is not Safe Fetch, IDNA conversion or permission to crawl; Unicode hosts must be converted to ASCII IDNA by a validated upstream component. No outbound requests are performed.
Tests are provided; execution evidence is pending unless separately recorded. Production gate remains closed.
