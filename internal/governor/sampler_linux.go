package governor

import(
 "context"
 "encoding/json"
 "errors"
 "io"
 "math"
 "net"
 "net/http"
 "os"
 "path/filepath"
 "strconv"
 "strings"
 "syscall"
 "time"
)

type counters struct{Requests,Busy,Unavailable uint64;Counts []uint64 `json:"latency_non_cumulative_counts"`;Bounds []string `json:"latency_upper_bounds"`;Scope string; Instance string}
type Sampler struct{url,token string;paths []string;client *http.Client;cpuTotal,cpuIdle uint64;search counters;previous time.Time}
func NewSampler(address,token string,paths []string)(*Sampler,error){
 host,port,e:=net.SplitHostPort(address)
 if e!=nil||host!="127.0.0.1"&&host!="::1"||port==""||len(token)<32||len(token)>128||strings.ContainsAny(token,"\r\n")||len(paths)<1||len(paths)>4{return nil,errors.New("invalid telemetry profile")}
 for _,p:=range paths{if !filepath.IsAbs(p)||filepath.Clean(p)!=p{return nil,errors.New("canonical disk path required")}}
 tr:=&http.Transport{Proxy:nil,DisableKeepAlives:true,MaxResponseHeaderBytes:8192,DialContext:(&net.Dialer{Timeout:time.Second}).DialContext}
 return &Sampler{url:"http://"+address+"/internal/search-stats",token:token,paths:append([]string(nil),paths...),client:&http.Client{Transport:tr,Timeout:2*time.Second,CheckRedirect:func(*http.Request,[]*http.Request)error{return http.ErrUseLastResponse}}},nil
}
func readBound(path string)(string,error){
 f,e:=os.Open(path);if e!=nil{return "",e};defer f.Close()
 b,e:=io.ReadAll(io.LimitReader(f,(64<<10)+1));if e!=nil||len(b)>64<<10{return "",errors.New("telemetry input limit")};return string(b),nil
}
func cpu(raw string)(total,idle uint64,e error){
 fields:=strings.Fields(strings.SplitN(raw,"\n",2)[0])
 if len(fields)<9||fields[0]!="cpu"{return 0,0,errors.New("cpu telemetry")}
 for i:=1;i<=8;i++{v,err:=strconv.ParseUint(fields[i],10,64);if err!=nil||math.MaxUint64-total<v{return 0,0,errors.New("cpu counter")};total+=v;if i==4||i==5{idle+=v}}
 return
}
func memory(raw string)(float64,error){
 var total,available uint64;seen:=map[string]bool{}
 for _,line:=range strings.Split(raw,"\n"){f:=strings.Fields(line);if len(f)==0{continue};if f[0]!="MemTotal:"&&f[0]!="MemAvailable:"{continue};if seen[f[0]]||len(f)!=3||f[2]!="kB"{return 0,errors.New("memory telemetry")};v,e:=strconv.ParseUint(f[1],10,64);if e!=nil{return 0,e};seen[f[0]]=true;if f[0]=="MemTotal:"{total=v}else{available=v}}
 if !seen["MemAvailable:"]||total==0||available>total{return 0,errors.New("memory counters")}
 return 1-float64(available)/float64(total),nil
}
func pressure(raw string)(float64,error){
 for _,line:=range strings.Split(raw,"\n"){f:=strings.Fields(line);if len(f)<2||f[0]!="some"{continue};if !strings.HasPrefix(f[1],"avg10="){break};v,e:=strconv.ParseFloat(strings.TrimPrefix(f[1],"avg10="),64);if e!=nil||math.IsNaN(v)||math.IsInf(v,0)||v<0||v>100{break};return v/100,nil}
 return 0,errors.New("IO pressure unavailable")
}
func(s *Sampler) searchRead(ctx context.Context)(counters,error){
 var out counters
 req,e:=http.NewRequestWithContext(ctx,"GET",s.url,nil);if e!=nil{return out,e};req.Header.Set("Authorization","Bearer "+s.token)
 resp,e:=s.client.Do(req);if e!=nil{return out,e};defer resp.Body.Close()
 raw,e:=io.ReadAll(io.LimitReader(resp.Body,8193));if e!=nil||len(raw)>8192||resp.StatusCode!=200||json.Unmarshal(raw,&out)!=nil||len(out.Counts)!=7||strings.Join(out.Bounds,",")!="25ms,50ms,100ms,200ms,300ms,500ms,over_500ms"||out.Scope!="process lifetime; GET /search only"||len(out.Instance)!=32{return counters{},errors.New("search stats invalid")}
 return out,nil
}
func searchDelta(a,b counters)(p95,errRate float64,e error){
 if a.Instance==""||a.Instance!=b.Instance||len(a.Counts)!=7||len(b.Counts)!=7||b.Requests<a.Requests||b.Busy<a.Busy||b.Unavailable<a.Unavailable{return 0,0,errors.New("search counters reset")}
 var n uint64;delta:=[7]uint64{}
 for i,v:=range b.Counts{if v<a.Counts[i]||v-a.Counts[i]>100000{return 0,0,errors.New("search histogram invalid")};delta[i]=v-a.Counts[i];n+=delta[i]}
 requests:=b.Requests-a.Requests;bad:=b.Busy-a.Busy+b.Unavailable-a.Unavailable
 // Independent atomic counters can be momentarily inconsistent; refuse
 // recovery rather than deriving an optimistic sample from partial data.
 if requests>100000||bad>requests||n!=requests{return 0,0,errors.New("search counters inconsistent")}
 if n==0{return 0,0,nil}
 upper:=[7]float64{25,50,100,200,300,500,1000};var sum uint64
 for i,v:=range delta{sum+=v;if sum*100>=n*95{return upper[i],float64(bad)/float64(n),nil}}
 return 0,0,errors.New("histogram invalid")
}
func(s *Sampler) Sample(ctx context.Context)Sample{
 out:=Sample{}
 stat,e:=readBound("/proc/stat");if e!=nil{return out}
 total,idle,e:=cpu(stat);if e!=nil{return out}
 mem,e:=readBound("/proc/meminfo");if e!=nil{return out};out.Memory,e=memory(mem);if e!=nil{return out}
 psi,e:=readBound("/proc/pressure/io");if e!=nil{return out};out.IO,e=pressure(psi);if e!=nil{return out}
 out.DiskFree=1;out.FreeBytes=math.MaxUint64
 for _,path:=range s.paths{var fs syscall.Statfs_t;if e=syscall.Statfs(path,&fs);e!=nil||fs.Blocks==0||fs.Bavail>fs.Blocks||fs.Bsize<=0||fs.Bavail>math.MaxUint64/uint64(fs.Bsize){return Sample{}}
  out.DiskFree=math.Min(out.DiskFree,float64(fs.Bavail)/float64(fs.Blocks));out.FreeBytes=min(out.FreeBytes,fs.Bavail*uint64(fs.Bsize))}
 search,e:=s.searchRead(ctx);if e!=nil{return Sample{}}
 at:=time.Now();oldTotal,oldIdle,oldSearch,oldAt:=s.cpuTotal,s.cpuIdle,s.search,s.previous
 s.cpuTotal,s.cpuIdle,s.search,s.previous=total,idle,search,at
 if oldAt.IsZero()||at.Sub(oldAt)<3*time.Second||at.Sub(oldAt)>15*time.Second||total<=oldTotal||idle<oldIdle||idle-oldIdle>total-oldTotal{return Sample{}}
 out.CPU=1-float64(idle-oldIdle)/float64(total-oldTotal)
 out.SearchP95MS,out.SearchError,e=searchDelta(oldSearch,search);if e!=nil{return Sample{}}
 out.Valid=true;out.At=at;return out
}
