package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"math/bits"
	"regexp"
	"sort"
	"strconv"
)

const version = "0.3.0"

// The currently deployed pool explicitly requires this protocol identifier.
// Keep the compatible wire identifier; the local UI reports the actual OpenCL backend.
const wireAgent = "F4Pool-WNX-CUDA/0.2.0"
const maxNonce = uint64(1<<63 - 1)
const forkHeight = 1200
const maxJobShares = 4096

var walletRE = regexp.MustCompile(`^WNX[0-9A-F]{32}$`)
var timestampRE = regexp.MustCompile(`^[0-9]{1,20}\.[0-9]{4}$`)
var heightRE = regexp.MustCompile(`^[1-9][0-9]{0,18}$`)
var nameRE = regexp.MustCompile(`^[A-Za-z0-9_-]{1,32}$`)

type Job struct {
	ID, Prev, Index, Merkle, Timestamp, Address string
	Height                                      uint64
	Difficulty                                  uint64
	Bits                                        int
	Network, Share                              [32]byte
	Prefix, Salt                                string
	Clean                                       bool
}

func difficultyBits(d uint64) (int, error) {
	if d < 1 || d > 65536 || d&(d-1) != 0 {
		return 0, fmt.Errorf("unsupported share difficulty %d (expected power of two, 1..65536)", d)
	}
	return 15 + bits.Len64(d), nil
}
func hash32(s string) ([32]byte, error) {
	var a [32]byte
	if len(s) != 64 {
		return a, fmt.Errorf("invalid hash length")
	}
	_, e := hex.Decode(a[:], []byte(s))
	return a, e
}
func makeJob(id, prev, index, merkle, ts, target, address string, clean bool, diff uint64) (*Job, error) {
	b, e := difficultyBits(diff)
	if e != nil {
		return nil, e
	}
	if len(id) == 0 || len(id) > 128 || !heightRE.MatchString(index) || !timestampRE.MatchString(ts) || !walletRE.MatchString(address) {
		return nil, fmt.Errorf("invalid WINEX job fields")
	}
	height, e := strconv.ParseUint(index, 10, 63)
	if e != nil {
		return nil, e
	}
	if _, e = hash32(prev); e != nil {
		return nil, e
	}
	if _, e = hash32(merkle); e != nil {
		return nil, e
	}
	net, e := hash32(target)
	if e != nil || net == ([32]byte{}) {
		return nil, fmt.Errorf("invalid network target")
	}
	j := &Job{ID: id, Prev: prev, Index: index, Merkle: merkle, Timestamp: ts, Address: address, Height: height, Difficulty: diff, Bits: b, Network: net, Clean: clean}
	for i := b; i < 256; i++ {
		j.Share[i/8] |= 1 << uint(7-i%8)
	}
	j.Prefix = fmt.Sprintf("%s:%s:%s:%s:%s:", index, prev, merkle, address, ts)
	salt := sha256.Sum256([]byte(address + j.Prefix[:16]))
	j.Salt = hex.EncodeToString(salt[:])
	return j, nil
}
func parseJob(p []json.RawMessage, d uint64) (*Job, error) {
	if len(p) != 9 {
		return nil, fmt.Errorf("expected nine WINEX job parameters")
	}
	s := make([]string, 9)
	for _, i := range []int{0, 1, 2, 3, 4, 5, 7, 8} {
		if e := json.Unmarshal(p[i], &s[i]); e != nil {
			return nil, e
		}
	}
	var clean bool
	if e := json.Unmarshal(p[6], &clean); e != nil || string(p[6]) == "null" || s[8] != "winex-pow-v1" {
		return nil, fmt.Errorf("not winex-pow-v1 protocol")
	}
	return makeJob(s[0], s[1], s[2], s[3], s[4], s[5], s[7], clean, d)
}
func (j *Job) digest(n uint64) [32]byte {
	a := sha256.Sum256([]byte(j.Prefix + strconv.FormatUint(n, 10)))
	return sha256.Sum256([]byte(hex.EncodeToString(a[:]) + j.Salt))
}
func maxTarget(a, b [32]byte) [32]byte {
	if bytes.Compare(a[:], b[:]) < 0 {
		return b
	}
	return a
}
func meets(a, b [32]byte) bool      { return bytes.Compare(a[:], b[:]) <= 0 }
func (j *Job) scanTarget() [32]byte { return maxTarget(j.Network, j.Share) }
func sameHeader(a, b *Job) bool {
	return a != nil && b != nil && a.Height == b.Height && a.Prev == b.Prev && a.Merkle == b.Merkle && a.Address == b.Address
}
func networkTarget(j, latest *Job) [32]byte {
	if j.Height < forkHeight && sameHeader(j, latest) {
		return maxTarget(j.Network, latest.Network)
	}
	return j.Network
}

type Hit struct {
	Nonce     uint64
	Hash      [32]byte
	Candidate bool
}

func classify(j, latest *Job, ns []uint64) ([]Hit, error) {
	t := networkTarget(j, latest)
	out := make([]Hit, 0, len(ns))
	seen := map[uint64]bool{}
	for _, n := range ns {
		if n > maxNonce || seen[n] {
			return nil, fmt.Errorf("invalid or duplicate GPU nonce")
		}
		seen[n] = true
		h := j.digest(n)
		if !meets(h, j.scanTarget()) {
			return nil, fmt.Errorf("GPU produced incorrect share; refusing to submit")
		}
		out = append(out, Hit{n, h, meets(h, t)})
	}
	sort.SliceStable(out, func(i, k int) bool { return out[i].Candidate && !out[k].Candidate })
	return out, nil
}
func refs() []*Job {
	p := "00003789c9e082b2310f3212f4af4aa6daded8d3e8861285ea6c74fd37cfd1a4"
	t := "0000ffffffffffffffffffffffffffffffffffffffffffffffffffffffffffff"
	a, e := makeJob("ref1", p, "1", "879ea5b070d23edb1e8adb304c589c66192c5ff882aab6c97f79a6cb95c167d7", "1792676880.2285", t, "WNX8D4B5CED15F50A144899A8B3551C8CD4", true, 1)
	if e != nil {
		panic(e)
	}
	b, e := makeJob("ref2", p, "46", "19c953d653b9c618dd9ac292b1583d72555f44812bfc32673fa2227268af2444", "1740000000.1230", t, "WNX0123456789ABCDEF0123456789ABCDEF", true, 1)
	if e != nil {
		panic(e)
	}
	return []*Job{a, b}
}
func cpuSelfTest() error {
	j := refs()
	if fmt.Sprintf("%x", j[0].digest(1249895218)) != "0000000f625c7586bf209fa0d1d802f8bfdcc609fc5944eb1c66db545bb8ddab" || fmt.Sprintf("%x", j[1].digest(1284729)) != "ed6d4fbffdfe66321c1caeb465bfab0f3955054c703a882afc7c710f479fd336" {
		return fmt.Errorf("CPU reference mismatch")
	}
	return nil
}
