BEGIN;
-- New observations only: legacy revisions remain profile_version=0.
ALTER TABLE corpus.revisions
 ADD COLUMN profile_version smallint NOT NULL DEFAULT 0 CHECK(profile_version IN (0,1)),
 ADD COLUMN page_kind text NOT NULL DEFAULT 'unknown' CHECK(page_kind IN ('unknown','product','article','service','local_business','organization')),
 ADD COLUMN script_group text NOT NULL DEFAULT 'unknown' CHECK(script_group IN ('unknown','cyrillic','latin','mixed','other')),
 ADD COLUMN quality_flags smallint NOT NULL DEFAULT 0 CHECK(quality_flags BETWEEN 0 AND 31),
 ADD COLUMN token_count integer NOT NULL DEFAULT 0 CHECK(token_count BETWEEN 0 AND 131072),
 ADD COLUMN simhash bigint NOT NULL DEFAULT 0;
ALTER TABLE corpus.revisions ADD CHECK(profile_version<>0 OR (page_kind='unknown' AND script_group='unknown' AND quality_flags=0 AND token_count=0 AND simhash=0));
GRANT SELECT(profile_version,page_kind,script_group,quality_flags,token_count,simhash,product_key) ON corpus.revisions TO oly_workspace_gate;
-- New extractor version must not be skipped via an old validator.
UPDATE crawl.jobs SET etag_v1='',etag_revision_id=NULL,etag_full_at=NULL WHERE etag_v1<>'';
CREATE FUNCTION workspace.audit_url_v3(p_session bytea,p_project uuid,p_property uuid,p_url text)
RETURNS TABLE(title text,description text,heading_chars integer,body_bytes integer,cms text,cms_confidence integer,schema_types integer,revision_at timestamptz,published boolean,heading_profile text,profile_version integer,page_kind text,script_group text,quality_flags integer,token_count integer)
LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog AS $$
DECLARE scope text;
BEGIN
 scope:=workspace.report_scope(p_session,p_project,p_property);
 IF p_url IS NULL OR octet_length(p_url)>1024 OR left(p_url,length(scope)+1) IS DISTINCT FROM scope||'/'
 OR position('#' IN p_url)>0 THEN RAISE EXCEPTION 'access denied' USING ERRCODE='42501'; END IF;
 RETURN QUERY SELECT r.title,r.description,char_length(r.headings),c.raw_size,r.cms,r.cms_confidence::integer,r.schema_types::integer,r.created_at,
 coalesce(d.published_revision_id=r.id,false),r.heading_profile,r.profile_version::integer,r.page_kind,r.script_group,r.quality_flags::integer,r.token_count
 FROM crawl.origins o JOIN corpus.documents d ON d.origin_id=o.id
 JOIN corpus.revisions r ON r.document_id=d.id AND r.id=d.latest_revision_id
 JOIN corpus.contents c ON c.hash=r.content_hash
 WHERE o.origin=scope AND o.allowed AND o.index_approved AND d.allowed AND NOT d.crawl_hidden
 AND d.url_hash=sha256(convert_to(p_url,'UTF8')) AND d.url=p_url
 AND r.policy_version=d.policy_version AND r.origin_policy_version=o.policy_version;
END $$;
REVOKE ALL ON FUNCTION workspace.audit_url_v3(bytea,uuid,uuid,text) FROM PUBLIC;
ALTER FUNCTION workspace.audit_url_v3(bytea,uuid,uuid,text) OWNER TO oly_workspace_gate;
CREATE FUNCTION workspace.seo_duplicates_v2(p_session bytea,p_project uuid,p_property uuid,p_url text)
RETURNS TABLE(url text,same_title boolean,same_description boolean,same_body boolean,near_body boolean)
LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog AS $$
DECLARE scope text;
BEGIN
 scope:=workspace.report_scope(p_session,p_project,p_property);
 IF p_url IS NULL OR octet_length(p_url)>1024 OR left(p_url,length(scope)+1) IS DISTINCT FROM scope||'/' OR position('#' IN p_url)>0 THEN
 RAISE EXCEPTION 'access denied' USING ERRCODE='42501'; END IF;
 RETURN QUERY
 WITH target AS MATERIALIZED (
 SELECT d.id,d.origin_id,r.title,r.description,r.content_hash,r.profile_version,r.simhash,r.token_count,r.product_key,r.schema_types
 FROM crawl.origins o JOIN corpus.documents d ON d.origin_id=o.id
 JOIN corpus.revisions r ON r.document_id=d.id AND r.id=d.latest_revision_id
 WHERE o.origin=scope AND o.allowed AND o.index_approved AND d.allowed AND NOT d.crawl_hidden
 AND d.url_hash=sha256(convert_to(p_url,'UTF8')) AND d.url=p_url
 AND r.policy_version=d.policy_version AND r.origin_policy_version=o.policy_version
 ), sample AS MATERIALIZED (
 SELECT d.id,d.url,d.allowed,d.crawl_hidden,d.policy_version,d.latest_revision_id,d.origin_id
 FROM target t JOIN corpus.documents d ON d.origin_id=t.origin_id
 ORDER BY d.id LIMIT 2000
 ), matches AS (
 SELECT d.url,(t.title<>'' AND r.title COLLATE "C"=t.title COLLATE "C") AS st,
 (t.description<>'' AND r.description COLLATE "C"=t.description COLLATE "C") AS sd,
 r.content_hash=t.content_hash AS sb,
 (r.content_hash<>t.content_hash AND r.profile_version=1 AND t.profile_version=1
 AND r.token_count>=20 AND t.token_count>=20
 AND greatest(r.token_count,t.token_count)<=2*least(r.token_count,t.token_count)
 AND r.product_key=t.product_key
 AND ((r.schema_types & 1)=0 AND (t.schema_types & 1)=0 OR r.product_key<>'')
 AND bit_count((r.simhash # t.simhash)::bit(64))<=3) AS nb,d.id
 FROM target t JOIN sample d ON d.origin_id=t.origin_id AND d.id<>t.id
 JOIN crawl.origins o ON o.id=d.origin_id
 JOIN corpus.revisions r ON r.document_id=d.id AND r.id=d.latest_revision_id
 WHERE d.allowed AND NOT d.crawl_hidden AND left(d.url,length(scope)+1)=scope||'/'
 AND r.policy_version=d.policy_version AND r.origin_policy_version=o.policy_version
 )
 SELECT m.url,m.st,m.sd,m.sb,m.nb FROM matches m WHERE m.st OR m.sd OR m.sb OR m.nb ORDER BY m.id LIMIT 51;
END $$;
REVOKE ALL ON FUNCTION workspace.seo_duplicates_v2(bytea,uuid,uuid,text) FROM PUBLIC;
ALTER FUNCTION workspace.seo_duplicates_v2(bytea,uuid,uuid,text) OWNER TO oly_workspace_gate;
DO $$ BEGIN
 IF EXISTS(SELECT 1 FROM pg_roles WHERE rolname='oly_crawl') THEN
  EXECUTE 'GRANT INSERT(profile_version,page_kind,script_group,quality_flags,token_count,simhash) ON corpus.revisions TO oly_crawl';
 END IF;
 IF EXISTS(SELECT 1 FROM pg_roles WHERE rolname='oly_workspace') THEN
  EXECUTE 'GRANT EXECUTE ON FUNCTION workspace.audit_url_v3(bytea,uuid,uuid,text),workspace.seo_duplicates_v2(bytea,uuid,uuid,text) TO oly_workspace';
 END IF;
END $$;
COMMIT;
