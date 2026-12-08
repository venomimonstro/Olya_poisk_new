package runtimecfg

import (
 "context"
 "database/sql"
 "errors"
 "net/url"
 "path/filepath"
 "strconv"
 "strings"
 "time"

 "github.com/jackc/pgx/v5"
 "github.com/jackc/pgx/v5/stdlib"
)

// OpenDB uses explicit credentials and TLS verification for TCP. No
// plaintext fallback or multi-host failover is permitted in this profile.
// Local Unix sockets can be added later with an explicit peer-auth contract.
func OpenDB(ctx context.Context,dsn,role string,readOnly bool)(*sql.DB,error){
 u,e:=url.Parse(dsn)
 if e!=nil||(u.Scheme!="postgres"&&u.Scheme!="postgresql")||u.User==nil||u.User.Username()!=role||u.Hostname()==""||u.Port()==""||u.Fragment!=""||len(u.Path)<2||strings.Contains(u.Host,","){return nil,errors.New("invalid PostgreSQL connection configuration")}
 pass,ok:=u.User.Password();if !ok||pass==""{return nil,errors.New("explicit PostgreSQL credential required")}
 values,e:=url.ParseQuery(u.RawQuery)
 if e!=nil||len(values["sslmode"])!=1||values.Get("sslmode")!="verify-full"||len(values["sslrootcert"])!=1||!filepath.IsAbs(values.Get("sslrootcert")){return nil,errors.New("PostgreSQL requires explicit verified TLS CA")}
 port,err:=strconv.ParseUint(u.Port(),10,16)
 if err!=nil||port==0||u.Path!="/aionet"{return nil,errors.New("invalid PostgreSQL database or port")}
 for k,v:=range values{
  if len(v)!=1||(k!="sslmode"&&k!="sslrootcert"){return nil,errors.New("unsupported PostgreSQL option")}
 }
 cfg,e:=pgx.ParseConfig(dsn)
 if e!=nil||cfg.User!=role||cfg.Host!=u.Hostname()||cfg.Port!=uint16(port)||cfg.Database!="aionet"||cfg.TLSConfig==nil||cfg.TLSConfig.InsecureSkipVerify||len(cfg.Fallbacks)!=0{return nil,errors.New("PostgreSQL TLS configuration rejected")}
 cfg.ConnectTimeout=5*time.Second
 // Replace runtime defaults with a bounded explicit profile.
 cfg.RuntimeParams=map[string]string{"application_name":"oly-runtime","statement_timeout":"5000","lock_timeout":"2000","idle_in_transaction_session_timeout":"10000","search_path":"pg_catalog"}
 if readOnly{cfg.RuntimeParams["default_transaction_read_only"]="on"}
 db:=stdlib.OpenDB(*cfg)
 max:=4;if !readOnly{max=8}
 db.SetMaxOpenConns(max);db.SetMaxIdleConns(2);db.SetConnMaxIdleTime(time.Minute);db.SetConnMaxLifetime(30*time.Minute)
 c,cancel:=context.WithTimeout(ctx,10*time.Second);defer cancel()
 var actual string;var elevated bool
 e=db.QueryRowContext(c,`SELECT current_user,rolsuper OR rolbypassrls OR rolcreaterole OR rolcreatedb OR rolreplication OR EXISTS(SELECT 1 FROM pg_catalog.pg_auth_members m WHERE m.member=pg_roles.oid) FROM pg_catalog.pg_roles WHERE rolname=current_user`).Scan(&actual,&elevated)
 if e!=nil||actual!=role||elevated{db.Close();return nil,errors.New("PostgreSQL runtime role verification failed")}
 return db,nil
}
