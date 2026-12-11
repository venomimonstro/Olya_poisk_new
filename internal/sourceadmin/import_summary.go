package sourceadmin

import ("fmt";"strings")

// Summary is independent of the number of returned domain rows.
type ImportSummary struct{
 Processed int `json:"processed"`
 Created int `json:"created"`
 Existing int `json:"existing"`
 Queued int `json:"queued"`
 Deferred int `json:"deferred"`
 Blocked int `json:"blocked"`
 Other int `json:"other"`
}
func summarizeImport(rows []Imported,bulk []BulkResult)ImportSummary{
 s:=ImportSummary{Processed:len(rows)}
 for _,v:=range rows{if v.Created{s.Created++}else{s.Existing++}}
 for _,v:=range bulk{
  switch{
  case strings.Contains(v.Status,"локальный стоп-лист"):s.Blocked++
  case strings.Contains(v.Status,"в очереди"):s.Queued++
  case strings.Contains(v.Status,"очередь заполнена")||strings.Contains(v.Status,"лимит заполнены"):s.Deferred++
  default:s.Other++
  }
 }
 return s
}
func(s ImportSummary)Message()string{return fmt.Sprintf("Обработано: %d · новых: %d · существующих: %d · в очереди: %d · отложено: %d · стоп-лист: %d · прочие: %d.",s.Processed,s.Created,s.Existing,s.Queued,s.Deferred,s.Blocked,s.Other)}
