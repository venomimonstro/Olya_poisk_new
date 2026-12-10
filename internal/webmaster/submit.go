package webmaster

import (
	"context"
	"net/url"
	"regexp"
	"strings"

	"github.com/venomimonstro/Olya_poisk_new/internal/identity"
)

var submissionPath = regexp.MustCompile(`^/[A-Za-z0-9._~/-]*$`)
var excludedPageExtension = regexp.MustCompile(`\.(jpg|jpeg|png|gif|webp|svg|ico|css|js|zip|gz|tar|pdf|mp4|mp3|woff|woff2|xml|yml|exe|json|txt|php[0-9]+|sql|bak|env|log)/?$`)

// submissionURL is deliberately narrower than inspection. Only simple ASCII
// paths are admitted by this initial profile; no queries or encoded paths.
// This limits crawler traps, not authorization or network safety.
func submissionURL(raw, kind string) (string, error) {
	normalized, err := normalizePageURL(raw)
	if err != nil || (kind != "page" && kind != "sitemap" && kind != "product_feed") {
		return "", ErrProof
	}
	u, err := url.Parse(normalized)
	if err != nil || u.RawQuery != "" || u.ForceQuery || len(u.EscapedPath()) > 512 || !submissionPath.MatchString(u.EscapedPath()) || strings.Count(u.Path, "/") > 6 || strings.Contains(u.Path, "//") {
		return "", ErrProof
	}
	p := strings.ToLower(u.Path)
	if p == "/robots.txt" {
		return "", ErrProof
	}
	for _, part := range strings.Split(p, "/") {
		switch part {
		case ".", "..", ".well-known", "admin", "wp-admin", "wp-login.php", "login", "logout", "register", "cart", "checkout", "account", "search", "calendar", "api":
			return "", ErrProof
		}
		if strings.HasPrefix(part, ".") {
			return "", ErrProof
		}
	}
	if kind == "sitemap" {
		if !sitemapPath(p) {
			return "", ErrProof
		}
	} else if kind == "product_feed" {
        if !productFeedPath(p) { return "", ErrProof }
    } else if excludedPageExtension.MatchString(p) {
		return "", ErrProof
	}
	return normalized, nil
}

// SubmitURL admits a new typed job under the normal capacity lock. The SQL
// gate repeats the scope and path checks; neither layer authorizes HTTP.
func (s Store) SubmitURL(ctx context.Context, session, project, property, raw, kind string) (string, error) {
	digest, err := identity.SessionDigest(session)
	if err != nil || s.DB == nil || !uuidPattern.MatchString(project) || !uuidPattern.MatchString(property) {
		return "", ErrProof
	}
	normalized, err := submissionURL(raw, kind)
	if err != nil {
		return "", err
	}
	var status string
	err = s.DB.QueryRowContext(ctx, `SELECT workspace.submit_url($1,$2::uuid,$3::uuid,$4,$5)`, digest[:], project, property, normalized, kind).Scan(&status)
	if err != nil {
		return "", err
	}
	switch status {
	case "queued", "already_known", "not_eligible", "quota", "capacity":
		return status, nil
	default:
		return "", ErrProof
	}
}

func productFeedPath(path string)bool{p:=strings.ToLower(path);return strings.HasSuffix(p,".xml")||strings.HasSuffix(p,".yml")||strings.HasSuffix(p,".xml.gz")||strings.HasSuffix(p,".yml.gz")}
