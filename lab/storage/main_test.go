//go:build linux && cgo && zstdlab

package main

import (
	"bytes"
	"testing"
)

func TestIndependentFrames(t *testing.T) {
	c, err := newCodec()
	if err != nil {
		t.Fatal(err)
	}
	defer c.close()
	for _, level := range []int{1, 3, 6} {
		r := result{Level: level}
		for _, body := range [][]byte{[]byte("тест"), bytes.Repeat([]byte("test"), maxBody/4)} {
			if err := c.measure(body, &r); err != nil {
				t.Fatal(err)
			}
		}
		if r.Documents != 2 || r.RawBytes <= 0 || r.CompressedBytes <= 0 {
			t.Fatal(r)
		}
	}
	if err := c.measure(nil, &result{Level: 1}); err == nil {
		t.Fatal("empty body accepted")
	}
	if err := c.measure(make([]byte, maxBody+1), &result{Level: 1}); err == nil {
		t.Fatal("oversized body accepted")
	}
}
