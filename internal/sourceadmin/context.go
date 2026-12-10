package sourceadmin

import "context"

type SourceContext struct{Category,Region string; Sample int64}
type PageContext struct{URL,Title,Category,Region string}
type ContextBackend interface{
 Contexts(context.Context,[]int64)(map[int64]SourceContext,error)
 PageContexts(context.Context,int64)([]PageContext,error)
}
func(s Store) Contexts(ctx context.Context,ids []int64)(map[int64]SourceContext,error){
 if s.DB==nil||len(ids)<1||len(ids)>200{return nil,ErrInvalid}
 rows,e:=s.DB.QueryContext(ctx,"SELECT origin_id,category,crawl.site_region(origin_id),sample_count FROM crawl.source_contexts($1::bigint[])",ids);if e!=nil{return nil,e};defer rows.Close()
 out:=map[int64]SourceContext{}
 for rows.Next(){var id int64;var v SourceContext;if e=rows.Scan(&id,&v.Category,&v.Region,&v.Sample);e!=nil{return nil,e};out[id]=v}
 return out,rows.Err()
}
func(s Store) PageContexts(ctx context.Context,id int64)([]PageContext,error){
 if s.DB==nil||id<1{return nil,ErrInvalid}
 rows,e:=s.DB.QueryContext(ctx,"SELECT url,title,category,region FROM crawl.page_contexts($1)",id);if e!=nil{return nil,e};defer rows.Close()
 var out []PageContext
 for rows.Next(){var v PageContext;if e=rows.Scan(&v.URL,&v.Title,&v.Category,&v.Region);e!=nil{return nil,e};out=append(out,v)}
 return out,rows.Err()
}
