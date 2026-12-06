//go:build linux && cgo && zstdlab

// Storage laboratory only: independent Zstandard frames with reusable contexts.
package main

/*
#cgo LDFLAGS: -lzstd
#include <zstd.h>
*/
import "C"

import (
	"bufio"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"time"
	"unsafe"
)

const maxBody = 128 << 10

type codec struct {
	cc         *C.ZSTD_CCtx
	dc         *C.ZSTD_DCtx
	compressed []byte
	decoded    []byte
}

func newCodec() (*codec, error) {
	c := &codec{cc: C.ZSTD_createCCtx(), dc: C.ZSTD_createDCtx(), compressed: make([]byte, int(C.ZSTD_compressBound(maxBody))), decoded: make([]byte, maxBody)}
	if c.cc == nil || c.dc == nil {
		c.close()
		return nil, errors.New("cannot allocate zstd contexts")
	}
	return c, nil
}

func (c *codec) close() {
	if c.cc != nil {
		C.ZSTD_freeCCtx(c.cc)
		c.cc = nil
	}
	if c.dc != nil {
		C.ZSTD_freeDCtx(c.dc)
		c.dc = nil
	}
}

func zerr(n C.size_t) error {
	if C.ZSTD_isError(n) != 0 {
		return errors.New(C.GoString(C.ZSTD_getErrorName(n)))
	}
	return nil
}

type result struct {
	Level           int   `json:"level"`
	Documents       int   `json:"documents"`
	RawBytes        int64 `json:"raw_bytes"`
	CompressedBytes int64 `json:"compressed_bytes"`
	CompressionNS   int64 `json:"compression_ns"`
	DecompressionNS int64 `json:"decompression_ns"`
}

func (c *codec) measure(body []byte, r *result) error {
	if len(body) == 0 || len(body) > maxBody {
		return errors.New("invalid body size")
	}
	start := time.Now()
	n := C.ZSTD_compressCCtx(c.cc, unsafe.Pointer(&c.compressed[0]), C.size_t(len(c.compressed)), unsafe.Pointer(&body[0]), C.size_t(len(body)), C.int(r.Level))
	compressNS := time.Since(start).Nanoseconds()
	if err := zerr(n); err != nil {
		return err
	}
	start = time.Now()
	m := C.ZSTD_decompressDCtx(c.dc, unsafe.Pointer(&c.decoded[0]), C.size_t(len(c.decoded)), unsafe.Pointer(&c.compressed[0]), n)
	decompressNS := time.Since(start).Nanoseconds()
	if err := zerr(m); err != nil {
		return err
	}
	if int(m) != len(body) || !bytes.Equal(c.decoded[:int(m)], body) {
		return errors.New("roundtrip mismatch")
	}
	r.Documents++
	r.RawBytes += int64(len(body))
	r.CompressedBytes += int64(n)
	r.CompressionNS += compressNS
	r.DecompressionNS += decompressNS
	return nil
}

func runStorage(path string, out io.Writer) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	c, err := newCodec()
	if err != nil {
		return err
	}
	defer c.close()
	h := sha256.New()
	sc := bufio.NewScanner(io.TeeReader(f, h))
	sc.Buffer(make([]byte, 64<<10), 1<<20)
	profiles := []result{{Level: 1}, {Level: 3}, {Level: 6}}
	rows, skipped := 0, 0
	for sc.Scan() {
		rows++
		if rows > 1000000 {
			return errors.New("corpus row limit exceeded")
		}
		var d struct {
			Body string `json:"body"`
		}
		if err := json.Unmarshal(sc.Bytes(), &d); err != nil {
			return fmt.Errorf("line %d: %w", rows, err)
		}
		if len(d.Body) == 0 {
			skipped++
			continue
		}
		if len(d.Body) > maxBody {
			return fmt.Errorf("line %d: body too large", rows)
		}
		for i := range profiles {
			if err := c.measure([]byte(d.Body), &profiles[i]); err != nil {
				return fmt.Errorf("line %d: %w", rows, err)
			}
		}
	}
	if err := sc.Err(); err != nil {
		return err
	}
	if rows == skipped {
		return errors.New("no nonempty bodies")
	}
	enc := json.NewEncoder(out)
	enc.SetIndent("", "  ")
	return enc.Encode(map[string]any{"zstd_version": C.GoString(C.ZSTD_versionString()), "corpus_sha256": hex.EncodeToString(h.Sum(nil)), "rows": rows, "empty_bodies": skipped, "profiles": profiles})
}

func main() {
	path := flag.String("corpus", "lab/fixtures/corpus.jsonl", "document JSONL")
	flag.Parse()
	if err := runStorage(*path, os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
