-- Apply with a separate migration/admin identity, never the reader or writer.
-- S0 must verify morphology and exact versions before deployment.
CREATE TABLE IF NOT EXISTS oly_web (
 document_id bigint,
 site_id bigint,
 host string,
 active_hint int,
 revision_digest string,
 title text stored indexed,
 headings text indexed,
 body text indexed,
 url text stored,
 snippet text stored
) morphology='stem_enru' index_exact_words='1' index_field_lengths='1' rt_mem_limit='128M';
