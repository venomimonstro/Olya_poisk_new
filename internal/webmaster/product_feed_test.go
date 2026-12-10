package webmaster
import "testing"
func TestProductFeedSubmission(t *testing.T){
 for _,path:=range []string{"/products.xml","/products.yml","/products.xml.gz","/products.yml.gz"}{if _,e:=submissionURL("https://example.org"+path,"product_feed");e!=nil{t.Fatal(path,e)}}
 for _,path:=range []string{"/products.json","/products.yml?token=x","/api/products.yml","/products.html"}{if _,e:=submissionURL("https://example.org"+path,"product_feed");e==nil{t.Fatal(path)}}
 if _,e:=submissionURL("https://example.org/products.yml","page");e==nil{t.Fatal("feed admitted as page")}
}
