package sourceadmin
import "context"

type StructuredFacts struct{
 URL,Product,Brand,Model,Price,Currency,Availability,Organization,Address,Service,Published string
}
type FactsBackend interface{StructuredFacts(context.Context,int64)([]StructuredFacts,error)}
func(s Store) StructuredFacts(ctx context.Context,id int64)([]StructuredFacts,error){
 if s.DB==nil||id<1{return nil,ErrInvalid}
 rows,e:=s.DB.QueryContext(ctx,"SELECT url,product,brand,model,price,currency,availability,organization,address,service,published FROM crawl.source_structured_facts($1)",id)
 if e!=nil{return nil,e};defer rows.Close()
 var out []StructuredFacts
 for rows.Next(){var v StructuredFacts
  if e=rows.Scan(&v.URL,&v.Product,&v.Brand,&v.Model,&v.Price,&v.Currency,&v.Availability,&v.Organization,&v.Address,&v.Service,&v.Published);e!=nil{return nil,e}
  if len(out)>=50||v.URL==""||len(v.URL)>4096{return nil,ErrInvalid}
  switch v.Availability{case "yes":v.Availability="В наличии";case "no":v.Availability="Нет в наличии";case "":default:return nil,ErrInvalid}
  out=append(out,v)
 }
 return out,rows.Err()
}
