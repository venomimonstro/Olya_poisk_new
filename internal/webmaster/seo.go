package webmaster

import (
	"context"
	"database/sql"
	"errors"
	"time"
	"unicode/utf8"

	"github.com/venomimonstro/Olya_poisk_new/internal/identity"
 "github.com/venomimonstro/Olya_poisk_new/internal/document"
)

type SEOAudit struct {
 HeadingStructure document.HeadingProfile
 Profile document.ContentProfile
 ProfileVersion,TokenCount int
	URL, Title, Description, CMS string
	Available, Published         bool
	HeadingChars, BodyBytes      int
	CMSConfidence, SchemaTypes   int
	RevisionAt                   time.Time
}

func (a SEOAudit) TitleChars() int       { return utf8.RuneCountInString(a.Title) }
func (a SEOAudit) DescriptionChars() int { return utf8.RuneCountInString(a.Description) }

// Suggestions are editorial heuristics, not ranking or eligibility rules.
func (a SEOAudit) Suggestions() []string {
	if !a.Available {
		return nil
	}
	var out []string
	switch n := a.TitleChars(); {
	case n == 0:
		out = append(out, "Добавьте содержательный Title.")
	case n < 20:
		out = append(out, "Проверьте, достаточно ли информативен короткий Title.")
	case n > 65:
		out = append(out, "Проверьте, можно ли сократить длинный Title.")
	}
	switch n := a.DescriptionChars(); {
	case n == 0:
		out = append(out, "Добавьте полезное Description.")
	case n < 70:
		out = append(out, "Проверьте информативность короткого Description.")
	case n > 170:
		out = append(out, "Проверьте, можно ли сократить длинное Description.")
	}
	if a.HeadingStructure.Observed {
  if a.HeadingStructure.Counts[0]==0{out=append(out,"Проверьте наличие основного заголовка H1.")}
  if a.HeadingStructure.Skips>0{out=append(out,"Проверьте переходы между уровнями заголовков: обнаружены пропуски уровней.")}
 }
	if a.HeadingChars == 0 {
		out = append(out, "Проверьте заголовки страницы: в сохранённой ревизии их текст отсутствует.")
	}
	if a.ProfileVersion==1 {
 if a.Profile.Flags&document.QualityShort!=0{out=append(out,"Проверьте полноту основного текста: менее 30 токенов.")}
 if a.Profile.Flags&document.QualityRepetitive!=0{out=append(out,"Проверьте чрезмерное повторение слов.")}
 if a.Profile.Flags&document.QualitySparseLetters!=0{out=append(out,"Проверьте извлечение содержательного текста: низкая доля букв.")}
 }
 return out
}

// AuditURL exposes only metadata from the latest currently eligible revision.
// No raw body, external fetch, or cross-origin data is needed.
func (s Store) AuditURL(ctx context.Context, session, project, property, raw string) (SEOAudit, error) {
	digest, err := identity.SessionDigest(session)
	if err != nil || s.DB == nil || !uuidPattern.MatchString(project) || !uuidPattern.MatchString(property) {
		return SEOAudit{}, ErrProof
	}
	normalized, err := normalizePageURL(raw)
	if err != nil {
		return SEOAudit{}, err
	}
	a := SEOAudit{URL: normalized}
 var headingProfile string
	err = s.DB.QueryRowContext(ctx, `SELECT title,description,heading_chars,body_bytes,cms,cms_confidence,schema_types,revision_at,published,heading_profile,profile_version,page_kind,script_group,quality_flags,token_count FROM workspace.audit_url_v3($1,$2::uuid,$3::uuid,$4)`, digest[:], project, property, normalized).Scan(&a.Title, &a.Description, &a.HeadingChars, &a.BodyBytes, &a.CMS, &a.CMSConfidence, &a.SchemaTypes, &a.RevisionAt, &a.Published, &headingProfile,&a.ProfileVersion,&a.Profile.Kind,&a.Profile.Language,&a.Profile.Flags,&a.TokenCount)
	if errors.Is(err, sql.ErrNoRows) {
		return SEOAudit{URL: normalized}, nil
	}
	if err != nil {
		return SEOAudit{}, err
	}
	if !utf8.ValidString(a.Title) || !utf8.ValidString(a.Description) || len(a.Title) > 8192 || len(a.Description) > 8192 || a.HeadingChars < 0 || a.HeadingChars > 8192 || a.BodyBytes < 1 || a.BodyBytes > 131072 || a.SchemaTypes < 0 || a.SchemaTypes > 31 || a.RevisionAt.IsZero() {
		return SEOAudit{}, ErrProof
	}
	switch a.CMS {
	case "":
		if a.CMSConfidence != 0 {
			return SEOAudit{}, ErrProof
		}
	case "wordpress", "bitrix", "drupal", "joomla", "tilda", "shopify":
		if a.CMSConfidence < 1 || a.CMSConfidence > 2 {
			return SEOAudit{}, ErrProof
		}
	default:
		return SEOAudit{}, ErrProof
	}
 if a.ProfileVersion<0||a.ProfileVersion>1||!a.Profile.Valid()||a.TokenCount<0||a.TokenCount>131072{return SEOAudit{},ErrProof}
 a.HeadingStructure,err=document.ParseHeadingProfile(headingProfile)
 if err!=nil{return SEOAudit{},ErrProof}
	a.Available = true
	return a, nil
}
