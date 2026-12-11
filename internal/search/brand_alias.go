package search


// Explicit short typo corrections are conservative and only used in an
// optional probe. Arbitrary three-letter Latin words are not rewritten.
func bmwTypo(w string)string{
 switch w{case "bwm","bmww","бмвв","бмвe","бвм","иьц":return "bmw"}
 return ""
}

// Only plain brand/model searches; ordinary queries with additional
// meaningful words preserve the normal probe ordering. Both OR branches
// retain the model exactly; model letters are normalized, digits untouched.
func bmwAliasPlan(raw string,l *Lexicon)string{
 if !plainWeb(raw)||containsConstraint(raw){return ""}
 ws:=rankTokens(raw);if len(ws)<1||len(ws)>2{return ""}
 if canonicalCarBrand(ws[0])!="bmw"&&bmwTypo(ws[0])!="bmw"{return ""}
 suffix:=""
 if len(ws)==2{
  model:=correctWebToken(ws[1],l)
  if len(model)<2||len(model)>4||model[0]!='x'{return ""}
  for _,c:=range model[1:]{if c<'0'||c>'9'{return ""}}
  suffix=" "+model
 }
 return "bmw"+suffix+" OR бмв"+suffix
}
