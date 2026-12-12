package sourceadmin

import (
 "bytes"
 "context"
 _ "embed"
 "encoding/json"
 "html/template"
 "io"
 "net"
 "net/http"
 "strings"
 "time"
)

// The private operator process can submit only fixed requests to the
// root-managed Unix socket. It never reads SMTP/DB secret files.
const mailSocket="/run/aionet-mail/control.sock"
type mailCommand struct {
 Action string `json:"action"`
 Host string `json:"host"`
 Sender string `json:"sender"`
 User string `json:"user"`
 Password string `json:"password"`
 Recipient string `json:"recipient,omitempty"`
}
type mailStatus struct {
 Host string `json:"host"`
 Sender string `json:"sender"`
 User string `json:"user"`
 Configured bool `json:"configured"`
 Active bool `json:"active"`
 Busy bool `json:"busy"`
 Message string `json:"message"`
 Updated string `json:"updated"`
}
func mailCall(ctx context.Context,cmd mailCommand)(mailStatus,error){
 var v mailStatus
 conn,e:=(&net.Dialer{Timeout:time.Second}).DialContext(ctx,"unix",mailSocket);if e!=nil{return v,e};defer conn.Close()
 deadline:=time.Now().Add(5*time.Second);if d,ok:=ctx.Deadline();ok&&d.Before(deadline){deadline=d};conn.SetDeadline(deadline)
 payload:=map[string]string{"action":cmd.Action}
 if cmd.Action=="save"{payload["host"]=cmd.Host;payload["sender"]=cmd.Sender;payload["user"]=cmd.User;payload["password"]=cmd.Password}
 if cmd.Action=="test"{payload["recipient"]=cmd.Recipient}
 if e=json.NewEncoder(conn).Encode(payload);e!=nil{return v,e}
 e=json.NewDecoder(io.LimitReader(conn,8192)).Decode(&v);return v,e
}
//go:embed mail_settings.html
var mailHTML string
var mailLayout=template.Must(template.New("mail").Parse(mailHTML))
func(h *Admin) renderMail(w http.ResponseWriter,v mailStatus,message string,code int){
 var b bytes.Buffer
 if mailLayout.Execute(&b,struct{CSRF,Notice string;Status mailStatus}{h.csrf,message,v})!=nil{w.WriteHeader(500);return}
 w.Header().Set("Content-Type","text/html; charset=utf-8");w.WriteHeader(code);w.Write(b.Bytes())
}
func(h *Admin) serveMailSettings(w http.ResponseWriter,ctx context.Context,message string){
 v,e:=mailCall(ctx,mailCommand{Action:"status"});if e!=nil{h.renderMail(w,v,"Служба настроек недоступна. Проверьте установку mail-control.",503);return}
 h.renderMail(w,v,message,200)
}
func(h *Admin) saveMailSettings(w http.ResponseWriter,r *http.Request,ctx context.Context){
 // Existing admin handler already enforces Basic auth, exact Origin and CSRF.
 // Reject plaintext loopback-browser submissions; require the configured TLS edge.
 if h.proxyOrigin==""||r.Host!=h.proxyHost{w.WriteHeader(403);return}
 g:=r.PostForm.Get
 cmd:=mailCommand{Action:g("action")}
 switch cmd.Action{
 case "save":
  if !formFields(r,"csrf","action","host","sender","user","password"){w.WriteHeader(400);return}
  cmd.Host=strings.TrimSpace(g("host"));cmd.Sender=strings.TrimSpace(g("sender"));cmd.User=strings.TrimSpace(g("user"));cmd.Password=g("password")
  if len(cmd.Host)>253||len(cmd.Sender)>254||len(cmd.User)>254||len(cmd.Password)>512||strings.ContainsAny(cmd.Host+cmd.Sender+cmd.User+cmd.Password,"\r\n\x00"){w.WriteHeader(400);return}
 case "test":
  if !formFields(r,"csrf","action","recipient"){w.WriteHeader(400);return};cmd.Recipient=strings.TrimSpace(g("recipient"));if len(cmd.Recipient)>254||strings.ContainsAny(cmd.Recipient,"\r\n\x00"){w.WriteHeader(400);return}
 default:w.WriteHeader(400);return
 }
 v,e:=mailCall(ctx,cmd);if e!=nil{h.renderMail(w,v,"Не удалось передать запрос службе SMTP.",503);return}
 h.renderMail(w,v,"",200)
}
