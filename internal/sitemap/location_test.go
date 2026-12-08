package sitemap

import "testing"

func TestMapCandidateArchive(t *testing.T) {
	const origin = "https://example.org"
	const source = origin + "/sitemap.xml"
	for _, tc := range []struct{ raw, want string }{
		{origin+"/sitemap.xml.gz",origin+"/sitemap.xml.gz"},
		{origin+"/MAP.XML.GZ",origin+"/MAP.XML.GZ"},
		{origin+"/other.xml",origin+"/other.xml"},
		{source,""},
		{"https://other.org/sitemap.xml.gz",""},
		{"http://example.org/sitemap.xml.gz",""},
		{origin+"/sitemap.xml.gz?x=1",""},
		{origin+"/archive.tar.gz",""},
		{origin+"/a/b/c/d/e/f/g.xml.gz",""},
	} {
		if got := mapCandidate(origin,source,tc.raw); got != tc.want { t.Errorf("%q: %q != %q",tc.raw,got,tc.want) }
	}
}
