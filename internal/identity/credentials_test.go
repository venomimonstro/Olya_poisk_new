package identity

import(
 "bytes"
 "testing"
)
func TestEmail(t *testing.T){
 for raw,want:=range map[string]string{"User.Name@MAIL.RU":"user.name@mail.ru","a@mail.ru":"a@mail.ru","User+tag@GMAIL.COM":"user+tag@gmail.com","a@yandex.ru":"a@yandex.ru"}{
  got,e:=NormalizeEmail(raw);if e!=nil||got!=want{t.Fatal(got,e)}
 }
 for _,raw:=range []string{"a@localhost","a@bad-.org","a@bad..org","a..b@mail.ru","a@mail.ru\r\n"," a@mail.ru","a@@mail.ru","a@b@mail.ru"}{
  if _,e:=NormalizeEmail(raw);e==nil{t.Fatal("invalid address")}
 }
}
func TestOTPBinding(t *testing.T){
 key:=bytes.Repeat([]byte{9},32)
 id,e:=RandomID();if e!=nil{t.Fatal(e)}
 code,e:=NewCode();if e!=nil||!codePattern.MatchString(code){t.Fatal(e)}
 a,e:=CodeDigest(key,id,"a@mail.ru","00000001");if e!=nil{t.Fatal(e)}
 b,_:=CodeDigest(key,id,"b@mail.ru","00000001")
 c,_:=CodeDigest(key,id,"a@mail.ru","00000002")
 d,_:=CodeDigest(bytes.Repeat([]byte{8},32),id,"a@mail.ru","00000001")
 if a==b||a==c||a==d{t.Fatal("OTP binding failed")}
 if _,e=CodeDigest(key,id,"a@mail.ru","123");e==nil{t.Fatal("short code")}
}
func TestSession(t *testing.T){
 token,hash,e:=NewSession();if e!=nil{t.Fatal(e)}
 check,e:=SessionDigest(token);if e!=nil||check!=hash{t.Fatal(e)}
 token2,hash2,e:=NewSession();if e!=nil||token2==token||hash2==hash{t.Fatal("session reuse")}
 if _,e=SessionDigest(token+"=");e==nil{t.Fatal("noncanonical token")}
}
