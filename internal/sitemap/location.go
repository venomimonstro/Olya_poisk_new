package sitemap

import (
	"net/url"
	"strings"

	"github.com/venomimonstro/Olya_poisk_new/internal/registry"
)

// mapCandidate only discovers exact-origin XML and compressed XML paths.
// It does not authorize an HTTP request or interpret response bytes.
func mapCandidate(origin, source, raw string) string {
	n, e := registry.Normalize(raw)
	if e != nil || n == source { return "" }
	u, e := url.Parse(n)
	if e != nil || u.Scheme+"://"+u.Host != origin || u.RawQuery != "" || u.ForceQuery || len(u.EscapedPath()) > 512 || strings.Count(u.Path, "/") > 6 { return "" }
	p := strings.ToLower(u.Path)
	if !strings.HasSuffix(p, ".xml") && !strings.HasSuffix(p, ".xml.gz") { return "" }
	return n
}
