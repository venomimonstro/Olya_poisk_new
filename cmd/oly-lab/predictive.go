package main
import("context";"encoding/json";"errors";"os";"github.com/venomimonstro/Olya_poisk_new/internal/prediction")
func predictiveReplay(ctx context.Context,path string,budget int)error{
 traces:=make([]prediction.Trace,0,1000)
 e:=readLines(path,1000,func(t prediction.Trace)error{
  if e:=ctx.Err();e!=nil{return e};if len(t.Versions)<30||len(t.Versions)>366{return errors.New("invalid dense trace")};traces=append(traces,t);return nil
 });if e!=nil{return e}
 report,e:=prediction.Replay(ctx,traces,budget);if e!=nil{return e}
 return json.NewEncoder(os.Stdout).Encode(map[string]any{"report":report,"daily_resolution":true,"production_approved":false,"excludes_robots_network_and_discovery":true})
}
