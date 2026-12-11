package sourceadmin

import (
 "context"
 "time"
)
type QualityRejection struct{URL,Reason string;Observed,NextCheck time.Time}
type QualityBackend interface{QualityRejections(context.Context,int64)([]QualityRejection,error)}
func qualityLabel(s string)string{
 switch s{
 case "parked_domain":return "Парковка / продажа домена"
 case "soft_404":return "Ошибка 404 при HTTP 200"
 case "unsafe_commercial":return "Карантин: нежелательные или мошеннические коммерческие предложения"
 case "doorway_spam":return "Карантин: выраженный повторяющийся поисковый спам"
 case "adult_media":return "Карантин: рекламный контент для взрослых"
 case "restricted_offer":return "Карантин: признаки запрещённого торгового предложения"
 case "placeholder":return "Техническая заглушка"
 }
 return ""
}
func(s Store) QualityRejections(ctx context.Context,id int64)([]QualityRejection,error){
 if s.DB==nil||id<1{return nil,ErrInvalid}
 rows,e:=s.DB.QueryContext(ctx,"SELECT url,reason,observed_at,next_check FROM crawl.source_quality_rejections($1)",id)
 if e!=nil{return nil,e};defer rows.Close()
 var out []QualityRejection
 for rows.Next(){var v QualityRejection;if e=rows.Scan(&v.URL,&v.Reason,&v.Observed,&v.NextCheck);e!=nil{return nil,e};v.Reason=qualityLabel(v.Reason);if v.Reason==""||len(out)>=50||v.URL==""||v.Observed.IsZero()||v.NextCheck.IsZero(){return nil,ErrInvalid};out=append(out,v)}
 return out,rows.Err()
}
