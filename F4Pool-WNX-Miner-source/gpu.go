package main

import (
	"context"
	"fmt"
	"sort"
	"time"
)

type Device struct {
	ID                    uintptr
	Name, Vendor, Version string
}
type GPU interface {
	SetJob(*Job, [32]byte) error
	Scan(uint64, uint32) ([]uint64, uint32, error)
	Digests(*Job, []uint64) ([][32]byte, error)
	Close()
}

const resultCap = 4096

func scanComplete(ctx context.Context, g GPU, start uint64, count uint32) ([]uint64, uint64, error) {
	if err := ctx.Err(); err != nil {
		return nil, 0, err
	}
	if count == 0 || start > maxNonce || uint64(count)-1 > maxNonce-start {
		return nil, 0, fmt.Errorf("nonce range overflow")
	}
	hits, total, e := g.Scan(start, count)
	if e != nil {
		return nil, 0, e
	}
	if total > count || uint32(len(hits)) != min(total, uint32(resultCap)) {
		return nil, 0, fmt.Errorf("invalid GPU result count")
	}
	if total > uint32(len(hits)) {
		if count == 1 {
			return nil, 0, fmt.Errorf("GPU result overflow for one nonce")
		}
		half := count / 2
		a, an, e := scanComplete(ctx, g, start, half)
		if e != nil {
			return nil, 0, e
		}
		b, bn, e := scanComplete(ctx, g, start+uint64(half), count-half)
		if e != nil {
			return nil, 0, e
		}
		return append(a, b...), uint64(count) + an + bn, nil
	}
	seen := map[uint64]bool{}
	for _, n := range hits {
		if n < start || n-start >= uint64(count) || seen[n] {
			return nil, 0, fmt.Errorf("GPU returned out-of-range/duplicate nonce")
		}
		seen[n] = true
	}
	sort.Slice(hits, func(i, j int) bool { return hits[i] < hits[j] })
	return hits, uint64(count), nil
}
func gpuSelfTest(ctx context.Context, g GPU) error {
	jobs := refs()
	a := jobs[0]
	for _, z := range [][2]string{{"9223372036854775807", a.Timestamp}, {a.Index, "1.0000"}, {"1200", "1796000000.1234"}} {
		j, e := makeJob("test", a.Prev, z[0], a.Merkle, z[1], fmt.Sprintf("%x", a.Network), a.Address, true, 1)
		if e != nil {
			return e
		}
		jobs = append(jobs, j)
	}
	ns := []uint64{0, 1, 9, 10, 99, 100, 99999, 100000, 1284729, 1249895218, 1<<32 - 1, 1 << 32, 1<<53 + 1, maxNonce}
	for _, j := range jobs {
		if e := ctx.Err(); e != nil {
			return e
		}
		out, e := g.Digests(j, ns)
		if e != nil {
			return e
		}
		if len(out) != len(ns) {
			return fmt.Errorf("GPU digest count mismatch")
		}
		for i, n := range ns {
			if out[i] != j.digest(n) {
				return fmt.Errorf("GPU digest self-test failed (height %s nonce %d)", j.Index, n)
			}
		}
	}
	var target [32]byte
	for i := 1; i < 32; i++ {
		target[i] = 255
	}
	if e := g.SetJob(a, target); e != nil {
		return e
	}
	actual, _, e := scanComplete(ctx, g, 0, 2048)
	if e != nil {
		return e
	}
	var expected []uint64
	for n := uint64(0); n < 2048; n++ {
		if meets(a.digest(n), target) {
			expected = append(expected, n)
		}
	}
	if fmt.Sprint(actual) != fmt.Sprint(expected) {
		return fmt.Errorf("GPU search self-test failed")
	}
	if e = g.SetJob(a, a.scanTarget()); e != nil {
		return e
	}
	actual, _, e = scanComplete(ctx, g, 1249895218, 1)
	if e != nil || len(actual) != 1 || actual[0] != 1249895218 {
		return fmt.Errorf("GPU mainnet block test failed: %v", e)
	}
	// Exercise the optimized scanner on full decimal nonce ranges, not just
	// the legacy digest kernel. Compare complete result sets and exact target
	// equality on actual hardware before connecting to the pool.
	for _, j := range jobs {
		for _, start := range []uint64{1234567890000000000, 1234567890099999500, maxNonce - 1023} {
			if e := g.SetJob(j, target); e != nil {
				return e
			}
			actual, _, e := scanComplete(ctx, g, start, 1024)
			if e != nil {
				return e
			}
			expected := []uint64(nil)
			for n := start; n < start+1024; n++ {
				if meets(j.digest(n), target) {
					expected = append(expected, n)
				}
			}
			if fmt.Sprint(actual) != fmt.Sprint(expected) {
				return fmt.Errorf("GPU high-nonce search self-test failed at %d", start)
			}
		}
		n := uint64(1234567890123456789)
		h := j.digest(n)
		if e := g.SetJob(j, h); e != nil {
			return e
		}
		actual, _, e := scanComplete(ctx, g, n, 1)
		if e != nil || len(actual) != 1 || actual[0] != n {
			return fmt.Errorf("GPU exact target self-test failed: %v", e)
		}
		for i := 31; i >= 0; i-- {
			h[i]--
			if h[i] != 255 {
				break
			}
		}
		if e := g.SetJob(j, h); e != nil {
			return e
		}
		actual, _, e = scanComplete(ctx, g, n, 1)
		if e != nil || len(actual) != 0 {
			return fmt.Errorf("GPU below-target self-test failed: %v", e)
		}
	}

	return nil
}
func adjustBatch(n uint32, elapsed time.Duration) uint32 {
	// Aim for about 80ms to keep desktop responsive and refresh jobs promptly.
	if elapsed <= 0 {
		return n
	}
	factor := 0.08 / elapsed.Seconds()
	if factor < 0.5 {
		factor = 0.5
	}
	if factor > 2 {
		factor = 2
	}
	v := uint32(float64(n) * factor)
	v = max(1024, min(v, maxBatch))
	return (v / 256) * 256
}
