package indexcontract

import "errors"

const Version=1
type Capabilities struct{
 Version int
 Engine,Analyzer string
 ExactTerms,Phrases,Exclusions,HostScope bool
 VerifiedUpsert,VerifiedDelete,ExactInspect bool
}
func ManticoreV1()Capabilities{return Capabilities{Version:Version,Engine:"manticore",Analyzer:"lemmatize_ru+exact-v1",ExactTerms:true,Phrases:true,Exclusions:true,HostScope:true,VerifiedUpsert:true,VerifiedDelete:true,ExactInspect:true}}
// RequireServing validates declared contracts, not live acceptance.
// The authoritative publication policy is independently mandatory.
func RequireServing(read,write Capabilities)error{
 if read.Version!=Version||write.Version!=Version||read.Engine==""||read.Engine!=write.Engine||read.Analyzer==""||read.Analyzer!=write.Analyzer||!read.ExactTerms||!read.Phrases||!read.Exclusions||!read.HostScope||!write.VerifiedUpsert||!write.VerifiedDelete||!write.ExactInspect{return errors.New("incompatible index capabilities")}
 return nil
}
