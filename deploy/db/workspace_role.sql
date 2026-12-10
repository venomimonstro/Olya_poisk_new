BEGIN;
CREATE ROLE oly_workspace NOLOGIN NOSUPERUSER NOCREATEDB NOCREATEROLE NOINHERIT NOREPLICATION NOBYPASSRLS;
GRANT USAGE ON SCHEMA workspace TO oly_workspace;
GRANT EXECUTE ON FUNCTION workspace.list_projects(bytea),workspace.create_project(bytea,uuid,text),
 workspace.list_properties(bytea,uuid),workspace.issue_property_challenge(bytea,uuid,uuid,uuid,text,text,bytea),
 workspace.load_property_challenge(bytea,uuid,uuid),workspace.confirm_property_challenge(bytea,uuid,bytea) TO oly_workspace;
-- NO direct table grants, no membership of oly_workspace_gate.
GRANT EXECUTE ON FUNCTION workspace.coverage_report(bytea,uuid,uuid),workspace.coverage_report_v2(bytea,uuid,uuid),workspace.metrics_report(bytea,uuid,uuid,integer) TO oly_workspace;
GRANT EXECUTE ON FUNCTION workspace.create_counter(bytea,uuid,uuid,text),workspace.register_metric_key(bytea,uuid,uuid,text,text),workspace.counter_config(bytea,uuid,uuid) TO oly_workspace;
GRANT EXECUTE ON FUNCTION workspace.invite_member(bytea,uuid,text,text,bytea),workspace.accept_invitation(bytea,bytea),workspace.list_team(bytea,uuid),workspace.change_member(bytea,uuid,uuid,text) TO oly_workspace;
GRANT EXECUTE ON FUNCTION workspace.api_plans(bytea,uuid),workspace.api_keys(bytea,uuid),workspace.issue_api_key(bytea,uuid,text,uuid,text,bytea),workspace.revoke_api_key(bytea,uuid,text) TO oly_workspace;
GRANT EXECUTE ON FUNCTION workspace.reset_property_verification(bytea,uuid,uuid) TO oly_workspace;
GRANT EXECUTE ON FUNCTION workspace.inspect_url(bytea,uuid,uuid,text) TO oly_workspace;
GRANT EXECUTE ON FUNCTION workspace.request_recrawl(bytea,uuid,uuid,text) TO oly_workspace;
GRANT EXECUTE ON FUNCTION workspace.submit_url(bytea,uuid,uuid,text,text) TO oly_workspace;
GRANT EXECUTE ON FUNCTION workspace.list_sitemaps(bytea,uuid,uuid) TO oly_workspace;
GRANT EXECUTE ON FUNCTION workspace.request_sitemap_refresh(bytea,uuid,uuid,text) TO oly_workspace;
GRANT EXECUTE ON FUNCTION workspace.audit_url(bytea,uuid,uuid,text) TO oly_workspace;
GRANT EXECUTE ON FUNCTION workspace.seo_duplicates(bytea,uuid,uuid,text) TO oly_workspace;
GRANT EXECUTE ON FUNCTION workspace.site_seo_summary(bytea,uuid,uuid) TO oly_workspace;
GRANT EXECUTE ON FUNCTION workspace.audit_url_v2(bytea,uuid,uuid,text) TO oly_workspace;
GRANT EXECUTE ON FUNCTION workspace.set_metric_state(bytea,uuid,uuid,text,text,boolean),workspace.metric_key_report(bytea,uuid,uuid,integer) TO oly_workspace;
GRANT EXECUTE ON FUNCTION workspace.request_source_review(bytea,uuid,uuid),workspace.property_reviews(bytea,uuid),workspace.backlink_report(bytea,uuid,uuid) TO oly_workspace;
GRANT EXECUTE ON FUNCTION workspace.billing_offers(bytea,uuid),workspace.billing_orders(bytea,uuid),workspace.create_billing_order(bytea,uuid,uuid,text,integer,integer) TO oly_workspace;
GRANT EXECUTE ON FUNCTION workspace.audit_url_v3(bytea,uuid,uuid,text),workspace.seo_duplicates_v2(bytea,uuid,uuid,text) TO oly_workspace;
GRANT EXECUTE ON FUNCTION workspace.site_rank_report(bytea,uuid,uuid),workspace.coverage_history(bytea,uuid,uuid,integer) TO oly_workspace;
GRANT EXECUTE ON FUNCTION workspace.pending_invites(bytea,uuid),workspace.cancel_invite(bytea,uuid,text),workspace.offer_transfer(bytea,uuid,uuid),workspace.cancel_transfer(bytea,uuid),workspace.transfer_status(bytea,uuid),workspace.accept_transfer(bytea,uuid),workspace.team_events(bytea,uuid) TO oly_workspace;
GRANT EXECUTE ON FUNCTION workspace.sync_manage(bytea,uuid,uuid,text,bytea,text),workspace.sync_status(bytea,uuid,uuid),workspace.sync_receive(text,text,bytea,uuid,text,text[]) TO oly_workspace;
GRANT EXECUTE ON FUNCTION workspace.set_property_region(bytea,uuid,uuid,text),workspace.list_property_regions(bytea,uuid) TO oly_workspace;
COMMIT;
