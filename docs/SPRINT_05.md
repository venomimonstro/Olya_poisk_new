# S5 — initial document processing

Bounded sitemap bottom-k sampling by URL structure, normalized same-origin admission candidates, deterministic text preparation, distinct content/revision hashes, UTF-8 snippet boundary and SimHash near-duplicate candidate detection with an entity guard.

No HTML extraction yet. Use a maintained HTML tokenizer selected and pinned with the supported production Go toolchain; do not improvise a DOM parser from regex. Content persistence, production Zstandard codec, classification and link graph remain open. SimHash is a candidate signal, not a deletion decision. Tests added; execution not yet verified.
