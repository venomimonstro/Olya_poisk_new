package crawlpolicy
import("testing";"net/url";"strings")
func TestRobotsRules(t *testing.T){
 r,e:=ParseRobots([]byte("User-agent: *\nDisallow: /\nUser-agent: OLYBot\nDisallow: /private\nAllow: /private/public\nDisallow: /*.pdf$\nDisallow: /q?x=1\nDisallow: /encoded%2Fpath\nUser-agent: olybot\nDisallow: /other\nDisallow: /%D1%82\n"),"OLYBot")
 if e!=nil{t.Fatal(e)}
 for path,want:=range map[string]bool{"/":true,"/private":false,"/private/public":true,"/a.pdf":false,"/a.pdf?x=1":true,"/q?x=1":false,"/encoded/path":true,"/encoded%2fpath":false,"/other":false,"/т":false}{
  u,e:=url.Parse("https://example.com"+path);if e!=nil{t.Fatal(e)}
  got,e:=r.Allowed(u);if e!=nil||got!=want{t.Fatalf("%s: %v %v",path,got,e)}
 }
}
func TestRobotsFallbackAndLimits(t *testing.T){
 r,e:=ParseRobots([]byte("User-agent: *\nDisallow: /x\nAllow: /x\n"),"OLYBot");if e!=nil{t.Fatal(e)}
 u,_:=url.Parse("https://example.com/x");if a,e:=r.Allowed(u);e!=nil||!a{t.Fatal(a,e)}
 if _,e:=ParseRobots([]byte(strings.Repeat("x",MaxRobotsBytes+1)),"OLYBot");e==nil{t.Fatal("oversized input")}
}
