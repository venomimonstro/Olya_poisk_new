package search

import("context";"strings";"testing";"errors";"github.com/venomimonstro/Olya_poisk_new/internal/document")
func digestChar(c string)string{return strings.Repeat(c,64)}
func duplicateFixture(id,site int64,hash string) (Hit,DuplicateSignal){
 h:=qualityHit(id,site)
 return h,DuplicateSignal{OriginID:site,BodyHash:digestChar("a"),MetadataHash:digestChar("b"),URLHash:digestChar(hash),Tokens:150,Kind:"article",Schema:document.SchemaArticle,SimHash:7}
}
func TestDuplicateCanonicalAndProtectedEntities(t *testing.T){
 a,x:=duplicateFixture(1,1,"1");b,y:=duplicateFixture(2,1,"2");c,z:=duplicateFixture(3,2,"3")
 x.CanonicalHash=y.URLHash
 candidates:=[]scored{{a,1},{b,.9},{c,.8}}
 signals:=map[Revision]DuplicateSignal{{DocumentID:a.DocumentID,RevisionID:a.RevisionID}:x,{DocumentID:b.DocumentID,RevisionID:b.RevisionID}:y,{DocumentID:c.DocumentID,RevisionID:c.RevisionID}:z}
 got:=collapseDuplicates(append([]scored(nil),candidates...),signals)
 if len(got)!=2||got[0].hit!=b||got[1].hit!=c{t.Fatal(got)}
 for _,schema:=range []int{document.SchemaProduct,document.SchemaService,document.SchemaOrganization,document.SchemaLocalBusiness}{
  x.Schema=schema;y.Schema=schema
  signals[Revision{DocumentID:a.DocumentID,RevisionID:a.RevisionID}]=x;signals[Revision{DocumentID:b.DocumentID,RevisionID:b.RevisionID}]=y
  if got=collapseDuplicates(append([]scored(nil),candidates...),signals);len(got)!=3{t.Fatal(schema,got)}
 }
}
func TestDuplicateNearIsSoftAndDifferentMetadataProtected(t *testing.T){
 a,x:=duplicateFixture(1,1,"1");b,y:=duplicateFixture(2,1,"2")
 r:=Revision{DocumentID:b.DocumentID,RevisionID:b.RevisionID}
 signals:=map[Revision]DuplicateSignal{{DocumentID:a.DocumentID,RevisionID:a.RevisionID}:x,r:y}
 in:=[]scored{{a,1},{b,.99}}
 y.BodyHash=digestChar("c");y.SimHash=6;signals[r]=y
 got:=collapseDuplicates(append([]scored(nil),in...),signals)
 if len(got)!=2||got[1].score>=.99{t.Fatal(got)}
 y.BodyHash=x.BodyHash;y.MetadataHash=digestChar("d");signals[r]=y
 got=collapseDuplicates(append([]scored(nil),in...),signals)
 if len(got)!=2||got[1].score!=.99{t.Fatal(got)}
}
type duplicateFunc func(context.Context,[]Revision)(map[Revision]DuplicateSignal,error)
func(f duplicateFunc)LoadDuplicates(c context.Context,r []Revision)(map[Revision]DuplicateSignal,error){return f(c,r)}
func TestDuplicateWindowRealSearchAndFallback(t *testing.T){
 a,x:=duplicateFixture(1,1,"1");b,y:=duplicateFixture(2,1,"2")
 x.CanonicalHash=y.URLHash
 e,_:=New(backendFunc(func(context.Context,[]Term,[]Term,string,int)([]Hit,error){return []Hit{a,b},nil}),rankRegistry(t,a,b),1)
 failed:=false
 e.SetDuplicateSource(duplicateFunc(func(context.Context,[]Revision)(map[Revision]DuplicateSignal,error){
  if failed{return nil,errors.New("unavailable")}
  return map[Revision]DuplicateSignal{{DocumentID:a.DocumentID,RevisionID:a.RevisionID}:x,{DocumentID:b.DocumentID,RevisionID:b.RevisionID}:y},nil
 }))
 p,err:=e.SearchPage(context.Background(),"ремонт",1);if err!=nil||len(p.Hits)!=1||p.Hits[0]!=b{t.Fatal(p,err)}
 failed=true;p,err=e.SearchPage(context.Background(),"ремонт",1);if err!=nil||len(p.Hits)!=2{t.Fatal(p,err)}
}

func TestConflictingCanonicalAndUnknownCopies(t *testing.T){
 a,x:=duplicateFixture(1,1,"1");b,y:=duplicateFixture(2,1,"2")
 ar:=Revision{DocumentID:a.DocumentID,RevisionID:a.RevisionID};br:=Revision{DocumentID:b.DocumentID,RevisionID:b.RevisionID}
 x.CanonicalHash=x.URLHash;y.CanonicalHash=y.URLHash
 in:=[]scored{{a,1},{b,.9}}
 data:=map[Revision]DuplicateSignal{ar:x,br:y}
 got:=collapseDuplicates(append([]scored(nil),in...),data)
 if len(got)!=2||got[1].score!=.9{t.Fatal("different canonical pages collapsed or demoted",got)}
 x.Kind="unknown";y.Kind="unknown";x.Schema=0;y.Schema=0;x.CanonicalHash="";y.CanonicalHash=""
 data[ar]=x;data[br]=y
 got=collapseDuplicates(append([]scored(nil),in...),data)
 if len(got)!=2||got[1].score>=.9{t.Fatal("unverified copies must be softly demoted",got)}
 x.CanonicalHash=y.URLHash;data[ar]=x
 got=collapseDuplicates(append([]scored(nil),in...),data)
 if len(got)!=1||got[0].hit!=b{t.Fatal("verified representative not chosen",got)}
}
