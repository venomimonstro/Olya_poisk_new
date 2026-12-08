package sitemap

import("context";"testing";"time")
func TestRSSDiscovery(t *testing.T){
 body:=[]byte(`<rss version="2.0"><channel><item><link>https://example.org/article</link><enclosure url="https://example.org/file.mp3"/></item><item><link>https://other.org/article</link></item><item><link>/relative</link></item></channel></rss>`)
 got,e:=PlanAt(context.Background(),"https://example.org/feed.xml",1,body,time.Unix(1800000000,0))
 if e!=nil||len(got.Pages)!=1||got.Pages[0]!="https://example.org/article"||!got.Partial||len(got.Maps)!=0{t.Fatal(got,e)}
}
func TestAtomDiscovery(t *testing.T){
 body:=[]byte(`<feed xmlns="http://www.w3.org/2005/Atom"><entry><link rel="alternate" href="https://example.org/news"/><link rel="enclosure" href="https://example.org/a.mp4"/></entry></feed>`)
 got,e:=PlanAt(context.Background(),"https://example.org/feed.xml",1,body,time.Unix(1800000000,0))
 if e!=nil||len(got.Pages)!=1||got.Pages[0]!="https://example.org/news"{t.Fatal(got,e)}
}
func TestFeedMalformedRejected(t *testing.T){
 for _,body:=range []string{
 `<!DOCTYPE rss [<!ENTITY x SYSTEM "file:///etc/passwd">]><rss version="2.0"><channel/></rss>`,
 `<rss version="2.0"><channel><item><link>https://example.org/a</link><link>https://example.org/b</link></item></channel></rss>`,
 `<feed xmlns="http://www.w3.org/2005/Atom" xml:base="https://other.org"><entry/></feed>`,
 `<rss version="2.0"><channel><item><link>https://example.org/a</link></item></channel>`,
 }{
  got,e:=PlanAt(context.Background(),"https://example.org/feed.xml",1,[]byte(body),time.Unix(1800000000,0));if e==nil||len(got.Pages)>0{t.Fatal("invalid feed accepted",got,e)}
 }
}
