package main

import (
	"bufio"
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

const poolHost = "f4pool.com"

var outputMu sync.Mutex

func logLine(tag, format string, a ...any) {
	outputMu.Lock()
	defer outputMu.Unlock()
	fmt.Printf("[%s] %-8s %s\n", time.Now().Format("15:04:05"), tag, fmt.Sprintf(format, a...))
}
func rateText(v float64) string {
	for _, u := range []string{"H/s", "kH/s", "MH/s", "GH/s", "TH/s"} {
		if v < 1000 || u == "TH/s" {
			return fmt.Sprintf("%.2f %s", v, u)
		}
		v /= 1000
	}
	return "0 H/s"
}

type counters struct{ hashes, accepted, rejected, stale, skipped, candidates, blocks, unknown atomic.Uint64 }

func (t *counters) summary() string {
	return fmt.Sprintf("accepted %d | rejected %d | stale %d | blocks %d | candidates %d | skipped %d | unknown %d", t.accepted.Load(), t.rejected.Load(), t.stale.Load(), t.blocks.Load(), t.candidates.Load(), t.skipped.Load(), t.unknown.Load())
}

type fatalGPU struct{ err error }

func (e fatalGPU) Error() string { return e.err.Error() }
func mineSession(ctx context.Context, g GPU, host string, port int, login string, t *counters, log func(string, ...any)) error {
	s, e := connect(ctx, host, port, log)
	if e != nil {
		return e
	}
	defer s.close()
	if e = s.authorize(login); e != nil {
		return e
	}
	var current *Job
	var nonce uint64
	batch := uint32(32768)
	var submitted int
	for ctx.Err() == nil {
		if e = s.drain(); e != nil {
			return e
		}
		j := s.job
		if current != j {
			current = j
			nonce, e = nonceStart()
			if e != nil {
				return e
			}
			submitted = 0
			if e = g.SetJob(j, j.scanTarget()); e != nil {
				return fatalGPU{e}
			}
		}
		if time.Since(s.jobAt) > 85*time.Second {
			return errors.New("no fresh pool job in 85 seconds")
		}
		if submitted >= maxJobShares || nonce > maxNonce {
			m, ok, e := s.next(250 * time.Millisecond)
			if e != nil {
				return e
			}
			if ok {
				if e = s.handle(m); e != nil {
					return e
				}
			}
			continue
		}
		count := batchCount(nonce, batch)
		started := time.Now()
		hits, work, e := scanComplete(ctx, g, nonce, count)
		if e != nil {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			return fatalGPU{e}
		}
		batch = adjustBatch(batch, time.Since(started))
		nonce += uint64(count)
		t.hashes.Add(work)
		if e = s.drain(); e != nil {
			return e
		}
		if !s.valid(j) {
			t.skipped.Add(uint64(len(hits)))
			continue
		}
		ordered, e := classify(j, s.job, hits)
		if e != nil {
			return fatalGPU{e}
		}
		for i, h := range ordered {
			if e = s.drain(); e != nil {
				return e
			}
			if !s.valid(j) || submitted >= maxJobShares {
				t.skipped.Add(uint64(len(ordered) - i))
				break
			}
			candidate := meets(h.Hash, networkTarget(j, s.job))
			// Never submit an ordinary old-job share after a replacement notification.
			// Valid block candidates may still be submitted on a retained job.
			if !candidate && (s.job != j || !meets(h.Hash, j.Share)) {
				t.skipped.Add(1)
				continue
			}
			if candidate {
				t.candidates.Add(1)
				log("BLOCK CANDIDATE | #%d | nonce %d | submitting", j.Height, h.Nonce)
			}
			m, e := s.request("mining.submit", []string{login, j.ID, "00000000", j.Timestamp, strconv.FormatUint(h.Nonce, 16)})
			submitted++
			if e != nil {
				t.unknown.Add(1)
				log("SHARE RESULT UNKNOWN | never resubmitting this nonce | %v", e)
				return e
			}
			if trueResult(m) {
				t.accepted.Add(1)
				log("SHARE ACCEPTED | #%d | D=%d | accepted %d", j.Height, j.Difficulty, t.accepted.Load())
				if m.Block != nil {
					hash, he := hash32(m.Block.Hash)
					if m.Block.State == "gateway-accepted" && m.Block.Height == j.Height && he == nil && hash == h.Hash {
						t.blocks.Add(1)
						log("*** BLOCK FOUND / GATEWAY ACCEPTED *** | #%d | %s | awaiting confirmations", m.Block.Height, m.Block.Hash)
					} else {
						log("BLOCK RESULT | %s | %s | verify pool logs", m.Block.State, m.Block.Hash)
					}
				} else if candidate {
					log("Candidate share accepted; no block acknowledgement (not counted as a block)")
				}
			} else {
				code, text := rpcError(m)
				if code == "21" {
					t.stale.Add(1)
					submitted = maxJobShares
					log("STALE SHARE | #%d | %s", j.Height, text)
				} else {
					t.rejected.Add(1)
					log("SHARE REJECTED | #%d | code %s | %s", j.Height, code, text)
				}
			}
		}
	}
	return ctx.Err()
}
func runWorker(ctx context.Context, g GPU, tag, login string, port int, t *counters) error {
	log := func(f string, a ...any) { logLine(tag, f, a...) }
	delay := time.Second
	for ctx.Err() == nil {
		started := time.Now()
		log("CONNECTING | %s:%d", poolHost, port)
		e := mineSession(ctx, g, poolHost, port, login, t, log)
		if ctx.Err() != nil {
			return nil
		}
		var perm permanentError
		var fatal fatalGPU
		if errors.As(e, &perm) || errors.As(e, &fatal) {
			return e
		}
		if time.Since(started) > time.Minute {
			delay = time.Second
		}
		log("DISCONNECTED | %v | retry in %s", e, delay)
		select {
		case <-ctx.Done():
			return nil
		case <-time.After(delay):
		}
		delay = min(delay*2, 30*time.Second)
	}
	return nil
}
func reportStats(ctx context.Context, ts []*counters, ids []int) {
	tick := time.NewTicker(5 * time.Second)
	defer tick.Stop()
	last := time.Now()
	prev := make([]uint64, len(ts))
	for {
		select {
		case <-ctx.Done():
			return
		case now := <-tick.C:
			var combined float64
			var accepted, rejected, stale, blocks uint64
			for i, t := range ts {
				hashes := t.hashes.Load()
				rate := float64(hashes-prev[i]) / now.Sub(last).Seconds()
				prev[i] = hashes
				combined += rate
				accepted += t.accepted.Load()
				rejected += t.rejected.Load()
				stale += t.stale.Load()
				blocks += t.blocks.Load()
				logLine(fmt.Sprintf("GPU%d", ids[i]), "HASHRATE %s | %s", rateText(rate), t.summary())
			}
			if len(ts) > 1 {
				logLine("TOTAL", "HASHRATE %s | accepted %d | rejected %d | stale %d | blocks %d", rateText(combined), accepted, rejected, stale, blocks)
			}
			last = now
		}
	}
}
func benchmark(ctx context.Context, g GPU, seconds float64) error {
	j := refs()[0]
	if e := g.SetJob(j, j.scanTarget()); e != nil {
		return e
	}
	start := time.Now()
	nonce, e := nonceStart()
	if e != nil {
		return e
	}
	var work uint64
	batch := uint32(32768)
	for time.Since(start).Seconds() < seconds && ctx.Err() == nil {
		t := time.Now()
		count := batchCount(nonce, batch)
		_, n, e := scanComplete(ctx, g, nonce, count)
		if e != nil {
			return e
		}
		nonce += uint64(count)
		work += n
		batch = adjustBatch(batch, time.Since(t))
	}
	fmt.Printf("Offline benchmark: %s (%d hashes). No pool connection.\n", rateText(float64(work)/time.Since(start).Seconds()), work)
	return nil
}
func run() error {
	list := flag.Bool("list-gpus", false, "list available OpenCL GPUs without mining")
	cpu := flag.Bool("cpu-self-test", false, "verify reference hashes without connecting or opening a GPU")
	self := flag.Bool("self-test", false, "test all detected OpenCL GPUs, without mining")
	bench := flag.Float64("benchmark", 0, "offline benchmark in seconds on each detected GPU")
	gpuID := flag.Int("gpu", -1, "select one GPU for offline benchmark or self-test")
	mode := flag.String("kernel", "fast", "OpenCL kernel: fast or legacy (compatibility)")
	profile := flag.String("profile", "", "start an existing named profile explicitly")
	flag.Parse()
	kernelMode = strings.ToLower(*mode)
	if kernelMode != "fast" && kernelMode != "legacy" {
		return errors.New("--kernel must be fast or legacy")
	}
	if *gpuID < -1 || (*gpuID >= 0 && !*self && *bench <= 0) {
		return errors.New("--gpu requires --benchmark or --self-test")
	}
	if flag.NArg() != 0 || *bench < 0 || *bench > 600 {
		return errors.New("invalid argument (benchmark range 0..600 seconds)")
	}
	fmt.Printf("\n============================================================\n  F4POOL | WINEX GPU MINER v%s | NVIDIA + AMD OpenCL\n============================================================\n", version)
	if e := cpuSelfTest(); e != nil {
		return e
	}
	fmt.Println("PASS: CPU reference hashes (including WINEX mainnet block #1)")
	fmt.Printf("Kernel mode: %s\n", kernelMode)
	if *cpu {
		return nil
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	ds, e := devices()
	if e != nil {
		return e
	}
	fmt.Println("Detected OpenCL GPUs:")
	for i, d := range ds {
		fmt.Printf("  GPU%d: %s | %s | %s\n", i, d.Name, d.Vendor, d.Version)
	}
	if *list {
		return nil
	}
	var p Profile
	var ids []int
	if *self || *bench > 0 {
		if *gpuID >= len(ds) {
			return errors.New("GPU index out of range")
		}
		for i := range ds {
			if *gpuID < 0 || *gpuID == i {
				ids = append(ids, i)
			}
		}
	} else {
		path, e := configPath()
		if e != nil {
			return e
		}
		settings, e := loadSettings(path)
		if e != nil {
			return fmt.Errorf("cannot read saved profiles %s (not overwritten): %w", path, e)
		}
		p, ids, e = chooseProfile(bufio.NewReader(os.Stdin), &settings, ds, path, *profile)
		if errors.Is(e, io.EOF) {
			return nil
		}
		if e != nil {
			return e
		}
		fmt.Printf("\nProfile: %s | %s | %s:%d\nWallet: %s\nWorker: %s\nPress Ctrl+C to stop.\n", p.Name, p.Mode, poolHost, p.port(), p.Wallet, p.Worker)
	}
	// Compile and verify each chosen GPU before making any pool connections.
	var gs []GPU
	defer func() {
		for _, g := range gs {
			g.Close()
		}
	}()
	for _, i := range ids {
		if ctx.Err() != nil {
			return nil
		}
		fmt.Printf("Initializing GPU%d: %s (driver compiles embedded kernel)\n", i, ds[i].Name)
		g, e := openGPU(ds[i])
		if e != nil {
			return fmt.Errorf("GPU%d: %w", i, e)
		}
		gs = append(gs, g)
		if e = gpuSelfTest(ctx, g); e != nil {
			return fmt.Errorf("GPU%d: %w", i, e)
		}
		fmt.Printf("PASS: GPU%d digest and nonce-search self-tests\n", i)
	}
	if *bench > 0 {
		for i, g := range gs {
			fmt.Printf("GPU%d ", ids[i])
			if e = benchmark(ctx, g, *bench); e != nil {
				return e
			}
		}
		return nil
	}
	if *self {
		return nil
	}
	workerCtx, cancel := context.WithCancel(ctx)
	defer cancel()
	ts := make([]*counters, len(gs))
	for i := range ts {
		ts[i] = &counters{}
	}
	done := make(chan struct{})
	go func() { reportStats(workerCtx, ts, ids); close(done) }()
	var wg sync.WaitGroup
	errs := make(chan error, len(gs))
	for i, g := range gs {
		wg.Add(1)
		go func(i int, g GPU) {
			defer wg.Done()
			tag := fmt.Sprintf("GPU%d", ids[i])
			name := p.Worker
			if len(gs) > 1 {
				name += fmt.Sprintf("-g%d", ids[i])
			}
			if err := runWorker(workerCtx, g, tag, p.Wallet+"."+name, p.port(), ts[i]); err != nil {
				errs <- fmt.Errorf("%s: %w", tag, err)
				logLine(tag, "GPU SESSION STOPPED | %v | other GPUs continue", err)
			}
		}(i, g)
	}
	wg.Wait()
	cancel()
	<-done
	close(errs)
	fmt.Println("\nMining stopped. Session totals:")
	for i, t := range ts {
		fmt.Printf("  GPU%d: %s\n", ids[i], t.summary())
	}
	for e := range errs {
		return e
	}
	return nil
}
func main() {
	if e := run(); e != nil {
		fmt.Fprintln(os.Stderr, "ERROR:", e)
		os.Exit(1)
	}
}
