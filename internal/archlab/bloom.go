package archlab

import (
 "encoding/binary"
 "errors"
)

// URLBloom is an in-memory, single-owner experimental hint over SHA-256 URL
// digests. Positive results MUST NOT suppress admission: consult the durable
// registry. Negative results do not grant permission or bypass uniqueness.
// No persistence, deletion, or concurrent mutation is supported.
type URLBloom struct {
 words []uint64
 bits uint64
 inserted uint64
 capacity uint64
}

// NewURLBloom allocates 12 bits per requested item, rounded to 64 bits.
// Cap memory at 32 MiB, independent of caller-supplied document counts.
func NewURLBloom(capacity uint64) (*URLBloom,error) {
 if capacity==0 || capacity>20_000_000 { return nil,errors.New("invalid bloom capacity") }
 words:=(capacity*12+63)/64
 if words>32*1024*1024/8 { return nil,errors.New("bloom budget exceeded") }
 return &URLBloom{words:make([]uint64,words),bits:words*64,capacity:capacity},nil
}

func (b *URLBloom) locations(digest [32]byte, f func(uint64) bool) bool {
 a:=binary.LittleEndian.Uint64(digest[:8])
 step:=binary.LittleEndian.Uint64(digest[8:16])|1
 for i:=uint64(0);i<8;i++ {
  if !f((a+i*step)%b.bits) { return false }
 }
 return true
}

// Add counts attempts, including duplicates. Refuses further inserts after
// the configured capacity; the caller must rebuild or stop using the hint.
func (b *URLBloom) Add(digest [32]byte) error {
 if b==nil || b.inserted>=b.capacity { return errors.New("bloom capacity exhausted") }
 b.locations(digest,func(bit uint64)bool{b.words[bit/64]|=uint64(1)<<(bit%64);return true})
 b.inserted++
 return nil
}

func (b *URLBloom) MayContain(digest [32]byte) bool {
 if b==nil || b.bits==0 { return true }
 return b.locations(digest,func(bit uint64)bool{return b.words[bit/64]&(uint64(1)<<(bit%64))!=0})
}

func (b *URLBloom) AllocatedBytes() uint64 { if b==nil{return 0};return uint64(len(b.words))*8 }
