package websearch

import "github.com/venomimonstro/Olya_poisk_new/internal/search"

type pageLink struct{Number int; URL string; Current bool}
func pageLinks(q,region string,products bool,current,total int)[]pageLink{
 if total<2||total>search.MaxPages||q==""{return nil}
 out:=make([]pageLink,0,total)
 for n:=1;n<=total;n++{
  u:=regionalPageURL(q,n,region);if products{u=productPageURL(q,n,region)}
  out=append(out,pageLink{n,u,n==current})
 }
 return out
}
