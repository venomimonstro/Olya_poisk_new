package crawlpolicy
import "testing"
func TestRobotsHTTP(t *testing.T){
 for _,s:=range []int{0,301,401,403,429,500,503}{if RobotsHTTP(s)!=RobotsPause{t.Fatal(s)}}
 if RobotsHTTP(200)!=RobotsParse||RobotsHTTP(404)!=RobotsAbsent||RobotsHTTP(410)!=RobotsAbsent{t.Fatal("status")}
}
