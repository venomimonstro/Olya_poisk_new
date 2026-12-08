package sourceadmin
import("crypto/sha256";"encoding/hex";"encoding/json";"fmt";"strings";"testing";"time")
func TestArchivePlan(t *testing.T){
 now:=time.Date(2026,12,8,0,0,0,0,time.UTC)
 row:=func(u,stamp,status string)string{
  raw,_:=json.Marshal(cdxRow{Capture:Capture{URL:u,Timestamp:stamp,Filename:"crawl-data/CC-MAIN-2026-48/segments/123.45/warc/CC-MAIN-example.warc.gz",Offset:"123",Length:"1000",Digest:strings.Repeat("A",32)},Status:status,MIME:"text/html"})
  return string(raw)
 }
 raw:=strings.Join([]string{row("https://example.org/a","20261201000000","200"),row("https://example.org/a","20261207000000","200"),row("https://other.org/a","20261207000000","200"),row("https://example.org/admin/x","20261207000000","200"),row("https://example.org/a.json","20261207000000","200"),row("https://example.org/stale","20260101000000","200"),row("https://example.org/failed","20261207000000","404")},"\n")
 got,e:=ParseCDX(strings.NewReader(raw),"https://example.org",now);sum:=sha256.Sum256([]byte(raw))
 if e!=nil||got.Read!=7||got.Skipped!=6||len(got.Captures)!=1||got.Captures[0].Timestamp!="20261207000000"||got.SHA256!=hex.EncodeToString(sum[:]){t.Fatal(got,e)}
 if _,e=ParseCDX(strings.NewReader(raw+"\n{"),"https://example.org",now);e==nil{t.Fatal("malformed input accepted")}
 var many []string;for i:=0;i<21;i++{many=append(many,row(fmt.Sprintf("https://example.org/p%d",i),"20261207000000","200"))}
 if _,e=ParseCDX(strings.NewReader(strings.Join(many,"\n")),"https://example.org",now);e==nil{t.Fatal("oversized batch accepted")}
}
