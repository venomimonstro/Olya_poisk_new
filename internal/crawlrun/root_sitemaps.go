package crawlrun

import "net/url"

// A robots-advertised sitemap is an independent discovery hint, not
// permission to index the page which carried the crawl result.
// Only an unambiguous, completed non-content root observation qualifies.
func RootSitemapEligible(l Lease,o Observation,outcome Outcome)bool{
 if l.SitemapDepth!=0||o.URL!=l.URL||len(o.Sitemaps)==0||len(o.Sitemaps)>64{return false}
 u,e:=url.Parse(l.URL);if e!=nil||u.Path!="/"||u.RawQuery!=""||u.ForceQuery||u.Fragment!=""{return false}
 switch outcome{
 case Denied:return o.Outcome==Denied&&o.Status==0
 case Missing:return o.Outcome==Missing&&o.Status==404
 case Gone:return o.Outcome==Gone&&o.Status==410
 case Restricted:return (o.Outcome==Restricted||o.Outcome==Candidate)&&(o.Status==200||o.Status==304)
 case NotModified:return o.Outcome==NotModified&&o.Status==304
 default:return false
 }
}
