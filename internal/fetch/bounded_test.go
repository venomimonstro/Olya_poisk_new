package fetch

import (
	"bytes"
	"compress/gzip"
	"io"
	"net/http"
	"strings"
	"testing"
)

func response(s, media, encoding string) *http.Response {
	b := []byte(s)
	if encoding == "gzip" {
		var buf bytes.Buffer
		g := gzip.NewWriter(&buf)
		g.Write(b)
		g.Close()
		b = buf.Bytes()
	}
	h := http.Header{"Content-Type": {media}}
	if encoding != "" {
		h.Set("Content-Encoding", encoding)
	}
	return &http.Response{Header: h, Body: io.NopCloser(bytes.NewReader(b)), ContentLength: int64(len(b))}
}
func TestBoundedBody(t *testing.T) {
	for _, tc := range []struct {
		body, media, encoding string
		kind                  Kind
		ok                    bool
	}{
		{"<html>ok</html>", "text/html; charset=utf-8", "gzip", Page, true},
		{"User-agent: *", "text/plain", "", Robots, true},
		{"file", "application/octet-stream", "", Page, false},
		{"x", "text/html", "br", Page, false},
		{strings.Repeat("a", MaxRobots+1), "text/plain", "", Robots, false},
		{strings.Repeat("a", MaxHTML+1), "text/html", "gzip", Page, false},
		{strings.Repeat("a", 500000), "text/html", "gzip", Page, false},
	} {
		r := response(tc.body, tc.media, tc.encoding)
		got, e := readBounded(r, tc.kind)
		r.Body.Close()
		if (e == nil) != tc.ok || tc.ok && string(got) != tc.body {
			t.Fatalf("media=%s encoding=%s length=%d: %v", tc.media, tc.encoding, len(tc.body), e)
		}
	}
}
