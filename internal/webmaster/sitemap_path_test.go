package webmaster

import "testing"

func TestSitemapPath(t *testing.T) {
	for _, tc := range []struct {
		path string
		want bool
	}{
		{"/sitemap.xml", true}, {"/nested/map.xml.gz", true}, {"/MAP.XML.GZ", true},
		{"/map.xml.gz/", false}, {"/map.xml.gz.exe", false}, {"/archive.gz", false},
		{"/map.xml.gz.gz", false}, {"/map.xml?x=1", false}, {"/map.html", false}, {"", false},
	} {
		t.Run(tc.path, func(t *testing.T) {
			if got := sitemapPath(tc.path); got != tc.want {
				t.Fatalf("got %t, want %t", got, tc.want)
			}
		})
	}
}
