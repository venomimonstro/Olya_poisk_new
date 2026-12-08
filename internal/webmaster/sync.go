package webmaster

import("context";"crypto/rand";"crypto/sha256";"encoding/hex";"encoding/json";"regexp";"strings";"time";"github.com/venomimonstro/Olya_poisk_new/internal/identity")
var indexNowKey=regexp.MustCompile("^[a-zA-Z0-9-]{8,128}$")
var nativeSyncKey=regexp.MustCompile("^[a-f0-9]{64}$")
type SyncKeyStatus struct{Protocol string;Expires time.Time;Active bool}
type SyncResult struct{Status string `json:"status"`;Queued int `json:"queued"`;Scheduled int `json:"scheduled"`;Ignored int `json:"ignored"`;Replayed bool `json:"replayed"`}
func(s Store) ManageSync(ctx context.Context,session,project,property,protocol,action,key string)(string,error){
 d,e:=identity.SessionDigest(session);if e!=nil||s.DB==nil||!uuidPattern.MatchString(project)||!uuidPattern.MatchString(property)||protocol!="native"&&protocol!="indexnow"||action!="issue"&&action!="revoke"{return "",ErrProof}
 if action=="issue"{
  if protocol=="native"{if key!=""{return "",ErrProof};var b [32]byte;if _,e=rand.Read(b[:]);e!=nil{return "",e};key=hex.EncodeToString(b[:])}else if !indexNowKey.MatchString(key){return "",ErrProof}
 }else if key!=""{return "",ErrProof}
 hash:=sha256.Sum256([]byte(key))
 _,e=s.DB.ExecContext(ctx,"SELECT workspace.sync_manage($1,$2::uuid,$3::uuid,$4,$5,$6)",d[:],project,property,protocol,hash[:],action)
 if e!=nil{return "",e};if action=="issue"&&protocol=="native"{return key,nil};return "",nil
}
func(s Store) SyncStatus(ctx context.Context,session,project,property string)([]SyncKeyStatus,error){
 d,e:=identity.SessionDigest(session);if e!=nil||s.DB==nil||!uuidPattern.MatchString(project)||!uuidPattern.MatchString(property){return nil,ErrProof}
 rows,e:=s.DB.QueryContext(ctx,"SELECT protocol,expires_at,active FROM workspace.sync_status($1,$2::uuid,$3::uuid)",d[:],project,property);if e!=nil{return nil,e};defer rows.Close()
 var out []SyncKeyStatus;for rows.Next(){var v SyncKeyStatus;if e=rows.Scan(&v.Protocol,&v.Expires,&v.Active);e!=nil||len(out)>=2||v.Protocol!="native"&&v.Protocol!="indexnow"{return nil,ErrProof};out=append(out,v)};return out,rows.Err()
}
func(s Store) ReceiveSync(ctx context.Context,scope,protocol,key,event,action string,urls []string)(SyncResult,error){
 var out SyncResult
 if !uuidPattern.MatchString(event)||protocol!="native"&&protocol!="indexnow"||protocol=="native"&&!nativeSyncKey.MatchString(key)||protocol=="indexnow"&&!indexNowKey.MatchString(key)||action!="update"&&action!="delete"||protocol=="indexnow"&&action!="update"||len(urls)<1||len(urls)>20{return out,ErrProof}
 sc,e:=ParseScope(scope);if e!=nil||sc.Origin!=scope{return out,ErrProof}
 seen:=map[string]bool{};for _,u:=range urls{v,e:=submissionURL(u,"page");if e!=nil||v!=u||len(u)>1024||!strings.HasPrefix(u,scope+"/")||seen[u]{return out,ErrProof};seen[u]=true}
 if s.DB==nil{return out,ErrProof}
 hash:=sha256.Sum256([]byte(key));var raw []byte
 e=s.DB.QueryRowContext(ctx,"SELECT workspace.sync_receive($1,$2,$3,$4::uuid,$5,$6::text[])",scope,protocol,hash[:],event,action,urls).Scan(&raw)
 if e!=nil{return out,e};if len(raw)>2048||json.Unmarshal(raw,&out)!=nil{return SyncResult{},ErrProof}
 switch out.Status{case "ok":if out.Queued<0||out.Scheduled<0||out.Ignored<0||out.Queued+out.Scheduled+out.Ignored!=len(urls){return SyncResult{},ErrProof};case "invalid","denied","conflict","quota","capacity":default:return SyncResult{},ErrProof};return out,nil
}
