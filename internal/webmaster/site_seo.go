package webmaster

import (
 "context"

 "github.com/venomimonstro/Olya_poisk_new/internal/identity"
)

const MaxSiteAuditDocuments = 2000

type SiteSEO struct {
 Scanned int
 Truncated bool
 Eligible, MissingTitle, MissingDescription, MissingHeadings int
 TitleGroups, DescriptionGroups, BodyGroups int
 TitleDuplicates, DescriptionDuplicates, BodyDuplicates int
}

// Valid rejects inconsistent aggregate responses rather than presenting
// incorrect counts. Duplicate counts include every member of a group.
func (a SiteSEO) Valid() bool {
 if a.Scanned<0||a.Scanned>MaxSiteAuditDocuments||a.Truncated&&a.Scanned!=MaxSiteAuditDocuments||a.Eligible<0||a.Eligible>a.Scanned{return false}
 for _,n:=range []int{a.MissingTitle,a.MissingDescription,a.MissingHeadings}{if n<0||n>a.Eligible{return false}}
 for _,v:=range [][3]int{{a.TitleGroups,a.TitleDuplicates,a.Eligible-a.MissingTitle},{a.DescriptionGroups,a.DescriptionDuplicates,a.Eligible-a.MissingDescription},{a.BodyGroups,a.BodyDuplicates,a.Eligible}}{
  groups,docs,limit:=v[0],v[1],v[2]
  if groups<0||docs<0||docs>limit||groups>docs/2||(groups==0)!=(docs==0){return false}
 }
 return true
}

func(s Store) SiteAudit(ctx context.Context,session,project,property string)(SiteSEO,error){
 digest,e:=identity.SessionDigest(session)
 if e!=nil||s.DB==nil||!uuidPattern.MatchString(project)||!uuidPattern.MatchString(property){return SiteSEO{},ErrProof}
 var a SiteSEO
 e=s.DB.QueryRowContext(ctx,"SELECT scanned,truncated,eligible,missing_title,missing_description,missing_headings,title_groups,description_groups,body_groups,title_duplicates,description_duplicates,body_duplicates FROM workspace.site_seo_summary($1,$2::uuid,$3::uuid)",digest[:],project,property).Scan(&a.Scanned,&a.Truncated,&a.Eligible,&a.MissingTitle,&a.MissingDescription,&a.MissingHeadings,&a.TitleGroups,&a.DescriptionGroups,&a.BodyGroups,&a.TitleDuplicates,&a.DescriptionDuplicates,&a.BodyDuplicates)
 if e!=nil{return SiteSEO{},e}
 if !a.Valid(){return SiteSEO{},ErrProof}
 return a,nil
}
