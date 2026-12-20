// Package ids makes record IDs: a family prefix and a ULID, for example
// "acc_01J8Z3...". ULIDs sort by creation time (spec 12.5).
package ids

import (
	"crypto/rand"
	"fmt"
	"sync"
	"time"
)

const alphabet = "0123456789ABCDEFGHJKMNPQRSTVWXYZ" // Crockford base32

var (
	mu       sync.Mutex
	lastMs   uint64
	lastRand [10]byte
)

// New returns prefix + "_" + a ULID. IDs made in the same millisecond still
// increase, so they sort in creation order.
func New(prefix string, now time.Time) string {
	ms := uint64(now.UnixMilli())
	mu.Lock()
	if ms <= lastMs {
		ms = lastMs
		for i := len(lastRand) - 1; i >= 0; i-- {
			lastRand[i]++
			if lastRand[i] != 0 {
				break
			}
		}
	} else {
		lastMs = ms
		if _, err := rand.Read(lastRand[:]); err != nil {
			mu.Unlock()
			panic(fmt.Sprintf("ids: no randomness: %v", err))
		}
	}
	r := lastRand
	mu.Unlock()

	var b [16]byte
	for i := 0; i < 6; i++ {
		b[i] = byte(ms >> (8 * (5 - i)))
	}
	copy(b[6:], r[:])
	return prefix + "_" + encode(b)
}

// encode writes 128 bits as 26 Crockford base32 characters.
func encode(b [16]byte) string {
	var out [26]byte
	// 130 bits: 2 leading zero bits, then the 128.
	var acc uint32
	bits := 2
	pos := 0
	for _, by := range b {
		acc = acc<<8 | uint32(by)
		bits += 8
		for bits >= 5 {
			bits -= 5
			out[pos] = alphabet[(acc>>uint(bits))&31]
			pos++
		}
	}
	return string(out[:pos])
}
