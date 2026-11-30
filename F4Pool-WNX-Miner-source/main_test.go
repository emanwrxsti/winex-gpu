package main

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"
)

func TestReferencesAndFork(t *testing.T) {
	if e := cpuSelfTest(); e != nil {
		t.Fatal(e)
	}
	for _, x := range []struct {
		d    uint64
		bits int
	}{{1, 16}, {32768, 31}, {65536, 32}} {
		b, e := difficultyBits(x.d)
		if e != nil || b != x.bits {
			t.Fatalf("bad difficulty %d %d %v", x.d, b, e)
		}
	}
	for _, d := range []uint64{0, 3, 65537} {
		if _, e := difficultyBits(d); e == nil {
			t.Fatal("accepted invalid difficulty", d)
		}
	}
	a := refs()[0]
	b := *a
	b.Network = [32]byte{}
	b.Network[0] = 0xff
	if networkTarget(a, &b) != b.Network {
		t.Fatal("pre-fork target update not applied")
	}
	a.Height = 1200
	b.Height = 1200
	if networkTarget(a, &b) != a.Network {
		t.Fatal("post-fork incorrectly used later target")
	}
	a = refs()[0]
	h := a.digest(1249895218)
	a.Network = h
	hits, e := classify(a, a, []uint64{1249895218})
	if e != nil || len(hits) != 1 || !hits[0].Candidate {
		t.Fatal("mainnet candidate missing", e)
	}
	if _, e = classify(a, a, []uint64{1249895218, 1249895218}); e == nil {
		t.Fatal("duplicate GPU nonce accepted")
	}
	if _, e = classify(a, a, []uint64{0}); e == nil {
		t.Fatal("invalid GPU digest accepted")
	}
}

type testGPU struct {
	job    *Job
	target [32]byte
	all    bool
	bad    bool
}

func (g *testGPU) SetJob(j *Job, t [32]byte) error { g.job = j; g.target = t; return nil }
func (g *testGPU) Scan(start uint64, count uint32) ([]uint64, uint32, error) {
	var out []uint64
	var total uint32
	for i := uint32(0); i < count; i++ {
		n := start + uint64(i)
		if g.all || meets(g.job.digest(n), g.target) {
			total++
			if len(out) < resultCap {
				out = append(out, n)
			}
		}
	}
	if g.bad && len(out) > 0 {
		out[0] = start + uint64(count)
	}
	return out, total, nil
}
func (g *testGPU) Digests(j *Job, ns []uint64) ([][32]byte, error) {
	var out [][32]byte
	for _, n := range ns {
		out = append(out, j.digest(n))
	}
	return out, nil
}
func (g *testGPU) Close() {}
func TestScanOverflowAndSelfTest(t *testing.T) {
	ctx := context.Background()
	g := &testGPU{}
	if e := gpuSelfTest(ctx, g); e != nil {
		t.Fatal(e)
	}
	g.all = true
	hits, work, e := scanComplete(ctx, g, 100, 8193)
	if e != nil || len(hits) != 8193 || hits[0] != 100 || hits[8192] != 8292 || work <= 8193 {
		t.Fatal("overflow scan failed", len(hits), work, e)
	}
	g.bad = true
	if _, _, e = scanComplete(ctx, g, 100, 1); e == nil {
		t.Fatal("out of range hit accepted")
	}
	if _, _, e = scanComplete(ctx, g, maxNonce, 2); e == nil {
		t.Fatal("nonce range overflow accepted")
	}
}
func TestSavedProfiles(t *testing.T) {
	path := filepath.Join(t.TempDir(), "F4Pool", "profiles.json")
	ds := []Device{{1, "RTX test", "NVIDIA", "OpenCL 3.0"}, {2, "Radeon test", "AMD", "OpenCL 2.0"}}
	var s Settings
	p, ids, e := chooseProfile(bufio.NewReader(strings.NewReader("\nHome\n2\nWNX0123456789abcdef0123456789abcdef\nRig\nA\n")), &s, ds, path, "")
	if e != nil || p.Mode != "SOLO" || p.port() != 4461 || p.Wallet != "WNX0123456789ABCDEF0123456789ABCDEF" || !reflect.DeepEqual(ids, []int{0, 1}) {
		t.Fatal("create profile failed", p, ids, e)
	}
	loaded, e := loadSettings(path)
	if e != nil || loaded.Last != "Home" || len(loaded.Profiles) != 1 {
		t.Fatal("save/read profile failed", e)
	}
	p, ids, e = chooseProfile(bufio.NewReader(strings.NewReader("N\nOther\n1\nWNX8D4B5CED15F50A144899A8B3551C8CD4\n\n2\n")), &loaded, ds, path, "")
	if e != nil || p.port() != 4460 || !reflect.DeepEqual(ids, []int{1}) {
		t.Fatal("second profile failed", p, ids, e)
	}
	loaded, e = loadSettings(path)
	if e != nil || len(loaded.Profiles) != 2 || loaded.Last != "Other" {
		t.Fatal("second save failed", e)
	}
	p, ids, e = chooseProfile(bufio.NewReader(strings.NewReader("\n")), &loaded, ds, path, "")
	if e != nil || p.Name != "Other" || ids[0] != 1 {
		t.Fatal("last profile failed", p, e)
	}
	if _, e = selectedDevices(p, ds[:1]); e == nil {
		t.Fatal("missing GPU not detected")
	}
	b, e := os.ReadFile(path)
	if e != nil || strings.Contains(string(b), "private_key") {
		t.Fatal("profile contents", e)
	}
}
func notify(j *Job) map[string]any {
	return map[string]any{"id": nil, "method": "mining.notify", "params": []any{j.ID, j.Prev, j.Index, j.Merkle, j.Timestamp, fmt.Sprintf("%x", j.Network), j.Clean, j.Address, "winex-pow-v1"}}
}
func TestStratumMock(t *testing.T) {
	a := refs()[0]
	login := a.Address + ".Rig"
	ls, e := net.Listen("tcp", "127.0.0.1:0")
	if e != nil {
		t.Fatal(e)
	}
	defer ls.Close()
	errs := make(chan error, 1)
	go func() {
		errs <- func() error {
			c, e := ls.Accept()
			if e != nil {
				return e
			}
			defer c.Close()
			_ = c.SetDeadline(time.Now().Add(8 * time.Second))
			r := bufio.NewReader(c)
			recv := func(method string, params []string) (uint64, error) {
				b, e := r.ReadBytes('\n')
				if e != nil {
					return 0, e
				}
				var m struct {
					ID     uint64
					Method string
					Params []string
				}
				if e = json.Unmarshal(b, &m); e != nil {
					return 0, e
				}
				if m.Method != method || !reflect.DeepEqual(m.Params, params) {
					return 0, fmt.Errorf("unexpected request %s %v", m.Method, m.Params)
				}
				return m.ID, nil
			}
			send := func(v ...any) error {
				var b []byte
				for _, x := range v {
					raw, e := json.Marshal(x)
					if e != nil {
						return e
					}
					b = append(b, raw...)
					b = append(b, '\n')
				}
				_, e := c.Write(b[:5])
				if e != nil {
					return e
				}
				_, e = c.Write(b[5:])
				return e
			}
			id, e := recv("mining.subscribe", []string{wireAgent})
			if e != nil {
				return e
			}
			if e = send(map[string]any{"id": id, "result": []any{[]any{}, "00000000", 4}, "error": nil}); e != nil {
				return e
			}
			id, e = recv("mining.authorize", []string{login, "x"})
			if e != nil {
				return e
			}
			if e = send(map[string]any{"id": id, "result": true, "error": nil}, map[string]any{"method": "mining.set_difficulty", "params": []int{1}}, notify(a)); e != nil {
				return e
			}
			id, e = recv("mining.submit", []string{login, a.ID, "00000000", a.Timestamp, fmt.Sprintf("%x", uint64(1249895218))})
			if e != nil {
				return e
			}
			b := *a
			b.ID = "next"
			b.Timestamp = "1792676880.2286"
			b.Clean = true
			if e = send(notify(&b), map[string]any{"id": id, "result": true, "error": nil, "wnx_block": map[string]any{"state": "gateway-accepted", "height": 1, "hash": fmt.Sprintf("%x", a.digest(1249895218))}}); e != nil {
				return e
			}
			id, e = recv("mining.submit", []string{login, b.ID, "00000000", b.Timestamp, "1"})
			if e != nil {
				return e
			}
			return send(map[string]any{"id": id, "result": false, "error": map[string]any{"code": 21, "message": "stale"}})
		}()
	}()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	s, e := connect(ctx, "127.0.0.1", ls.Addr().(*net.TCPAddr).Port, func(string, ...any) {})
	if e != nil {
		t.Fatal(e)
	}
	defer s.close()
	if e = s.authorize(login); e != nil {
		t.Fatal(e)
	}
	if s.job.ID != a.ID {
		t.Fatal("bad job")
	}
	old := s.job
	m, e := s.request("mining.submit", []string{login, a.ID, "00000000", a.Timestamp, fmt.Sprintf("%x", uint64(1249895218))})
	if e != nil || !trueResult(m) || m.Block == nil || m.Block.State != "gateway-accepted" {
		t.Fatal("block ack failed", m, e)
	}
	if s.job.ID != "next" || s.valid(old) {
		t.Fatal("clean job invalidation failed")
	}
	m, e = s.request("mining.submit", []string{login, s.job.ID, "00000000", s.job.Timestamp, "1"})
	code, _ := rpcError(m)
	if e != nil || trueResult(m) || code != "21" {
		t.Fatal("stale handling failed", m, e)
	}
	if e = <-errs; e != nil {
		t.Fatal(e)
	}
}
