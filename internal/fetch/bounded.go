package fetch

import (
	"compress/gzip"
	"errors"
	"io"
	"mime"
	"net/http"
	"strings"
)

const MaxHTML = 2 << 20
const MaxRobots = 512 << 10
const MaxWire = 2 << 20
const MaxSitemap = 2 << 20

type Kind uint8

const (
	Page Kind = iota
	Robots
	Sitemap
)

func readBounded(resp *http.Response, kind Kind) ([]byte, error) {
	limit := MaxHTML
	if kind == Robots {
		limit = MaxRobots
	} else if kind == Sitemap {
		limit = MaxSitemap
	} else if kind != Page {
		return nil, errors.New("unsupported fetch kind")
	}
	media, _, err := mime.ParseMediaType(resp.Header.Get("Content-Type"))
	if err != nil {
		return nil, errors.New("missing or invalid content type")
	}
	archive := kind == Sitemap && (media == "application/gzip" || media == "application/x-gzip")
	if kind == Page && media != "text/html" && media != "application/xhtml+xml" || kind == Robots && media != "text/plain" || kind == Sitemap && media != "application/xml" && media != "text/xml" && media != "application/rss+xml" && media != "application/atom+xml" && !archive {
		return nil, errors.New("unsupported response media type")
	}
	if resp.ContentLength > MaxWire {
		return nil, errors.New("wire body too large")
	}
	wire := &io.LimitedReader{R: resp.Body, N: MaxWire + 1}
	var reader io.Reader = wire
	enc := strings.ToLower(strings.TrimSpace(resp.Header.Get("Content-Encoding")))
	if len(resp.Header.Values("Content-Encoding")) > 1 {
		return nil, errors.New("multiple content encodings")
	}
	if archive {
		if enc != "" && enc != "identity" {
			return nil, errors.New("nested sitemap encoding prohibited")
		}
		enc = "gzip"
	}
	switch enc {
	case "", "identity":
	case "gzip":
		gz, e := gzip.NewReader(wire)
		if e != nil {
			return nil, e
		}
		defer gz.Close()
		reader = gz
	default:
		return nil, errors.New("unsupported content encoding")
	}
	data, e := io.ReadAll(io.LimitReader(reader, int64(limit)+1))
	if e != nil {
		return nil, e
	}
	if len(data) > limit || wire.N <= 0 {
		return nil, errors.New("body limit exceeded")
	}
	consumed := int64(MaxWire+1) - wire.N
	// A floor allows small, highly compressible legitimate documents.
	if enc == "gzip" && int64(len(data)) > 65536+200*consumed {
		return nil, errors.New("compression ratio exceeded")
	}
	return data, nil
}
