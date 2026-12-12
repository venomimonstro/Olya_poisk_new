package olychat
import("context";"fmt";"time";"github.com/venomimonstro/Olya_poisk_new/internal/ai")
type modelChoice struct{ID,Label string;Selected bool}
func modelChoices(rows []ai.ModelPrice,current string,inherit bool)[]modelChoice{
 out:=make([]modelChoice,0,len(rows)+1)
 if inherit{out=append(out,modelChoice{"","Как FREE",current==""})}else if current==""{out=append(out,modelChoice{"","Выберите модель",true})}
 found:=false
 for _,m:=range rows{if m.ID==current{found=true};out=append(out,modelChoice{m.ID,m.Name+" · "+m.ID+" · "+m.Estimate,m.ID==current})}
 if current!=""&&!found{out=append([]modelChoice{{current,current+" (сохранена, нет в текущем каталоге)",true}},out...)}
 return out
}
func(a *App) models(ctx context.Context,force bool)([]ai.ModelPrice,string){
 a.catalogMu.Lock();defer a.catalogMu.Unlock()
 now:=time.Now()
 if !force&&len(a.catalogRows)>0&&now.Sub(a.catalogAt)<5*time.Minute{return a.catalogRows,fmt.Sprintf("Моделей: %d · обновлено %s UTC",len(a.catalogRows),a.catalogAt.UTC().Format("02.01.2006 15:04"))}
 child,stop:=context.WithTimeout(ctx,8*time.Second);defer stop()
 rows,e:=ai.PublicCatalog(child)
 if e!=nil{
  if len(a.catalogRows)>0{return a.catalogRows,"Связь с каталогом недоступна. Показана последняя успешная загрузка; цены могут измениться."}
  return nil,"Каталог недоступен. Нажмите «Обновить список». Сохранённые модели не изменены."
 }
 a.catalogRows=rows;a.catalogAt=now
 return rows,fmt.Sprintf("Моделей: %d · обновлено %s UTC",len(rows),now.UTC().Format("02.01.2006 15:04"))
}
