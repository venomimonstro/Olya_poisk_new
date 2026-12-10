package sourceadmin

import "context"

type SitePassport struct{
 Sample,Profiled,Unique,Warnings,Products,Articles,Services,Unknown int64
 CMS,Script string
 AvgTokens int64
}
type PassportBackend interface{Passport(context.Context,int64)(SitePassport,error)}
func(s Store) Passport(ctx context.Context,id int64)(SitePassport,error){
 var p SitePassport
 if s.DB==nil||id<1{return p,ErrInvalid}
 e:=s.DB.QueryRowContext(ctx,"SELECT sample_count,profiled_count,unique_content,quality_warnings,product_count,article_count,service_count,unknown_count,cms,script_group,avg_tokens FROM crawl.site_passport($1)",id).Scan(&p.Sample,&p.Profiled,&p.Unique,&p.Warnings,&p.Products,&p.Articles,&p.Services,&p.Unknown,&p.CMS,&p.Script,&p.AvgTokens)
 if e!=nil{return SitePassport{},e}
 if p.Sample<0||p.Sample>50||p.Profiled<0||p.Profiled>p.Sample||p.Unique<0||p.Unique>p.Sample||p.Warnings<0||p.Warnings>p.Profiled||p.AvgTokens<0{return SitePassport{},ErrInvalid}
 return p,nil
}
