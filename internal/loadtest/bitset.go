package loadtest

import "sync/atomic"

type Bitset struct {
	words []atomic.Uint64
}

func NewBitset(size uint64) *Bitset {
	return &Bitset{words: make([]atomic.Uint64, (size+63)/64)}
}

func (b *Bitset) Size() uint64 {
	return uint64(len(b.words)) * 64
}

func (b *Bitset) Set(n uint64) (already bool) {
	if n >= b.Size() {
		return false
	}
	mask := uint64(1) << (n % 64)
	return b.words[n/64].Or(mask)&mask != 0
}

func (b *Bitset) Has(n uint64) bool {
	if n >= b.Size() {
		return false
	}
	return b.words[n/64].Load()&(uint64(1)<<(n%64)) != 0
}
