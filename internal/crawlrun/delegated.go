package crawlrun

import (
 "context"
 "errors"
 "net/url"

 "github.com/venomimonstro/Olya_poisk_new/internal/fetch"
)

// RemoteFetcher executes only a specific fetch, in a separate network agent.
// The data plane retains the lease, robots evaluation and request permit.
type RemoteFetcher interface{Fetch(context.Context,string,fetch.Kind)(fetch.Result,error)}
type ConditionalRemoteFetcher interface{FetchConditional(context.Context,string,string)(fetch.Result,error)}
type delegated struct{gate fetch.Gate;remote RemoteFetcher}
func(d delegated)GetKind(ctx context.Context,raw,etag,modified string,kind fetch.Kind)(fetch.Result,error){
 if modified!=""||etag!=""&&(kind!=fetch.Page||!fetch.StrongETag(etag)){return fetch.Result{},errors.New("invalid conditional fetch")}
 conditional,ok:=d.remote.(ConditionalRemoteFetcher)
 if etag!=""&&!ok{return fetch.Result{},errors.New("conditional transport unavailable")}
 u,e:=url.Parse(raw);if e!=nil{return fetch.Result{},e}
 if e=d.gate(ctx,u);e!=nil{return fetch.Result{},e}
 if etag!=""{return conditional.FetchConditional(ctx,raw,etag)}
 return d.remote.Fetch(ctx,raw,kind)
}
func NewDelegated(authority Authority,remote RemoteFetcher)(*Runner,error){
 if authority==nil||remote==nil{return nil,errors.New("missing delegated crawl dependencies")}
 return &Runner{authority,func(g fetch.Gate)(getter,error){return delegated{g,remote},nil}},nil
}
