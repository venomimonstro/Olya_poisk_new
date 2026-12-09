package release

import (
 "errors"
 "os"
 "path/filepath"
 "regexp"
 "strconv"
)

// Minimum files required by the current one-command installer. A valid
// signature authenticates bytes, not the presence of all runtime assets.
var requiredInstallPaths = []string{
 "bin/olyctl","bin/oly-lab","bin/oly-service","bin/oly-fetch","bin/oly-metrics","bin/oly-id","bin/oly-workspace","bin/oly-seed","bin/oly-source","bin/oly-replay","bin/oly-index-check",
 "scripts/install_server.py","scripts/startup_preflight.py","scripts/install_profile.py","scripts/install_permissions.py","scripts/private_install.py","scripts/bootstrap.py","scripts/postgres_cluster.py","scripts/provision.py","scripts/migrate.py","scripts/migration_checks.py","scripts/migration_safety.py","scripts/manticore_setup.py","scripts/private_tls.py","scripts/core_start.py","scripts/host_safety.py","scripts/fetch_egress.py",
 "deploy/config/search.example.json","deploy/config/worker.example.json","deploy/config/crawl.example.json","deploy/config/fetch.example.json","deploy/nginx/private-proxy.inc",
 "deploy/systemd/oly-search.service","deploy/systemd/oly-worker.service","deploy/systemd/oly-crawl.service","deploy/systemd/oly-fetch.socket","deploy/systemd/oly-fetch.service","deploy/systemd/oly-fetch-egress.service","deploy/systemd/oly-id.service","deploy/systemd/oly-id-retention.service","deploy/systemd/oly-id-retention.timer","deploy/systemd/oly-workspace.service","deploy/systemd/oly-metrics.service","deploy/systemd/oly-metrics-retention.service","deploy/systemd/oly-metrics-retention.timer","deploy/systemd/oly-api.service","deploy/systemd/oly-billing.service","deploy/systemd/oly-siterank.service","deploy/systemd/oly-siterank.timer","deploy/systemd/oly-coverage.service","deploy/systemd/oly-coverage.timer","deploy/systemd/oly-source-admin.service","deploy/systemd/oly-index.service",
 "deploy/db/runtime_roles.sql","deploy/db/crawl_role.sql","deploy/db/seed_role.sql","deploy/db/source_admin_role.sql","deploy/db/identity_role.sql","deploy/db/identity_retention_role.sql","deploy/db/workspace_role.sql","deploy/db/metrics_roles.sql","deploy/db/business_roles.sql","deploy/db/business_operator_roles.sql","deploy/db/api_role.sql","deploy/db/plan_role.sql","deploy/db/billing_role.sql","deploy/db/ai_wordstat_roles.sql","deploy/db/baseline_role.sql","deploy/db/replay_role.sql","deploy/db/reconcile_role.sql","deploy/db/gc_role.sql","deploy/db/siterank_role.sql","deploy/db/rank_writer_role.sql",
 "db/manticore/001_web.sql","db/migrations/0001_identity.sql","db/migrations/0070_ai_budget_boundary.sql",
}
var coreMigrationName=regexp.MustCompile(`^[0-9]{4}_[a-z0-9_]+\.sql$`)

func requireInstallPayload(payload string)error{
 for _,name:=range requiredInstallPaths{
  st,err:=os.Lstat(filepath.Join(payload,filepath.FromSlash(name)))
  if err!=nil||!st.Mode().IsRegular()||st.Size()<1{return errors.New("missing or invalid install asset: "+name)}
 }
 entries,err:=os.ReadDir(filepath.Join(payload,"db","migrations"));if err!=nil{return err}
 count:=0
 for _,entry:=range entries{
  name:=entry.Name()
  if filepath.Ext(name)!=".sql"{continue}
  if !coreMigrationName.MatchString(name){return errors.New("invalid core migration name")}
  number,_:=strconv.Atoi(name[:4]);count++
  st,e:=entry.Info()
  if number!=count||e!=nil||!st.Mode().IsRegular()||st.Size()<1||st.Size()>1<<20{return errors.New("invalid or noncontiguous core migrations")}
 }
 if count<70{return errors.New("core migration baseline incomplete")}
 return nil
}
