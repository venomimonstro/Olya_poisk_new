package webmaster

import "strings"

// sitemapPath recognizes the typed XML sitemap formats supported by the
// bounded fetch transport. Callers must independently validate URL scope.
func sitemapPath(path string) bool {
	p := strings.ToLower(path)
	return strings.HasSuffix(p, ".xml") || strings.HasSuffix(p, ".xml.gz")
}
