package siterank

import("context";"testing";"time")
func TestRegistrableGroups(t *testing.T){
 s:=Snapshot{ObservedAt:time.Now(),Origins:[]OriginNode{{1,"https://a.example.com",100},{2,"https://b.example.com",100},{3,"https://independent.org",100},{4,"https://alice.github.io",100},{5,"https://bob.github.io",100}},Edges:[]Edge{{1,2},{2,1},{1,3},{2,3},{4,3},{5,3}}}
 r,e:=Evaluate(context.Background(),s)
 if e!=nil||r.Hosts!=5||r.Groups!=4||r.Edges!=3||len(r.Scores)!=5||r.Scores[2].Inlinks!=3||r.Scores[0].Authority!=r.Scores[1].Authority{t.Fatal(r,e)}
 p,e:=RankingDocument(r);if e!=nil||len(p.Scores)!=5{t.Fatal(p,e)}
}
