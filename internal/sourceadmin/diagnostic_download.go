package sourceadmin
import("encoding/json";"io";"net/http";"os")
func serveDiagnosticReport(w http.ResponseWriter){
 const path="/var/lib/aionet-diagnostics/report.json"
 info,e:=os.Lstat(path);if e!=nil||!info.Mode().IsRegular()||info.Size()>2<<20{http.Error(w,"Отчёт ещё не сформирован.",404);return}
 f,e:=os.Open(path);if e!=nil{w.WriteHeader(503);return};defer f.Close()
 b,e:=io.ReadAll(io.LimitReader(f,(2<<20)+1));if e!=nil||len(b)>2<<20||!json.Valid(b){w.WriteHeader(503);return}
 w.Header().Set("Content-Type","application/json; charset=utf-8");w.Header().Set("Content-Disposition","attachment; filename=aionet-diagnostic-report.json");w.Write(b)
}
