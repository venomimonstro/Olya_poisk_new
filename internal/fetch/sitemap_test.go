package fetch

import (
	"bytes"
	"compress/gzip"
	"io"
	"net/http"
	"strings"
	"testing"
)

func TestSitemapMedia(t *testing.T) {
	for _, tc := range []struct {
		media string
		kind  Kind
		ok    bool
	}{
		{"application/xml", Sitemap, true}, {"text/xml; charset=utf-8", Sitemap, true},
		{"text/html", Sitemap, false}, {"application/gzip", Sitemap, false}, {"application/xml", Page, false},
	} {
		resp := &http.Response{Header: http.Header{"Content-Type": {tc.media}}, Body: io.NopCloser(strings.NewReader("<urlset/>")), ContentLength: 9}
		_, e := readBounded(resp, tc.kind)
		if (e == nil) != tc.ok {
			t.Fatal(tc, e)
		}
	}
}

func TestSitemapArchive(t *testing.T) {
	compress := func(s string) []byte {
		var b bytes.Buffer
		g := gzip.NewWriter(&b)
		if _, e := g.Write([]byte(s)); e != nil { t.Fatal(e) }
		if e := g.Close(); e != nil { t.Fatal(e) }
		return b.Bytes()
	}
	const xml = "<urlset><url><loc>https://example.org/a</loc></url></urlset>"
	good := compress(xml)
	bad := append([]byte(nil), good...)
	bad[len(bad)-5] ^= 1
	for _, tc := range []struct {
		name, media, encoding string
		kind Kind
		data []byte
		ok bool
	}{
		{"archive", "application/gzip", "", Sitemap, good, true},
		{"legacy archive", "application/x-gzip", "identity", Sitemap, good, true},
		{"http compression", "application/xml", "gzip", Sitemap, good, true},
		{"nested encoding", "application/gzip", "gzip", Sitemap, good, false},
		{"wrong kind", "application/gzip", "", Page, good, false},
		{"corrupt checksum", "application/gzip", "", Sitemap, bad, false},
		{"truncated", "application/gzip", "", Sitemap, good[:len(good)-1], false},
		{"ratio", "application/gzip", "", Sitemap, compress(strings.Repeat("a", 500000)), false},
		{"decoded limit", "application/gzip", "", Sitemap, compress(strings.Repeat("a", MaxSitemap+1)), false},
		{"wire limit", "application/gzip", "", Sitemap, make([]byte, MaxWire+1), false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := &http.Response{Header: http.Header{"Content-Type": {tc.media}}, Body: io.NopCloser(bytes.NewReader(tc.data)), ContentLength: int64(len(tc.data))}
			if tc.encoding != "" { r.Header.Set("Content-Encoding", tc.encoding) }
			got,e := readBounded(r,tc.kind)
			if (e == nil) != tc.ok || tc.ok && string(got) != xml { t.Fatal(e) }
		})
	}
}
