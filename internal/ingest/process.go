package ingest

import (
 "context"
 "errors"
 "net/http"

 "github.com/venomimonstro/Olya_poisk_new/internal/crawlrun"
 "github.com/venomimonstro/Olya_poisk_new/internal/document"
 "github.com/venomimonstro/Olya_poisk_new/internal/fetch"
 "github.com/venomimonstro/Olya_poisk_new/internal/htmltext"
)

type Committer interface{
 CommitApproved(context.Context,Job,document.Input)(Receipt,error)
 CompleteObservation(context.Context,Job,string)error
}

type QualityCommitter interface{CompleteQuality(context.Context,Job,document.QualityReason)error}

type ProfileCommitter interface{CommitProfiled(context.Context,Job,document.Input,string,[]string,http.Header,[]byte)(Receipt,error)}

type LinkCommitter interface{
 CommitApprovedWithLinks(context.Context,Job,document.Input,string,[]string)(Receipt,error)
}

type ConditionalCommitter interface{
 CommitApprovedWithETag(context.Context,Job,document.Input,string)(Receipt,error)
 ConfirmNotModified(context.Context,Job,string,http.Header)error
}

// Eligibility is an independent, current data-plane policy check (source
// admission, content rights, etc.). It must not be a worker-supplied flag.
type Eligibility interface{
 Approve(context.Context,Job,document.Input)error
}

type ProcessResult struct{
 Receipt *Receipt
 Outcome crawlrun.Outcome
 // Candidates are untrusted observations, not admitted jobs or graph edges.
 Links []string
 Canonical string
 QualityReason document.QualityReason
}
type Processor struct{Store Committer;Policy Eligibility}

// ProcessTrusted is called only after the trusted data service validates
// the observation provenance and lease. It is not a network handler.
// The store rechecks the lease and current policy versions transactionally.
func(p Processor) ProcessTrusted(ctx context.Context,j Job,o crawlrun.Observation)(ProcessResult,error){
 var result ProcessResult
 if p.Store==nil||p.Policy==nil{return result,errors.New("ingestion processor unavailable")}
 if _,e:=validate(j);e!=nil{return result,e}
 if o.URL!=j.URL||!validObservation(o){return result,ErrRejected}
 result.Outcome=o.Outcome
 if o.Outcome!=crawlrun.Candidate{
  if o.Outcome==crawlrun.NotModified&&fetch.StrongETag(o.RequestETag)&&fetch.ResponseETag(o.Header)==o.RequestETag{
   if c,ok:=p.Store.(ConditionalCommitter);ok{
    e:=c.ConfirmNotModified(ctx,j,o.RequestETag,o.Header)
    if e==nil{return result,nil};if !errors.Is(e,ErrRejected){return ProcessResult{},e}
   }
  }
  if o.Outcome==crawlrun.NotModified{result.Outcome=crawlrun.Retry}
  if e:=p.Store.CompleteObservation(ctx,j,string(result.Outcome));e!=nil{return ProcessResult{},e}
  return result,nil
 }
 extracted,e:=htmltext.Extract(o.Body,o.Header,j.URL)
 if e!=nil{
  // Parsing failure is not evidence that the site removed its content.
  if err:=p.Store.CompleteObservation(ctx,j,string(crawlrun.Retry));err!=nil{return ProcessResult{},errors.Join(e,err)}
  return ProcessResult{Outcome:crawlrun.Retry},e
 }
 if extracted.Restricted{
  if e=p.Store.CompleteObservation(ctx,j,string(crawlrun.Restricted));e!=nil{return ProcessResult{},e}
  return ProcessResult{Outcome:crawlrun.Restricted},nil
 }
 extracted.Input.CanonicalHash=canonicalHint(j.URL,extracted.Canonical)
 prepared,e:=document.Prepare(extracted.Input);if e!=nil{return ProcessResult{},e}
 if e=p.Policy.Approve(ctx,j,extracted.Input);e!=nil{return ProcessResult{},e}
 if document.IsAccessChallenge(prepared){
  // A temporary challenge is not content and not evidence of removal.
  // Keep any previous publication and use the ordinary retry backoff.
  if e=p.Store.CompleteObservation(ctx,j,string(crawlrun.Retry));e!=nil{return ProcessResult{},e}
  return ProcessResult{Outcome:crawlrun.Retry},nil
 }
 if reason:=document.EvaluateQuality(prepared);reason.Rejected(){
  c,ok:=p.Store.(QualityCommitter);if !ok{return ProcessResult{},errors.New("quality completion unavailable")}
  if e=c.CompleteQuality(ctx,j,reason);e!=nil{return ProcessResult{},e}
  return ProcessResult{Outcome:crawlrun.QualityRejected,QualityReason:reason},nil
 }
 var receipt Receipt
 if c,ok:=p.Store.(interface{commitPreparedProfiled(context.Context,Job,document.Prepared,string,[]string,http.Header,[]byte)(Receipt,error)});ok{
  receipt,e=c.commitPreparedProfiled(ctx,j,prepared,fetch.ResponseETag(o.Header),extracted.Links,o.Header,extracted.TemplateHash)
 }else if c,ok:=p.Store.(ProfileCommitter);ok{receipt,e=c.CommitProfiled(ctx,j,extracted.Input,fetch.ResponseETag(o.Header),extracted.Links,o.Header,extracted.TemplateHash)}else if c,ok:=p.Store.(LinkCommitter);ok{receipt,e=c.CommitApprovedWithLinks(ctx,j,extracted.Input,fetch.ResponseETag(o.Header),extracted.Links)}else if c,ok:=p.Store.(ConditionalCommitter);ok{receipt,e=c.CommitApprovedWithETag(ctx,j,extracted.Input,fetch.ResponseETag(o.Header))}else{receipt,e=p.Store.CommitApproved(ctx,j,extracted.Input)}
 if e!=nil{return ProcessResult{},e}
 result.Receipt=&receipt
 result.Links=extracted.Links
 result.Canonical=extracted.Canonical
 return result,nil
}

func validObservation(o crawlrun.Observation)bool{
 if o.Outcome!=crawlrun.Candidate&&len(o.Body)!=0{return false}
 switch o.Outcome{
 case crawlrun.Candidate:return o.Status==http.StatusOK&&len(o.Body)>0&&len(o.Body)<=htmltext.MaxHTML
 case crawlrun.Denied:return o.Status==0
 case crawlrun.Restricted:return o.Status==200||o.Status==304||o.Status==401||o.Status==403
 case crawlrun.Gone:return o.Status==410
 case crawlrun.Missing:return o.Status==404
 case crawlrun.NotModified:return o.Status==304
 case crawlrun.BudgetDeferred,crawlrun.PacingDeferred:return o.Status==0
 case crawlrun.Retry:return o.Status==0||o.Status>=100&&o.Status<=599
 default:return false
 }
}
