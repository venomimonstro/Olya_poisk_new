package workspaceweb

import "regexp"

var counterIDPattern=regexp.MustCompile(`^[a-f0-9]{32}$`)

// Called only with a validated operator HTTPS origin. The template renders
// this string as escaped text, not an executable script in the workspace.
func metricsSnippet(origin,id string)string{
 if origin==""||!counterIDPattern.MatchString(id){return ""}
 return "<script defer src=\""+origin+"/counter.js\" data-counter=\""+id+"\" data-endpoint=\""+origin+"/v1/events\"></script>"
}
