//go:build linux && cgo && olyzstd

package contentcodec
import("bytes";"testing")
func TestFrames(t *testing.T){
 for _,level:=range []int{1,3,6}{c,e:=New(level);if e!=nil{t.Fatal(e)};raw:=bytes.Repeat([]byte("abcd"),MaxRaw/4);frame,e:=c.Encode(raw);if e!=nil{t.Fatal(e)};got,e:=c.Decode(frame,len(raw));if e!=nil||!bytes.Equal(got,raw){t.Fatal(e)};if _,e=c.Decode(frame,len(raw)-1);e==nil{t.Fatal("wrong size")};if _,e=c.Decode(append(append([]byte(nil),frame...),frame...),len(raw));e==nil{t.Fatal("concatenated frame")}}
}
