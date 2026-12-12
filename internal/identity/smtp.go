package identity

import (
 "context"
 "crypto/tls"
 "errors"
 "net"
 "net/mail"
 "mime"
 "mime/quotedprintable"
 "bytes"
 "net/smtp"
 "regexp"
 "strings"
 "time"
)

var smtpHost=regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9.-]{1,251}[a-zA-Z0-9]$`)
type SMTP struct{host,user,password,from string}

// SMTP uses operator-selected implicit TLS on port 465. No plaintext fallback,
// user-controlled endpoint, redirect, attachments or SMTP header injection.
func NewSMTP(host,user,password,from string)(*SMTP,error){
 a,e:=mail.ParseAddress(from)
 if e!=nil||a.Address!=from||a.Name!=""||!smtpHost.MatchString(host)||!strings.Contains(host,".")||net.ParseIP(host)!=nil||strings.Contains(host,"..")||len(user)<1||len(user)>254||len(password)<1||len(password)>512||strings.ContainsAny(user+password+from,"\r\n\x00"){return nil,errors.New("invalid SMTP configuration")}
 return &SMTP{host,user,password,from},nil
}

func(m *SMTP) SendCode(ctx context.Context,email,code string)error{
 canonical,e:=NormalizeEmail(email)
 if e!=nil||canonical!=email||!codePattern.MatchString(code){return ErrDenied}
 ctx,cancel:=context.WithTimeout(ctx,10*time.Second);defer cancel()
 d:=tls.Dialer{NetDialer:&net.Dialer{Timeout:5*time.Second},Config:&tls.Config{ServerName:m.host,MinVersion:tls.VersionTLS12}}
 conn,e:=d.DialContext(ctx,"tcp",net.JoinHostPort(m.host,"465"));if e!=nil{return errors.New("SMTP connection failed")}
 defer conn.Close()
 stop:=context.AfterFunc(ctx,func(){conn.Close()});defer stop()
 deadline,_:=ctx.Deadline();if e=conn.SetDeadline(deadline);e!=nil{return errors.New("SMTP deadline failed")}
 c,e:=smtp.NewClient(conn,m.host);if e!=nil{return errors.New("SMTP greeting failed")};defer c.Close()
 if e=c.Auth(smtp.PlainAuth("",m.user,m.password,m.host));e!=nil{return errors.New("SMTP authentication failed")}
 if e=c.Mail(m.from);e!=nil{return errors.New("SMTP envelope failed")}
 if e=c.Rcpt(email);e!=nil{return errors.New("SMTP recipient rejected")}
 w,e:=c.Data();if e!=nil{return errors.New("SMTP data unavailable")}
 var body bytes.Buffer
 qp:=quotedprintable.NewWriter(&body)
 if _,e=qp.Write([]byte("Ваш код подтверждения AIONET: "+code+"\r\nКод действителен 5 минут. Никому не сообщайте его. Если вы не запрашивали код, просто проигнорируйте письмо.\r\n"));e!=nil{return errors.New("SMTP encode failed")}
 if e=qp.Close();e!=nil{return errors.New("SMTP encode failed")}
 message:="From: "+m.from+"\r\nTo: "+email+"\r\nSubject: "+mime.QEncoding.Encode("UTF-8","AIONET — код подтверждения почты")+"\r\nMIME-Version: 1.0\r\nContent-Type: text/plain; charset=UTF-8\r\nContent-Transfer-Encoding: quoted-printable\r\n\r\n"+body.String()
 if _,e=w.Write([]byte(message));e!=nil{return errors.New("SMTP write failed")}
 if e=w.Close();e!=nil{return errors.New("SMTP delivery uncertain")}
 // DATA was accepted. QUIT failure does not justify another delivery.
 _=c.Quit()
 return nil
}
