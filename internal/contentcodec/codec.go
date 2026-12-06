// Package contentcodec defines bounded independent content frames.
package contentcodec

import "errors"

const MaxRaw = 128 << 10
const MaxEncoded = 135168

var ErrUnavailable = errors.New("Zstandard codec unavailable: build on Linux with cgo, libzstd and -tags olyzstd")

type Codec interface {
 Encode([]byte) ([]byte,error)
 Decode([]byte,int) ([]byte,error)
}
