-- Run ONLY on a fresh isolated staging DB as the trusted provisioner.
-- Execute with psql -X -v ON_ERROR_STOP=1 -f ... ; no provider calls.
BEGIN;
DO $$ BEGIN
 IF NOT EXISTS(SELECT 1 FROM ai.budget WHERE singleton AND NOT enabled AND NOT paused AND spent=0 AND reserved=0 AND inflight=0)
 OR EXISTS(SELECT 1 FROM ai.requests) THEN RAISE EXCEPTION 'isolated empty disabled AI fixture required'; END IF;
 IF has_table_privilege('oly_ai_runtime','ai.budget','SELECT,UPDATE,INSERT,DELETE,TRUNCATE')
 OR has_any_column_privilege('oly_ai_runtime','ai.budget','SELECT,UPDATE,INSERT')
 OR has_table_privilege('oly_ai_runtime','ai.requests','SELECT,UPDATE,INSERT,DELETE,TRUNCATE')
 OR has_any_column_privilege('oly_ai_runtime','ai.requests','SELECT,UPDATE,INSERT')
 OR pg_has_role('oly_ai_runtime','oly_ai_gate','MEMBER')
 OR has_function_privilege('oly_ai_runtime','ai.configure(boolean,bigint,bigint)','EXECUTE')
 OR has_function_privilege('oly_ai_runtime','ai.reconcile(text,bigint,text)','EXECUTE')
 THEN RAISE EXCEPTION 'AI runtime privilege boundary invalid'; END IF;
END $$;
SELECT ai.configure(true,1000,400);
SET LOCAL ROLE oly_ai_runtime;
DO $$ BEGIN
 IF ai.reserve_request(repeat('a',32))<>400 OR ai.reserve_request(repeat('b',32))<>400 OR ai.reserve_request(repeat('c',32))<>0 THEN RAISE EXCEPTION 'reservation cap failed'; END IF;
 PERFORM ai.finish_request(repeat('a',32),400,300);
 PERFORM ai.finish_request(repeat('a',32),400,300);
 IF ai.reserve_request(repeat('c',32))<>0 THEN RAISE EXCEPTION 'monthly cap failed'; END IF;
 PERFORM ai.finish_request(repeat('b',32),400,NULL::bigint);
 IF ai.reserve_request(repeat('d',32))<>0 THEN RAISE EXCEPTION 'unknown charge did not pause budget'; END IF;
END $$;
RESET ROLE;
DO $$ BEGIN
 IF NOT EXISTS(SELECT 1 FROM ai.budget WHERE singleton AND spent=300 AND reserved=400 AND inflight=0 AND paused)
 OR (SELECT count(*) FROM ai.requests)<>2 THEN RAISE EXCEPTION 'ledger invariant failed'; END IF;
END $$;
ROLLBACK;

-- Independent scenario with a small uncertain reservation; still rollback.
BEGIN;
SELECT ai.configure(true,1000000,10000);
SET LOCAL ROLE oly_ai_runtime;
DO $probe$
BEGIN
 IF ai.reserve_request(repeat('1',32))<>10000 THEN RAISE EXCEPTION 'initial reserve'; END IF;
 PERFORM ai.finish_request(repeat('1',32),10000,NULL::bigint);
 IF ai.reserve_request(repeat('2',32))<>10000 THEN RAISE EXCEPTION 'single unknown stopped service'; END IF;
 PERFORM ai.finish_request(repeat('2',32),10000,1000);
 -- Late known charge settles the quarantined request without decrementing inflight twice.
 PERFORM ai.finish_request(repeat('1',32),10000,2000);
 PERFORM ai.finish_request(repeat('1',32),10000,2000);
 IF ai.reserve_request(repeat('3',32))<>10000 THEN RAISE EXCEPTION 'late settlement'; END IF;
 PERFORM ai.finish_request(repeat('3',32),10000,NULL::bigint);
 IF ai.reserve_request(repeat('4',32))<>10000 THEN RAISE EXCEPTION 'second reservation'; END IF;
 PERFORM ai.finish_request(repeat('4',32),10000,NULL::bigint);
 IF ai.reserve_request(repeat('5',32))<>10000 THEN RAISE EXCEPTION 'second unknown stopped service'; END IF;
 PERFORM ai.finish_request(repeat('5',32),10000,NULL::bigint);
 IF ai.reserve_request(repeat('6',32))<>0 THEN RAISE EXCEPTION 'uncertainty circuit breaker failed'; END IF;
END
$probe$;
RESET ROLE;
DO $probe$
BEGIN
 IF NOT EXISTS(SELECT 1 FROM ai.budget WHERE singleton AND spent=3000 AND reserved=30000 AND inflight=0 AND paused)
 OR (SELECT count(*) FROM ai.requests WHERE state='unknown')<>3 THEN RAISE EXCEPTION 'bounded uncertainty ledger mismatch'; END IF;
END
$probe$;
ROLLBACK;

BEGIN;
SELECT ai.configure(true,1000000,10000);
SET LOCAL ROLE oly_ai_runtime;
SELECT ai.reserve_request(repeat('7',32));
RESET ROLE;
UPDATE ai.requests SET created_at=clock_timestamp()-interval '11 minutes' WHERE id=repeat('7',32);
SET LOCAL ROLE oly_ai_runtime;
DO $probe$
BEGIN
 IF ai.reserve_request(repeat('8',32))<>10000 THEN RAISE EXCEPTION 'stale slot recovery failed'; END IF;
 PERFORM ai.finish_request(repeat('8',32),10000,1000);
END
$probe$;
RESET ROLE;
DO $probe$
BEGIN
 IF NOT EXISTS(SELECT 1 FROM ai.requests WHERE id=repeat('7',32) AND state='unknown')
 OR NOT EXISTS(SELECT 1 FROM ai.budget WHERE singleton AND spent=1000 AND reserved=10000 AND inflight=0 AND NOT paused)
 THEN RAISE EXCEPTION 'stale amount not preserved'; END IF;
END
$probe$;
ROLLBACK;
