package fetchrpc

import (
 "context"
 "crypto/x509"
 "errors"
 "net"
 "net/url"
)

// Only fixed codes are logged. URLs, addresses, response bodies, error
// strings, headers and credentials are never emitted to the journal.
func failureClass(err error) string {
 if err==nil{return "unknown"}
 var dns *net.DNSError
 var cert x509.CertificateInvalidError
 var host x509.HostnameError
 var ca x509.UnknownAuthorityError
 var ne net.Error
 var op *net.OpError
 switch{
 case errors.Is(err,context.Canceled):return "cancelled"
 case errors.As(err,&dns):return "dns"
 case errors.As(err,&cert)||errors.As(err,&host)||errors.As(err,&ca):return "tls_certificate"
 case errors.Is(err,context.DeadlineExceeded):return "timeout"
 case errors.As(err,&ne)&&ne.Timeout():return "timeout"
 }
 // Unwrap the HTTP client's URL wrapper without printing its contents.
 var ue *url.Error
 if errors.As(err,&ue)&&ue.Err!=nil{err=ue.Err}
 if errors.Is(err,ErrRPC){return "exact_url_gate"}
 switch err.Error(){
 case "redirect outside exact fetch","HTTPS downgrade denied","redirect loop","redirect limit exceeded":return "redirect"
 case "destination denied","invalid destination":return "destination_denied"
 case "unsupported response media type","missing or invalid content type","unsupported content encoding","multiple content encodings":return "media"
 case "wire body too large","body limit exceeded","compression ratio exceeded","HTTP header budget":return "size_limit"
 }
 if errors.As(err,&op){return "network"}
 return "other"
}
