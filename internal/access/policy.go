// Package access defines deny-by-default workspace authorization.
package access

type Role string
type Permission string

const (
 Owner Role = "owner"
 SEO Role = "seo"
 Analyst Role = "analyst"
 Developer Role = "developer"
 Finance Role = "finance"
 Viewer Role = "viewer"
 ReadProject Permission = "project.read"
 ManageMembers Permission = "members.manage"
 ManageProperty Permission = "property.manage"
 RequestCrawl Permission = "crawl.request"
 ReadAnalytics Permission = "analytics.read"
 ManageAPI Permission = "api.manage"
 ManageBilling Permission = "billing.manage"
)

type Membership struct {
 AccountID string
 ProjectID string
 Role Role
 Active bool
}

// Allows requires a membership obtained from trusted storage, never request JSON.
// It is a workspace-level check; property ownership and resource scope must also
// be verified by the calling service.
func Allows(account, project string, m Membership, p Permission) bool {
 if account=="" || project=="" || !m.Active || m.AccountID!=account || m.ProjectID!=project { return false }
 switch p {
 case ReadProject:
  switch m.Role {case Owner,SEO,Analyst,Developer,Finance,Viewer:return true}
 case ManageMembers,ManageProperty:
  return m.Role==Owner
 case RequestCrawl:
  return m.Role==Owner || m.Role==SEO
 case ReadAnalytics:
  return m.Role==Owner || m.Role==SEO || m.Role==Analyst
 case ManageAPI:
  return m.Role==Owner || m.Role==Developer
 case ManageBilling:
  return m.Role==Owner || m.Role==Finance
 }
 return false
}
