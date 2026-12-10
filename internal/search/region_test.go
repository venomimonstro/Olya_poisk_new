package search
import("context";"testing")
func TestSelectedRegionBoost(t *testing.T){p,_:=Parse("ремонт");ctx:=WithRegion(context.Background(),"Москва");if regionalBoost(ctx,p,Presentation{Region:"Москва"})<=regionalBoost(ctx,p,Presentation{Region:"Казань"}){t.Fatal("region boost")};if regionalBoost(WithRegion(ctx,"Россия"),p,Presentation{Region:"Москва"})!=1{t.Fatal("national search")}}
