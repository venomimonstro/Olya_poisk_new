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
