package olychat
import("testing";"bytes";"strings";"errors")
func TestActivationControls(t *testing.T){
 var b bytes.Buffer
 if e:=adminLayout.Execute(&b,adminPage{});e!=nil{t.Fatal(e)}
 for _,v:=range []string{"value=\"enable\"","value=\"disable\"","name=\"confirm\""}{if !strings.Contains(b.String(),v){t.Fatal(v)}}
 if strings.Count(b.String(),"name=\"confirm\"")!=1{t.Fatal("duplicate consent")}
}
func TestPublicErrorSanitization(t *testing.T){
 for _,e:=range []error{errDaily,errQuestion,errBudgetPaused,errProvider,errEmpty,errAccounting}{msg,status:=chatFailure(e);if msg!=e.Error()||status<400{t.Fatal(e,msg,status)}}
 msg,_:=chatFailure(errors.New("secret api key"));if strings.Contains(msg,"secret"){t.Fatal("error leak")}
}
