package sourceadmin
import("context";"encoding/json";"net/http";"net/url";"strings";"unicode/utf8")
type RatingImport struct{Created int `json:"created"`;Existing int `json:"existing"`;Skipped int `json:"skipped"`}
type RatingImporter interface{ImportRatingCandidates(context.Context,[]string)(RatingImport,error)}
func(s Store) ImportRatingCandidates(ctx context.Context,hosts []string)(RatingImport,error){
 var v RatingImport;e:=s.DB.QueryRowContext(ctx,"SELECT created,existing,skipped FROM crawl.import_li_candidates($1::text[])",hosts).Scan(&v.Created,&v.Existing,&v.Skipped);return v,e
}
func ratingHosts(raw string)([]string,error){
 if len(raw)>800<<10||!utf8.ValidString(raw){return nil,ErrInvalid}
 seen:=map[string]bool{};out:=[]string{}
 for _,line:=range strings.Fields(raw){
  if len(line)>253{return nil,ErrInvalid}
  if !strings.Contains(line,"://"){line="https://"+line}
  u,e:=url.Parse(line);if e!=nil||u.User!=nil||u.Port()!=""||u.RawQuery!=""||u.Fragment!=""||(u.Path!=""&&u.Path!="/")||(u.Scheme!="http"&&u.Scheme!="https"){return nil,ErrInvalid}
  h:=strings.TrimPrefix(strings.ToLower(u.Hostname()),"www.")
  if !strings.HasSuffix(h,".ru")&&!strings.HasSuffix(h,".su")&&!strings.HasSuffix(h,".xn--p1ai"){return nil,ErrInvalid}
  if strings.Count(h,".")!=1||strings.ContainsAny(h," /@"){return nil,ErrInvalid}
  if !seen[h]{seen[h]=true;out=append(out,h);if len(out)>2000{return nil,ErrInvalid}}
 }
 if len(out)==0{return nil,ErrInvalid};return out,nil
}
func(h *Admin) importRatingCandidates(w http.ResponseWriter,r *http.Request,ctx context.Context){
 if !formFields(r,"csrf","origins"){w.WriteHeader(400);return}
 hosts,e:=ratingHosts(r.PostForm.Get("origins"));if e!=nil{http.Error(w,"Требуется пакет до 2000 доменов .ru/.su/.рф (Punycode).",400);return}
 s,ok:=h.store.(RatingImporter);if !ok{w.WriteHeader(503);return}
 v,e:=s.ImportRatingCandidates(ctx,hosts);if e!=nil{http.Error(w,"Пакет не подтверждён. Повтор безопасен.",409);return}
 w.Header().Set("Content-Type","application/json; charset=utf-8");json.NewEncoder(w).Encode(v)
}
