package main

import (
	"crypto/rand"
	"encoding/binary"
	"fmt"
	"math/bits"
	"strconv"
)

// Scan contiguous eight-digit suffixes with an invariant decimal prefix.
// A 16-digit positive nonce lets typical WINEX headers move an entire
// SHA-256 message block outside the per-nonce GPU loop. No leading zeros are
// added to the actual nonce: the eight-digit suffix is part of its decimal text.
const suffixRange uint64 = 100000000
const maxBatch uint32 = 16777216
const fastWords = 8 + 16 + 64

var kernelMode = "fast"

var shaK = [64]uint32{
	0x428a2f98, 0x71374491, 0xb5c0fbcf, 0xe9b5dba5, 0x3956c25b, 0x59f111f1, 0x923f82a4, 0xab1c5ed5,
	0xd807aa98, 0x12835b01, 0x243185be, 0x550c7dc3, 0x72be5d74, 0x80deb1fe, 0x9bdc06a7, 0xc19bf174,
	0xe49b69c1, 0xefbe4786, 0x0fc19dc6, 0x240ca1cc, 0x2de92c6f, 0x4a7484aa, 0x5cb0a9dc, 0x76f988da,
	0x983e5152, 0xa831c66d, 0xb00327c8, 0xbf597fc7, 0xc6e00bf3, 0xd5a79147, 0x06ca6351, 0x14292967,
	0x27b70a85, 0x2e1b2138, 0x4d2c6dfc, 0x53380d13, 0x650a7354, 0x766a0abb, 0x81c2c92e, 0x92722c85,
	0xa2bfe8a1, 0xa81a664b, 0xc24b8b70, 0xc76c51a3, 0xd192e819, 0xd6990624, 0xf40e3585, 0x106aa070,
	0x19a4c116, 0x1e376c08, 0x2748774c, 0x34b0bcb5, 0x391c0cb3, 0x4ed8aa4a, 0x5b9cca4f, 0x682e6ff3,
	0x748f82ee, 0x78a5636f, 0x84c87814, 0x8cc70208, 0x90befffa, 0xa4506ceb, 0xbef9a3f7, 0xc67178f2,
}
var shaIV = [8]uint32{0x6a09e667, 0xbb67ae85, 0x3c6ef372, 0xa54ff53a, 0x510e527f, 0x9b05688c, 0x1f83d9ab, 0x5be0cd19}

func rot(x uint32, n int) uint32 { return bits.RotateLeft32(x, -n) }
func schedule(block []byte) (w [64]uint32) {
	for i := 0; i < 16; i++ {
		w[i] = binary.BigEndian.Uint32(block[4*i:])
	}
	for i := 16; i < 64; i++ {
		a, b := w[i-15], w[i-2]
		w[i] = w[i-16] + (rot(a, 7) ^ rot(a, 18) ^ (a >> 3)) + w[i-7] + (rot(b, 17) ^ rot(b, 19) ^ (b >> 10))
	}
	return
}
func shaBlock(s *[8]uint32, block []byte) {
	w := schedule(block)
	a, b, c, d, e, f, g, h := s[0], s[1], s[2], s[3], s[4], s[5], s[6], s[7]
	for i := 0; i < 64; i++ {
		t1 := h + (rot(e, 6) ^ rot(e, 11) ^ rot(e, 25)) + ((e & f) ^ (^e & g)) + shaK[i] + w[i]
		t2 := (rot(a, 2) ^ rot(a, 13) ^ rot(a, 22)) + ((a & b) ^ (a & c) ^ (b & c))
		a, b, c, d, e, f, g, h = t1+t2, a, b, c, d+t1, e, f, g
	}
	for i, v := range [8]uint32{a, b, c, d, e, f, g, h} {
		s[i] += v
	}
}

type preparedFast struct {
	group  uint64
	offset uint32
	data   [fastWords * 4]byte
}

func eligibleFast(j *Job, start uint64, count uint32) bool {
	if j == nil || count == 0 || start < suffixRange || start > maxNonce || uint64(count)-1 > maxNonce-start || start/suffixRange != (start+uint64(count)-1)/suffixRange {
		return false
	}
	n := len(j.Prefix) + len(strconv.FormatUint(start/suffixRange, 10))
	return n%64+8 < 56
}
func prepareFast(j *Job, group uint64) (p preparedFast, err error) {
	if group == 0 || group > maxNonce/suffixRange || j == nil || len(j.Salt) != 64 {
		return p, fmt.Errorf("invalid fast job")
	}
	text := []byte(j.Prefix + strconv.FormatUint(group, 10))
	n := len(text)
	r := n % 64
	if r+8 >= 56 {
		return p, fmt.Errorf("fast tail requires two blocks")
	}
	s := shaIV
	for i := 0; i+64 <= n; i += 64 {
		shaBlock(&s, text[i:i+64])
	}
	var tail [64]byte
	copy(tail[:], text[n-r:])
	tail[r+8] = 0x80
	binary.BigEndian.PutUint64(tail[56:], uint64(n+8)*8)
	p.group = group
	p.offset = uint32(r)
	for i, v := range s {
		binary.LittleEndian.PutUint32(p.data[i*4:], v)
	}
	for i := 0; i < 16; i++ {
		binary.LittleEndian.PutUint32(p.data[(8+i)*4:], binary.BigEndian.Uint32(tail[i*4:]))
	}
	for i, v := range schedule([]byte(j.Salt)) {
		binary.LittleEndian.PutUint32(p.data[(24+i)*4:], v+shaK[i])
	}
	return p, nil
}

// Random independent high prefixes reduce overlap between GPUs and reconnections.
// Starting on a suffix boundary also makes the common fast path predictable.
func nonceStart() (uint64, error) {
	if kernelMode == "legacy" {
		return 0, nil
	}
	var b [8]byte
	if _, e := rand.Read(b[:]); e != nil {
		return 0, e
	}
	// 1e15 through <8e15: exact even for JSON implementations using binary64.
	return (10000000 + binary.LittleEndian.Uint64(b[:])%70000000) * suffixRange, nil
}
func batchCount(nonce uint64, batch uint32) uint32 {
	count := uint32(min(uint64(batch), maxNonce-nonce+1))
	if kernelMode != "legacy" && nonce >= suffixRange {
		count = uint32(min(uint64(count), suffixRange-nonce%suffixRange))
	}
	return count
}
