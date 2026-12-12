package olychat
import("testing";"strings";"bytes";"github.com/venomimonstro/Olya_poisk_new/internal/ai")
func TestChatDraft(t *testing.T){
 for _,v:=range []struct{raw,want string;ok bool}{
 {"","",true},{"q=&region=","",true},{"q=BMW+X5&region=","BMW X5",true},{"q=%D0%BF%D1%80%D0%B8%D0%B2%D0%B5%D1%82","привет",true},{"q=a&q=b","",false},{"next=https://example.org","",false},{"id=bad","",false},
 }{_,q,e:=chatDraft(v.raw);if (e==nil)!=v.ok||q!=v.want{t.Fatal(v,q,e)}}
}
func TestModelChoiceRender(t *testing.T){
 rows:=[]ai.ModelPrice{{ID:"deepseek/test",Name:"DeepSeek Test",Estimate:"1 ₽"},{ID:"openai/test",Name:"OpenAI Test"}}
 p:=adminPage{Settings:Settings{Model:"deepseek/test"},Models:rows,FreeChoices:modelChoices(rows,"deepseek/test",false),LiteChoices:modelChoices(rows,"",true),ProChoices:modelChoices(rows,"old/model",true)}
 var b bytes.Buffer;if e:=adminLayout.Execute(&b,p);e!=nil{t.Fatal(e)}
 for _,v:=range []string{`<select name="model"`,`<select name="lite_model"`,`<select name="pro_model"`,"DeepSeek Test","old/model","model-filter","data-tier=\"pro\""}{if !strings.Contains(b.String(),v){t.Fatal(v)}}
 if strings.Contains(b.String(),`<input name="model"`){t.Fatal("manual model field")}
}

func TestCatalogCSV(t *testing.T){var b bytes.Buffer;if e:=writeModelCSV(&b,[]ai.ModelPrice{{ID:"test/model",Name:"=SUM(1;2)",Estimate:"1 ₽"}});e!=nil{t.Fatal(e)};if !strings.Contains(b.String(),"'=SUM(1;2)")||!strings.Contains(b.String(),"test/model"){t.Fatal(b.String())}}
