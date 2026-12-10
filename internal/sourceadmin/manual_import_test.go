package sourceadmin
import("context";"testing")
func TestManualImportActivatesOnlyNewSources(t *testing.T){
 s:=&bulkStub{sources:[]Source{{ID:1,Origin:"https://zr.ru",PolicyVersion:1},{ID:2,Origin:"https://example.org",PolicyVersion:1}}}
 rows:=[]Imported{{ID:1,Origin:"https://zr.ru",Created:false},{ID:2,Origin:"https://example.org",Created:true}}
 out:=activateImported(context.Background(),s,rows,100,"reviewed by operator")
 if len(out)!=1||out[0].ID!=2||s.calls!=2{t.Fatal(out,s.calls)}
}
