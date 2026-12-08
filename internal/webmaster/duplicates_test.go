package webmaster
import("context";"database/sql";"database/sql/driver";"errors";"fmt";"testing";"github.com/venomimonstro/Olya_poisk_new/internal/identity")
func TestDuplicates(t *testing.T){
 session,digest,e:=identity.NewSession();if e!=nil{t.Fatal(e)}
 var data [][]driver.Value
 calls:=0
 db:=sql.OpenDB(reportConnector{func(q string,args []driver.NamedValue)(driver.Rows,error){
 calls++
 if q!="SELECT url,same_title,same_description,same_body,near_body FROM workspace.seo_duplicates_v2($1,$2::uuid,$3::uuid,$4)"||len(args)!=4||string(args[0].Value.([]byte))!=string(digest[:])||args[1].Value!=reportProject||args[2].Value!=reportProperty||args[3].Value!="https://example.org/a"{t.Fatal(q,args)}
 return &reportRows{columns:[]string{"url","same_title","same_description","same_body","near_body"},values:data},nil
 }});defer db.Close()
 s:=Store{DB:db};ctx:=context.Background()
 if _,e=s.Duplicates(ctx,"bad",reportProject,reportProperty,"https://example.org/a");!errors.Is(e,ErrProof)||calls!=0{t.Fatal(e,calls)}
 run:=func()(DuplicateReport,error){return s.Duplicates(ctx,session,reportProject,reportProperty,"https://EXAMPLE.org:443/a")}
 data=[][]driver.Value{{"https://example.org/b",true,false,true,false}}
 got,e:=run();if e!=nil||len(got.Matches)!=1||!got.Matches[0].SameBody||got.More{t.Fatal(got,e)}
 data=[][]driver.Value{{"https://example.org/similar",false,false,false,true}}
 got,e=run();if e!=nil||len(got.Matches)!=1||!got.Matches[0].NearBody||got.Matches[0].SameBody{t.Fatal(got,e)}
 for _,row:=range [][]driver.Value{{"https://foreign.example/b",true,false,false,false},{"https://example.org/a",true,false,false,false},{"https://example.org/b",false,false,false,false}}{
 data=[][]driver.Value{row};if got,e=run();!errors.Is(e,ErrProof)||got.URL!=""{t.Fatal(got,e)}
 }
 data=nil;for i:=0;i<51;i++{data=append(data,[]driver.Value{fmt.Sprintf("https://example.org/p%d",i),true,false,false,false})}
 got,e=run();if e!=nil||len(got.Matches)!=50||!got.More{t.Fatal(got,e)}
 data=append(data,[]driver.Value{"https://example.org/overflow",true,false,false,false})
 if _,e=run();!errors.Is(e,ErrProof){t.Fatal(e)}
}
