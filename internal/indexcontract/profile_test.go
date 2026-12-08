package indexcontract
import "testing"
func TestServingContract(t *testing.T){
 a:=ManticoreV1();if e:=RequireServing(a,a);e!=nil{t.Fatal(e)}
 for _,mutate:=range []func(*Capabilities){
  func(c *Capabilities){c.Version=2},func(c *Capabilities){c.Engine="pisa"},func(c *Capabilities){c.Analyzer="plain"},func(c *Capabilities){c.Phrases=false},func(c *Capabilities){c.Exclusions=false},
 }{b:=a;mutate(&b);if RequireServing(b,a)==nil{t.Fatal("incompatible read accepted")}}
 b:=a;b.VerifiedDelete=false;if RequireServing(a,b)==nil{t.Fatal("unverified delete accepted")}
}
