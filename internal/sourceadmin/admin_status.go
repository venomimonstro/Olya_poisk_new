package sourceadmin

import (
 "context"
 "net/http"
 "time"
)

// Probe only the fixed local policy-readiness endpoint. A positive result is
// not evidence that the index, all services or production gates are ready.
func searchPolicyReady(ctx context.Context, transport http.RoundTripper) bool {
 ctx,cancel:=context.WithTimeout(ctx,time.Second);defer cancel()
 if transport==nil{transport=&http.Transport{Proxy:nil,DisableKeepAlives:true,MaxResponseHeaderBytes:8192};defer transport.(*http.Transport).CloseIdleConnections()}
 client:=&http.Client{Transport:transport,Timeout:time.Second,CheckRedirect:func(*http.Request,[]*http.Request)error{return http.ErrUseLastResponse}}
 req,e:=http.NewRequestWithContext(ctx,http.MethodGet,"http://127.0.0.1:8080/readyz",nil);if e!=nil{return false}
 res,e:=client.Do(req);if e!=nil{return false};defer res.Body.Close()
 return res.StatusCode==http.StatusNoContent&&ctx.Err()==nil
}
