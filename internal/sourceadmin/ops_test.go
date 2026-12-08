package sourceadmin

import(
 "bytes"
 "strings"
 "testing"
 "time"
)

func TestOpsTemplate(t *testing.T){
 var b bytes.Buffer
 s:=OpsSnapshot{Schema:1,ObservedAt:time.Unix(1800000000,0),Release:"<script>alert(1)</script>",Stale:true,Disks:[]OpsDisk{{Path:"/var/lib",Total:100,Available:10}}}
 if e:=opsLayout.Execute(&b,s);e!=nil{t.Fatal(e)}
 out:=b.String()
 if strings.Contains(out,"<script>")||!strings.Contains(out,"Устаревшие данные")||!strings.Contains(out,"Данные PostgreSQL недоступны"){t.Fatal("unsafe or misleading dashboard")}
}
