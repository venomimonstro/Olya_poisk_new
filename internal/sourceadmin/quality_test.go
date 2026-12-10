package sourceadmin
import("context";"testing")
func TestQualityLabels(t *testing.T){
 for _,s:=range []string{"parked_domain","soft_404","placeholder"}{if qualityLabel(s)==""{t.Fatal(s)}}
 if qualityLabel("untrusted")!=""{t.Fatal("unknown reason")}
 if _,e:=(Store{}).QualityRejections(context.Background(),0);e!=ErrInvalid{t.Fatal(e)}
}
