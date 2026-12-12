package sourceadmin
import("bytes";"strings";"testing")
func TestMailSettingsTemplate(t *testing.T){
 var b bytes.Buffer
 v:=mailStatus{Configured:true,Active:true,Host:"smtp.example.org",Sender:"id@example.org",User:"id@example.org",Message:"<script>bad</script>"}
 if e:=mailLayout.Execute(&b,struct{CSRF,Notice string;Status mailStatus}{"token","",v});e!=nil{t.Fatal(e)}
 out:=b.String()
 for _,want:=range []string{"smtp.example.org","name=\"password\"","name=\"recipient\"","name=\"csrf\"","Отправить тестовое письмо"}{if !strings.Contains(out,want){t.Fatal(want)}}
 if strings.Contains(out,"<script>bad</script>")||strings.Contains(out,"name=\"password\" value="){t.Fatal("unsafe template")}
}
