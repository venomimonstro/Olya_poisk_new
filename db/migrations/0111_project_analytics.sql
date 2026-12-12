BEGIN;
CREATE SCHEMA project;
REVOKE ALL ON SCHEMA project FROM PUBLIC;
GRANT USAGE ON SCHEMA project TO oly_source_admin,oly_search;
CREATE TABLE project.settings(
 singleton boolean PRIMARY KEY CHECK(singleton),
 head_code text NOT NULL DEFAULT '' CHECK(octet_length(head_code)<=12000),
 body_code text NOT NULL DEFAULT '' CHECK(octet_length(body_code)<=12000),
 footer_code text NOT NULL DEFAULT '' CHECK(octet_length(footer_code)<=12000),
 counter_id text NOT NULL DEFAULT '' CHECK(counter_id ~ '^([1-9][0-9]{0,11})?$'),
 placement text NOT NULL DEFAULT '' CHECK(placement IN ('','head','body','footer')),
 enabled boolean NOT NULL DEFAULT false,
 monthly_cost bigint NOT NULL DEFAULT 0 CHECK(monthly_cost BETWEEN 0 AND 1000000000),
 monthly_revenue bigint NOT NULL DEFAULT 0 CHECK(monthly_revenue BETWEEN 0 AND 1000000000),
 CHECK(NOT enabled OR (counter_id<>'' AND placement<>''))
);
INSERT INTO project.settings(singleton) VALUES(true);
CREATE VIEW project.public_counter AS SELECT counter_id,placement FROM project.settings WHERE singleton AND enabled;
CREATE TABLE project.index_daily(day date PRIMARY KEY,sampled_at timestamptz NOT NULL,stats jsonb NOT NULL CHECK(jsonb_typeof(stats)='object'));
CREATE TABLE project.traffic(
 day date NOT NULL,instance text NOT NULL CHECK(instance ~ '^[a-f0-9]{32}$'),
 service text NOT NULL CHECK(service IN ('search','chat')),
 route text NOT NULL CHECK(route IN ('home','search','products','keystat','maps','business','info','ai')),
 device text NOT NULL CHECK(device IN ('mobile','desktop','bot','unknown')),
 channel text NOT NULL CHECK(channel IN ('direct','internal','search','social','referral')),
 requests bigint NOT NULL CHECK(requests>=0),views bigint NOT NULL CHECK(views BETWEEN 0 AND requests),
 errors bigint NOT NULL CHECK(errors BETWEEN 0 AND requests),
 PRIMARY KEY(day,instance,service,route,device,channel)
);
REVOKE ALL ON ALL TABLES IN SCHEMA project FROM PUBLIC;
GRANT SELECT,UPDATE ON project.settings TO oly_source_admin;
GRANT SELECT ON project.index_daily,project.traffic TO oly_source_admin;
GRANT SELECT ON project.public_counter TO oly_search;
COMMIT;
