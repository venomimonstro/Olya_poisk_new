package maps
import("math";"testing")
func TestGeoFilter(t *testing.T){
 f:=Filter{Latitude:55.75,Longitude:37.62,RadiusMeters:5000,Category:"auto",Limit:20}
 if !f.Valid(){t.Fatal("valid filter")}
 for _,bad:=range []Filter{{Latitude:math.NaN(),RadiusMeters:100,Category:"auto",Limit:1},{Latitude:91,RadiusMeters:100,Category:"auto",Limit:1},{RadiusMeters:50001,Category:"auto",Limit:1},{RadiusMeters:100,Limit:1},{RadiusMeters:100,Category:"a' OR true",Limit:1}}{if bad.Valid(){t.Fatal(bad)}}
}
