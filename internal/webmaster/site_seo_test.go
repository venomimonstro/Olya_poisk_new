package webmaster

import "testing"

func TestSiteSEOValid(t *testing.T){
 base:=SiteSEO{Scanned:2000,Truncated:true,Eligible:100,MissingTitle:20,MissingDescription:30,MissingHeadings:40,TitleGroups:2,TitleDuplicates:5,DescriptionGroups:1,DescriptionDuplicates:2,BodyGroups:3,BodyDuplicates:10}
 if !base.Valid()||!(SiteSEO{}).Valid(){t.Fatal("valid report rejected")}
 for _,tc:=range []struct{name string;change func(*SiteSEO)}{
 {"overflow",func(a *SiteSEO){a.Scanned=2001}},
 {"truncated",func(a *SiteSEO){a.Scanned=1999}},
 {"eligible",func(a *SiteSEO){a.Eligible=2001}},
 {"missing",func(a *SiteSEO){a.MissingTitle=101}},
 {"negative",func(a *SiteSEO){a.MissingHeadings=-1}},
 {"group",func(a *SiteSEO){a.TitleGroups=3}},
 {"empty group",func(a *SiteSEO){a.BodyGroups=0}},
 {"too many",func(a *SiteSEO){a.DescriptionDuplicates=71}},
 }{t.Run(tc.name,func(t *testing.T){a:=base;tc.change(&a);if a.Valid(){t.Fatal(a)}})}
}
