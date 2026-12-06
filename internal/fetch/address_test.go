package fetch

import (
 "net/netip"
 "testing"
)
func TestPublicAddress(t *testing.T){
 for _,s:=range []string{"127.0.0.1","::1","::ffff:127.0.0.1","10.0.0.1","169.254.169.254","100.64.0.1","192.0.2.1","198.18.0.1","240.0.0.1","fc00::1","fe80::1","64:ff9b::a00:1","2002:7f00:1::","2001:db8::1"}{
 if PublicAddress(netip.MustParseAddr(s),nil){t.Fatalf("allowed %s",s)}
 }
 for _,s:=range []string{"8.8.8.8","2606:4700:4700::1111","::ffff:8.8.8.8"}{if !PublicAddress(netip.MustParseAddr(s),nil){t.Fatalf("rejected %s",s)}}
 if PublicAddress(netip.MustParseAddr("8.8.8.8"),[]netip.Prefix{netip.MustParsePrefix("8.8.8.0/24")}){t.Fatal("own network allowed")}
 if AllAnswersAllowed([]netip.Addr{netip.MustParseAddr("8.8.8.8"),netip.MustParseAddr("127.0.0.1")},nil){t.Fatal("mixed DNS allowed")}
 if AllAnswersAllowed(nil,nil){t.Fatal("empty DNS allowed")}
}
