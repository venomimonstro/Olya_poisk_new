package sitemap
import("context";"testing";"strings";"fmt")
func TestProductFeed(t *testing.T){
 body:=[]byte(`<?xml version="1.0" encoding="UTF-8"?><!DOCTYPE yml_catalog SYSTEM "shops.dtd"><yml_catalog><shop><offers>
 <offer id="1" available="true"><url>https://example.org/cars/bmw-x5</url><name>BMW X5</name><price>1234567.50</price><currencyId>RUR</currencyId><picture>https://example.org/image.jpg</picture></offer>
 <offer id="2" available="false"><url>https://example.org/cars/bmw-x3</url><vendor>BMW</vendor><model>X3</model></offer>
 <offer id="3"><url>https://external.org/bad</url><name>External</name></offer>
 </offers></shop></yml_catalog>`)
 p,e:=Plan(context.Background(),"https://example.org/products.yml",1,body)
 if e!=nil||!p.ProductFeed||p.Entries!=3||len(p.Offers)!=2||len(p.Pages)!=1||p.Offers[0].Price!="1234567.50"||p.Offers[0].Currency!="RUB"||p.Offers[1].Availability!="no"||!p.Partial{t.Fatal(p,e)}
 for _,bad:=range []string{"<yml_catalog><shop><offers>","<!DOCTYPE yml_catalog [<!ENTITY x SYSTEM 'file:///etc/passwd'>]><yml_catalog><shop><offers/></shop></yml_catalog>","<yml_catalog><shop><offers/></shop></yml_catalog><x/>"}{
  if p,e:=Plan(context.Background(),"https://example.org/products.yml",1,[]byte(bad));e==nil||len(p.Offers)!=0{t.Fatal(p,e)}
 }
}
func TestProductFeedBound(t *testing.T){
 var b strings.Builder;b.WriteString("<yml_catalog><shop><offers>")
 for i:=0;i<100;i++{fmt.Fprintf(&b,"<offer><url>https://example.org/catalog/%d</url><name>Товар %d</name></offer>",i,i)}
 b.WriteString("</offers></shop></yml_catalog>")
 p,e:=Plan(context.Background(),"https://example.org/products.xml",1,[]byte(b.String()))
 if e!=nil||len(p.Offers)!=100||len(p.Pages)!=32||!p.Partial{t.Fatal(p,e)}
}
