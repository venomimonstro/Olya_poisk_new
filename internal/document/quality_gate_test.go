package document

import("testing";"strings")

func TestQualityGateEvidence(t *testing.T){
 for _,tc:=range []struct{title,body string;schema int;want QualityReason}{
 {"Домен продаётся","Домен выставлен на продажу. Свяжитесь с владельцем домена.",0,QualityParked},
 {"This domain is for sale","Buy this domain. Contact the owner.",0,QualityParked},
 {"404 — Страница не найдена","Запрашиваемая страница не найдена. Вернуться на главную.",0,QualitySoft404},
 {"Page not found","The requested page was not found. Return to home.",0,QualitySoft404},
 {"Welcome to nginx!","If you see this page, the nginx web server is installed.",0,QualityPlaceholder},
 {"Сайт в разработке","Скоро здесь будет сайт. Пожалуйста, зайдите позже.",0,QualityPlaceholder},
 {"Купить домен","Регистрация доменов, хостинг. Купите домен для своего проекта.",0,QualityOK},
 {"Как исправить ошибку 404","Страница не найдена. Вернуться на главную. Это пример ошибки.",SchemaArticle,QualityOK},
 {"404 — артикул","Товар 404. Цена 700 рублей.",0,QualityOK},
 {"Контакты","Москва, ул. Ленина 10. Телефон 123456.",0,QualityOK},
 {"BMW X5","BMW X5. В наличии.",SchemaProduct,QualityOK},
 {"Страница не найдена","Страница не найдена, пример сообщения.",0,QualityOK},
 {"Coming soon","Our website is under construction. "+strings.Repeat("useful content ",100),0,QualityOK},
 }{
  p,e:=Prepare(Input{Title:tc.title,Body:tc.body,SchemaTypes:tc.schema})
  if e!=nil{t.Fatal(e)}
  if got:=EvaluateQuality(p);got!=tc.want{t.Fatal(tc.title,got,tc.want)}
 }
}
