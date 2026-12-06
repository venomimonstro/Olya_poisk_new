package publication
import("errors";"time")
type RevisionRef struct{ DocumentID,RevisionID int64 }
// Check validates a bounded result set against one consistent registry view.
// A stale or missing snapshot is an error, even for an empty result set.
func(r *Registry) Check(refs []RevisionRef)([]bool,error){
 if len(refs)>500{return nil,errors.New("publication batch limit")}
 r.mu.RLock();defer r.mu.RUnlock()
 if !r.valid||!fresh(r.observed,time.Now()){return nil,errors.New("publication snapshot unavailable")}
 out:=make([]bool,len(refs));for i,ref:=range refs{out[i]=ref.DocumentID>0&&ref.RevisionID>0&&r.entries[ref.DocumentID]==ref.RevisionID}
 return out,nil
}
