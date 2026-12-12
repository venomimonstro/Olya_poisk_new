package olychat
import("testing";"bytes";"strings")
func TestPublicChatBrandAndRules(t *testing.T){
 var b bytes.Buffer
 if e:=chatLayout.Execute(&b,chatPage{Enabled:true,Remaining:2,Limit:3});e!=nil{t.Fatal(e)}
 if strings.Contains(strings.ToLower(b.String()),"polza")||!strings.Contains(b.String(),"внешней AI-службой"){t.Fatal("unexpected public provider branding or missing external processing disclosure")}
 s:=Settings{Model:"example/model",Prompt:"Обращайся на вы.",FreeMax:1000}
 if p:=systemInstructions(s);!strings.Contains(p,s.Prompt)||!strings.Contains(p,s.Model)||strings.Contains(strings.ToLower(p),"polza"){t.Fatal(p)}
 b.Reset();if e:=adminLayout.Execute(&b,adminPage{Settings:s});e!=nil||!strings.Contains(b.String(),"save_prompt")||!strings.Contains(b.String(),s.Prompt){t.Fatal(e)}
}
