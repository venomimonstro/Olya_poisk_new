package ai

import (
 "context"
 "encoding/json"
 "errors"
 "io"
 "strings"
 "time"
 "unicode/utf8"

 "github.com/venomimonstro/Olya_poisk_new/internal/search"
 "github.com/venomimonstro/Olya_poisk_new/internal/publication"
)
type Searcher interface{Search(context.Context,string)([]search.Hit,error)}
type Checker interface{Check([]publication.RevisionRef)([]bool,error)}
type Excerpt struct{Title,URL,Quote string}
type Answer struct{Excerpts []Excerpt;Insufficient bool}
type Service struct{Search Searcher;Policy Checker;Budget Budget;Provider Provider}
type source struct{ID int `json:"id"`;Text string `json:"text"`}
type selection struct{ID int `json:"id"`;Quote string `json:"quote"`}

func validateSelection(raw string,hits []search.Hit)([]selection,error){
 if len(raw)==0||len(raw)>8192{return nil,errors.New("invalid AI selection")}
 var reply struct{Excerpts []selection `json:"excerpts"`}
 d:=json.NewDecoder(strings.NewReader(raw));d.DisallowUnknownFields();var extra any
 if d.Decode(&reply)!=nil||d.Decode(&extra)!=io.EOF||reply.Excerpts==nil||len(reply.Excerpts)>6{return nil,errors.New("invalid AI selection")}
 seen:=map[int]bool{}
 for _,s:=range reply.Excerpts{
  if s.ID<1||s.ID>len(hits)||seen[s.ID]||len(s.Quote)<20||len(s.Quote)>600||!utf8.ValidString(s.Quote)||!strings.Contains(hits[s.ID-1].Snippet,s.Quote){return nil,errors.New("unverified AI quotation")}
  seen[s.ID]=true
 }
 return reply.Excerpts,nil
}

// AnswerExtractive never renders a model-generated factual claim as verified.
// It selects verbatim excerpts from currently visible search snippets only.
func(s Service) AnswerExtractive(ctx context.Context,query string)(Answer,error){
 if s.Search==nil||s.Policy==nil||s.Budget==nil||s.Provider==nil{return Answer{},ErrBudget}
 hits,e:=s.Search.Search(ctx,query);if e!=nil{return Answer{},e}
 chosen:=make([]search.Hit,0,6);sites:=map[int64]bool{}
 for _,h:=range hits{
  if h.SiteID<=0||sites[h.SiteID]||len(h.Snippet)<20||len(h.Snippet)>2048{continue}
  sites[h.SiteID]=true;chosen=append(chosen,h);if len(chosen)==6{break}
 }
 if len(chosen)<2{return Answer{Insufficient:true},nil}
 refs:=make([]publication.RevisionRef,len(chosen));sources:=make([]source,len(chosen))
 for i,h:=range chosen{refs[i]=publication.RevisionRef{DocumentID:h.DocumentID,RevisionID:h.RevisionID};sources[i]=source{i+1,h.Snippet}}
 allowed,e:=s.Policy.Check(refs);if e!=nil||len(allowed)!=len(refs){return Answer{},errors.New("source policy unavailable")}
 for _,ok:=range allowed{if !ok{return Answer{Insufficient:true},nil}}
 prompt,e:=json.Marshal(map[string]any{"question":query,"sources":sources});if e!=nil||len(prompt)>20000{return Answer{},errors.New("AI prompt limit")}
 reservation,e:=s.Budget.Reserve(ctx);if e!=nil{return Answer{},e}
 response,e:=s.Provider.Complete(ctx,string(prompt))
 // Accounting must survive request cancellation; no detached worker.
 accounting,cancel:=context.WithTimeout(context.Background(),3*time.Second);defer cancel()
 if e!=nil{return Answer{},errors.Join(e,s.Budget.Unknown(accounting,reservation))}
 if e=s.Budget.Settle(accounting,reservation,response.CostMicro);e!=nil{return Answer{},e}
 if ctx.Err()!=nil{return Answer{},ctx.Err()}
 selected,e:=validateSelection(response.Text,chosen);if e!=nil{return Answer{Insufficient:true},nil}
 allowed,e=s.Policy.Check(refs);if e!=nil||len(allowed)!=len(refs){return Answer{},errors.New("source policy unavailable")}
 out:=Answer{Excerpts:make([]Excerpt,0,len(selected))}
 for _,x:=range selected{if !allowed[x.ID-1]{continue};h:=chosen[x.ID-1];out.Excerpts=append(out.Excerpts,Excerpt{h.Title,h.URL,x.Quote})}
 if len(out.Excerpts)<2{return Answer{Insufficient:true},nil};return out,nil
}
