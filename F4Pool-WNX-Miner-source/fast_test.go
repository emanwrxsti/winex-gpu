package main

import (
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"math/rand"
	"os"
	"strconv"
	"strings"
	"testing"
)

func TestFastPreparation(t *testing.T) {
	j := refs()[0]
	for _, g := range []uint64{1, 123456789, 1234567890, maxNonce / suffixRange} {
		start := g * suffixRange
		if !eligibleFast(j, start, 1) {
			continue
		}
		p, e := prepareFast(j, g)
		if e != nil {
			t.Fatal(e)
		}
		// Reconstruct exact first SHA using host prepared midstate and tail.
		var s [8]uint32
		var b [64]byte
		for i := range s {
			s[i] = binary.LittleEndian.Uint32(p.data[4*i:])
		}
		for i := 0; i < 16; i++ {
			binary.BigEndian.PutUint32(b[4*i:], binary.LittleEndian.Uint32(p.data[4*(8+i):]))
		}
		copy(b[p.offset:], "00000000")
		shaBlock(&s, b[:])
		var out [32]byte
		for i, v := range s {
			binary.BigEndian.PutUint32(out[4*i:], v)
		}
		if out != sha256.Sum256([]byte(j.Prefix+strconv.FormatUint(start, 10))) {
			t.Fatal("prepared midstate differs from Go SHA-256")
		}
	}
	if eligibleFast(j, suffixRange-1, 2) || eligibleFast(j, maxNonce, 2) || eligibleFast(j, suffixRange*3-10, 11) || eligibleFast(j, 0, 1) {
		t.Fatal("unsafe optimized range accepted")
	}
	if batchCount(suffixRange*3-10, 100) != 10 {
		t.Fatal("batch crosses decimal prefix")
	}
	for i := 0; i < 64; i++ {
		n, e := nonceStart()
		if e != nil || n < 1e15 || n >= 8e15 || n%suffixRange != 0 || n > 1<<53-1 {
			t.Fatal("invalid nonce start", n, e)
		}
	}
}

// Export the actual production host descriptors for independent OpenCL/sha256
// tests. Synthetic prefix lengths exercise every legal tail-byte offset.
func TestExportFastVectors(t *testing.T) {
	path := os.Getenv("WNX_FAST_VECTORS")
	if path == "" {
		t.Skip("offline vector export only")
	}
	type row struct {
		Prefix, Salt, Data string
		Offset             uint32
		Group              uint64
		Suffixes           []uint32
	}
	var rows []row
	rng := rand.New(rand.NewSource(51))
	jobs := refs()
	for _, h := range []string{"1121", "1200", "9999999", "9223372036854775807"} {
		a := jobs[0]
		j, e := makeJob("x", a.Prev, h, a.Merkle, a.Timestamp, fmt.Sprintf("%x", a.Network), a.Address, true, 32768)
		if e != nil {
			t.Fatal(e)
		}
		jobs = append(jobs, j)
	}
	// With an eight-digit high prefix, these cover all 64 possible offsets.
	// Only offsets 0..47 are eligible for the single final-block path.
	for i := 0; i < 64; i++ {
		a := *jobs[0]
		a.Prefix = strings.Repeat("X", 184+i)
		jobs = append(jobs, &a)
	}
	for _, j := range jobs {
		for _, g := range []uint64{12345678, 79999999, 1234567890, maxNonce / suffixRange} {
			if !eligibleFast(j, g*suffixRange, 1) {
				continue
			}
			p, e := prepareFast(j, g)
			if e != nil {
				t.Fatal(e)
			}
			ns := []uint32{0, 1, 9, 10, 99, 100, 999, 1000, 9999, 10000, 999999, 1000000, 9999999, 10000000, 99999999}
			for i := 0; i < 12; i++ {
				ns = append(ns, uint32(rng.Intn(int(suffixRange))))
			}
			if g == maxNonce/suffixRange {
				var filtered []uint32
				for _, n := range ns {
					if uint64(n) <= maxNonce%suffixRange {
						filtered = append(filtered, n)
					}
				}
				ns = filtered
			}
			rows = append(rows, row{j.Prefix, j.Salt, hex.EncodeToString(p.data[:]), p.offset, g, ns})
		}
	}
	b, e := json.Marshal(rows)
	if e != nil {
		t.Fatal(e)
	}
	if e = os.WriteFile(path, b, 0600); e != nil {
		t.Fatal(e)
	}
}
