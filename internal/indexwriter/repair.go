package indexwriter

import (
 "context"
 "database/sql"
 "errors"
)

// RepairMissing restores missing outbox rows for eligible latest revisions,
// including already indexed but not yet published revisions. It never resets
// exhausted attempts or changes an authoritative publication pointer.
func(p Postgres) RepairMissing(ctx context.Context)(int64,error){
 if p.DB==nil{return 0,errors.New("index repair unavailable")}
 res,e:=p.DB.ExecContext(ctx,`
 WITH candidates AS (
 SELECT r.id FROM corpus.documents d
 JOIN crawl.origins o ON o.id=d.origin_id
 JOIN corpus.revisions r ON r.document_id=d.id AND r.id=d.latest_revision_id
 WHERE d.allowed AND NOT d.crawl_hidden AND o.allowed AND o.index_approved
 AND d.policy_version=r.policy_version AND o.policy_version=r.origin_policy_version
 AND d.latest_revision_id IS DISTINCT FROM d.published_revision_id
 AND NOT EXISTS(SELECT 1 FROM corpus.index_outbox q WHERE q.revision_id=r.id)
 ORDER BY d.id LIMIT 100
 )
 INSERT INTO corpus.index_outbox(revision_id) SELECT id FROM candidates
 ON CONFLICT(revision_id) DO NOTHING`)
 if e!=nil{return 0,e};return res.RowsAffected()
}

// ReplayPage explicitly requeues currently eligible published/latest
// revisions after an index loss, or retries exhausted outbox entries.
// Operator must stop the writer while selecting replay pages. The writer
// revalidates policy at claim and finish, so replay cannot grant visibility.
func(p Postgres) ReplayPage(ctx context.Context,after int64,limit int)(int64,int64,error){
 if p.DB==nil||after<0||limit<1||limit>500{return 0,0,errors.New("invalid replay request")}
 var last,count int64
 e:=p.DB.QueryRowContext(ctx,`
 WITH candidates AS MATERIALIZED (
 SELECT d.id AS document_id,r.id AS revision_id FROM corpus.documents d
 JOIN crawl.origins o ON o.id=d.origin_id
 JOIN corpus.revisions r ON r.id=d.latest_revision_id AND r.document_id=d.id
 WHERE d.id>$1 AND d.allowed AND NOT d.crawl_hidden AND o.allowed AND o.index_approved
 AND r.policy_version=d.policy_version AND r.origin_policy_version=o.policy_version
 ORDER BY d.id LIMIT $2
 ), queued AS (
 INSERT INTO corpus.index_outbox(revision_id)
 SELECT revision_id FROM candidates
 ON CONFLICT(revision_id) DO UPDATE SET attempts=0,due_at=clock_timestamp(),
 lease_token=NULL,lease_until=NULL
 WHERE corpus.index_outbox.lease_until IS NULL OR corpus.index_outbox.lease_until<=clock_timestamp()
 RETURNING revision_id
 )
 SELECT coalesce((SELECT max(document_id) FROM candidates),$1),(SELECT count(*) FROM queued)`,after,limit).Scan(&last,&count)
 return last,count,e
}

// RecoverExhausted performs one bounded cooldown recovery. Never resets
// a live lease or a currently ineligible revision. Stale exhausted rows
// are retired separately so they cannot permanently pin corpus GC.
func(p Postgres) RecoverExhausted(ctx context.Context)(int64,error){
 if p.DB==nil{return 0,errors.New("index recovery unavailable")}
 res,e:=p.DB.ExecContext(ctx,`
 WITH ready AS (
 SELECT q.revision_id FROM corpus.index_outbox q
 JOIN corpus.revisions r ON r.id=q.revision_id JOIN corpus.documents d ON d.id=r.document_id
 JOIN crawl.origins o ON o.id=d.origin_id
 WHERE q.attempts=10 AND q.due_at<=clock_timestamp()-interval '1 day'
 AND (q.lease_until IS NULL OR q.lease_until<=clock_timestamp())
 AND d.allowed AND NOT d.crawl_hidden AND o.allowed AND o.index_approved
 AND d.latest_revision_id=r.id AND d.policy_version=r.policy_version AND o.policy_version=r.origin_policy_version
 ORDER BY q.due_at,q.revision_id LIMIT 20 FOR UPDATE OF q SKIP LOCKED
 )
 UPDATE corpus.index_outbox q SET attempts=0,due_at=clock_timestamp(),lease_token=NULL,lease_until=NULL
 FROM ready WHERE q.revision_id=ready.revision_id`)
 if e!=nil{return 0,e};return res.RowsAffected()
}
func(p Postgres) RetireExhausted(ctx context.Context)(int64,error){
 if p.DB==nil{return 0,errors.New("index retirement unavailable")}
 res,e:=p.DB.ExecContext(ctx,`
 WITH stale AS (
 SELECT q.revision_id FROM corpus.index_outbox q JOIN corpus.revisions r ON r.id=q.revision_id
 JOIN corpus.documents d ON d.id=r.document_id JOIN crawl.origins o ON o.id=d.origin_id
 WHERE q.attempts=10 AND (q.lease_until IS NULL OR q.lease_until<=clock_timestamp())
 AND (r.policy_version<>d.policy_version OR r.origin_policy_version<>o.policy_version OR
 (d.latest_revision_id>r.id AND d.published_revision_id IS DISTINCT FROM r.id))
 ORDER BY q.revision_id LIMIT 20 FOR UPDATE OF q SKIP LOCKED
 )
 DELETE FROM corpus.index_outbox q USING stale s WHERE q.revision_id=s.revision_id`)
 if e!=nil{return 0,e};return res.RowsAffected()
}
