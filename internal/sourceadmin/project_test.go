package sourceadmin
import("testing";"bytes";"strings")
func TestProjectSettings(t *testing.T){
 for _,v:=range []struct{p ProjectSettings;ok bool}{{ProjectSettings{Head:"123456",Enabled:true},true},{ProjectSettings{Footer:"<script>ym(123456, 'init', {}); // https://mc.yandex.ru/metrika/tag.js</script>",Enabled:true},true},{ProjectSettings{Head:"<script>alert(1)</script>",Enabled:true},false},{ProjectSettings{Head:"123",Body:"456"},false},{ProjectSettings{Enabled:true},false}}{
  p,e:=normalizeProject(v.p);if (e==nil)!=v.ok{t.Fatal(v,e)};if e==nil&&p.Counter!="123456"{t.Fatal(p)}
 }
 var b bytes.Buffer
 if e:=projectSettingsLayout.Execute(&b,struct{CSRF string;Settings ProjectSettings}{"token",ProjectSettings{Head:"</textarea><script>alert(1)</script>"}});e!=nil||strings.Contains(b.String(),"</textarea><script>alert(1)"){t.Fatal(e)}
}
