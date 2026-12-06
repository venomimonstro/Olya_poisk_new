-- After migration 0015. Provision credentials separately.
BEGIN;
CREATE ROLE oly_metrics NOLOGIN NOSUPERUSER NOCREATEDB NOCREATEROLE NOINHERIT NOREPLICATION NOBYPASSRLS;
CREATE ROLE oly_metrics_retention NOLOGIN NOSUPERUSER NOCREATEDB NOCREATEROLE NOINHERIT NOREPLICATION NOBYPASSRLS;
GRANT USAGE ON SCHEMA analytics TO oly_metrics,oly_metrics_retention;
GRANT EXECUTE ON FUNCTION analytics.property_eligible(uuid,uuid,text) TO oly_metrics;
GRANT SELECT ON analytics.counters,analytics.keys,analytics.budget TO oly_metrics;
GRANT UPDATE(budget_day,used) ON analytics.counters,analytics.budget TO oly_metrics;
-- Required for FOR SHARE of registered keys; replace with a locked
-- security-definer contract before production if privilege review rejects it.
GRANT UPDATE(active) ON analytics.keys TO oly_metrics;
GRANT SELECT(counter_id,event_id),INSERT(counter_id,event_id,kind,key) ON analytics.events TO oly_metrics;
GRANT SELECT,INSERT,UPDATE(events) ON analytics.daily TO oly_metrics;
GRANT SELECT,DELETE ON analytics.events,analytics.daily TO oly_metrics_retention;
COMMIT;
