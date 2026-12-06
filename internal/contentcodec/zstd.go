//go:build linux && cgo && olyzstd

package contentcodec

/*
#cgo LDFLAGS: -lzstd
#include <zstd.h>
*/
import "C"
import("errors";"unsafe")

type zstd struct{level int}
func New(level int)(Codec,error){
 if level!=1&&level!=3&&level!=6{return nil,errors.New("unsupported compression level")};return zstd{level},nil
}
func(z zstd) Encode(raw []byte)([]byte,error){
 if len(raw)<1||len(raw)>MaxRaw{return nil,errors.New("invalid raw content size")}
 out:=make([]byte,int(C.ZSTD_compressBound(C.size_t(len(raw)))))
 if len(out)>MaxEncoded{return nil,errors.New("encoded content bound exceeded")}
 n:=C.ZSTD_compress(unsafe.Pointer(&out[0]),C.size_t(len(out)),unsafe.Pointer(&raw[0]),C.size_t(len(raw)),C.int(z.level))
 if C.ZSTD_isError(n)!=0{return nil,errors.New("Zstandard compression failed")}
 return out[:int(n)],nil
}
func(z zstd) Decode(frame []byte,size int)([]byte,error){
 if len(frame)<1||len(frame)>MaxEncoded||size<1||size>MaxRaw{return nil,errors.New("invalid frame size")}
 p:=unsafe.Pointer(&frame[0]);n:=C.size_t(len(frame))
 frameSize:=C.ZSTD_findFrameCompressedSize(p,n)
 if C.ZSTD_isError(frameSize)!=0||frameSize!=n{return nil,errors.New("invalid or concatenated frame")}
 // Enforce a single normal frame with declared content size equal to the expected size.
 if uint64(C.ZSTD_getFrameContentSize(p,n))!=uint64(size){return nil,errors.New("frame content size mismatch")}
 out:=make([]byte,size)
 got:=C.ZSTD_decompress(unsafe.Pointer(&out[0]),C.size_t(size),p,n)
 if C.ZSTD_isError(got)!=0||int(got)!=size{return nil,errors.New("Zstandard decompression failed")}
 return out,nil
}
