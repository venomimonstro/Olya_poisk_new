//go:build !linux || !cgo || !olyzstd

package contentcodec
func New(int)(Codec,error){return nil,ErrUnavailable}
