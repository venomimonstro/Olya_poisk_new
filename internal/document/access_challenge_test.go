package document
import "testing"
func TestAccessChallenge(t *testing.T){
 for _,v:=range []struct{title,body string;schema int;want bool}{
 {"Just a moment...","Verify you are human. Enable JavaScript and cookies to continue.",0,true},
 {"Проверка безопасности","Подтвердите, что вы не робот.",0,true},
 {"Проверка безопасности","Подтвердите, что вы не робот. Пример инструкции по настройке сайта.",SchemaArticle,false},
 {"Как пройти проверку браузера","Включите JavaScript и cookies.",0,false},
 {"Access denied","Information about access control",0,false},
 }{
 p,e:=Prepare(Input{Title:v.title,Body:v.body,SchemaTypes:v.schema});if e!=nil||IsAccessChallenge(p)!=v.want{t.Fatal(v,e)}
 }
}
