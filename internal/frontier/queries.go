// Package frontier contains PostgreSQL transaction contracts for the crawl scheduler.
// Callers use a dedicated data-plane role; crawler workers never access PostgreSQL.
package frontier

// Admit must run at READ COMMITTED in one transaction. Acquire the capacity
// lock in a separate statement before AdmitSQL. All admission paths must use it.
// Only normalized URLs, trusted origin IDs and SHA-256 digests are accepted.
const AdmissionLockSQL = "SELECT singleton FROM crawl.capacity WHERE singleton FOR UPDATE"

const AdmitSQL = `
INSERT INTO crawl.jobs(origin_id,url,url_hash,priority,due_at)
SELECT o.id,$2,$3,$4,$5
FROM crawl.origins o CROSS JOIN crawl.capacity c
WHERE o.id=$1 AND o.allowed AND o.index_approved
AND (SELECT count(*) FROM crawl.jobs) < c.max_retained
AND (SELECT count(*) FROM crawl.jobs WHERE origin_id=o.id) < o.discovery_limit
AND (SELECT count(*) FROM crawl.jobs WHERE state IN ('queued','leased')) < c.max_pending-least(1000,c.max_pending/20)
AND (SELECT count(*) FROM crawl.jobs WHERE origin_id=o.id AND state IN ('queued','leased')) < c.max_per_origin
ON CONFLICT(origin_id,url_hash) DO NOTHING
RETURNING id
`

// Lease selects an origin first. The origin row lock serializes leases.
// Workers must have a network deadline shorter than the 30 second lease.
// Each lease is limited to one job per origin, including after worker loss.
const LeaseSQL = `
WITH host AS (
 SELECT o.id,o.policy_version
 FROM crawl.origins o
 WHERE o.allowed AND o.index_approved AND o.next_allowed_at<=now()
 AND (o.active_until IS NULL OR o.active_until<=now()) AND o.http_next_at<=now()
 AND EXISTS (SELECT 1 FROM crawl.http_budget b CROSS JOIN crawl.discovery_budget d WHERE b.singleton AND d.singleton AND d.budget_day<=(now() AT TIME ZONE 'UTC')::date AND (b.budget_day<(now() AT TIME ZONE 'UTC')::date OR (b.budget_day=(now() AT TIME ZONE 'UTC')::date AND b.reserved_count<b.daily_limit-greatest(0,b.discovery_reserve-CASE WHEN d.budget_day=b.budget_day THEN d.reserved ELSE 0 END))))
 AND EXISTS (SELECT 1 FROM crawl.jobs j WHERE j.origin_id=o.id AND j.state='queued' AND j.due_at<=now() AND j.attempts<5
 AND NOT EXISTS(SELECT 1 FROM corpus.documents d WHERE d.origin_id=j.origin_id AND d.url_hash=j.url_hash AND (NOT d.allowed OR d.url<>j.url)))
 ORDER BY o.next_allowed_at,o.id
 FOR UPDATE OF o SKIP LOCKED LIMIT 1
), job AS (
 SELECT j.id,j.origin_id FROM crawl.jobs j JOIN host h ON h.id=j.origin_id
 WHERE j.state='queued' AND j.due_at<=now() AND j.attempts<5
 AND NOT EXISTS(SELECT 1 FROM corpus.documents d WHERE d.origin_id=j.origin_id AND d.url_hash=j.url_hash AND (NOT d.allowed OR d.url<>j.url))
 ORDER BY CASE WHEN j.due_at<=now()-interval '24 hours' THEN 0 ELSE 1 END,
 CASE WHEN j.due_at<=now()-interval '24 hours' THEN j.due_at END,
 j.priority DESC,j.due_at,j.id
 FOR UPDATE OF j SKIP LOCKED LIMIT 1
), reserved AS (
 UPDATE crawl.origins o SET active_until=now()+interval '30 seconds',
 next_allowed_at=now()+interval '31 seconds',generation=o.generation+1
 FROM job j WHERE o.id=j.origin_id RETURNING o.id,o.policy_version
)
UPDATE crawl.jobs j SET state='leased',generation=j.generation+1,
 lease_token=$1,lease_until=now()+interval '30 seconds',
 policy_version=r.policy_version,attempts=j.attempts+1,
 robots_permitted=false,page_permitted=false
FROM job q JOIN reserved r ON r.id=q.origin_id WHERE j.id=q.id
RETURNING j.id,j.origin_id,j.url,j.generation,j.lease_until,j.policy_version,j.sitemap_depth
`

// Completion is fenced against expiry, policy changes and stale workers.
// Result persistence and completion must be in the same transaction.
// Host remains reserved until lease expiry: conservative initial profile.
const CompleteSQL = `
UPDATE crawl.jobs j SET state='done',lease_token=NULL,lease_until=NULL
FROM crawl.origins o
WHERE j.id=$1 AND j.generation=$2 AND j.lease_token=$3
AND j.state='leased' AND j.lease_until>now()
AND o.id=j.origin_id AND o.allowed AND o.index_approved AND o.policy_version=j.policy_version
RETURNING j.id
`

// Bounded recovery. Failed jobs must be retained for limited time only.
const RecoverSQL = `
WITH expired AS (
 SELECT id FROM crawl.jobs WHERE state='leased' AND lease_until<=now()
 ORDER BY lease_until,id FOR UPDATE SKIP LOCKED LIMIT 500
)
UPDATE crawl.jobs j SET state=CASE WHEN attempts>=5 THEN 'failed' ELSE 'queued' END,
 lease_token=NULL,lease_until=NULL,due_at=now()+interval '60 seconds'
FROM expired e WHERE j.id=e.id
`
