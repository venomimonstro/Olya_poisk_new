-- Apply with a separate migration/admin identity, never the reader or writer.
-- S0 must verify morphology and exact versions before deployment.
CREATE TABLE oly_web (
 document_id bigint,
 site_id bigint,
 host string,
 active_hint int,
 revision_digest string,
 title text indexed stored,
 headings text indexed,
 body text indexed,
 url text stored,
 snippet text stored
) morphology='lemmatize_ru' index_exact_words='1' index_field_lengths='1' rt_mem_limit='128M';
