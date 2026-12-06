BEGIN;
CREATE INDEX documents_pending_publication ON corpus.documents(id)
 WHERE allowed AND NOT crawl_hidden AND latest_revision_id IS DISTINCT FROM published_revision_id;
COMMIT;
