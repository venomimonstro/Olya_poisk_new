package document
import("strings";"testing")
func TestContentProfile(t *testing.T){
 p,e:=Prepare(Input{Title:"Товар",Body:strings.Repeat("характеристика модель товар цена ",35),SchemaTypes:SchemaProduct})
 if e!=nil||!p.Profile.Valid()||p.Profile.Kind!="product"||p.Profile.Language!="cyrillic"||p.Profile.Flags&QualityRepetitive==0{t.Fatal(p.Profile,e)}
 p,e=Prepare(Input{Title:"Text",Body:"A short English text for testing",SchemaTypes:SchemaProduct|SchemaArticle})
 if e!=nil||p.Profile.Kind!="unknown"||p.Profile.Language!="latin"||p.Profile.Flags&QualityShort==0{t.Fatal(p.Profile,e)}
}
