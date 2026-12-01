//go:build windows && amd64

package main

import (
	_ "embed"
	"encoding/binary"
	"fmt"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"syscall"
	"unsafe"
)

//go:embed wnx.cl
var kernelSource string
var clOnce sync.Once
var clErr error
var clProcs map[string]uintptr
var clDLL *syscall.DLL

func loadCL() error {
	clOnce.Do(func() {
		// Load only the graphics driver's system OpenCL loader, never a DLL from CWD.
		kernel32 := syscall.NewLazyDLL("kernel32.dll")
		getDir := kernel32.NewProc("GetSystemDirectoryW")
		buf := make([]uint16, 32768)
		n, _, e := getDir.Call(uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)))
		if n == 0 || n >= uintptr(len(buf)) {
			clErr = fmt.Errorf("GetSystemDirectoryW failed: %v", e)
			return
		}
		clDLL, clErr = syscall.LoadDLL(filepath.Join(syscall.UTF16ToString(buf[:n]), "OpenCL.dll"))
		if clErr != nil {
			clErr = fmt.Errorf("OpenCL driver runtime unavailable. Install/update your NVIDIA or AMD graphics driver: %w", clErr)
			return
		}
		clProcs = map[string]uintptr{}
		for _, name := range strings.Fields("clGetPlatformIDs clGetDeviceIDs clGetDeviceInfo clCreateContext clCreateCommandQueue clCreateProgramWithSource clBuildProgram clGetProgramBuildInfo clCreateKernel clCreateBuffer clSetKernelArg clEnqueueWriteBuffer clEnqueueReadBuffer clEnqueueNDRangeKernel clReleaseMemObject clReleaseKernel clReleaseProgram clReleaseCommandQueue clReleaseContext") {
			p, e := clDLL.FindProc(name)
			if e != nil {
				clErr = e
				return
			}
			clProcs[name] = p.Addr()
		}
	})
	return clErr
}

// The foreign calls below are synchronous; host pointers are never retained by
// OpenCL. Mark pointer-sized arguments as escaping and alive through each call.
//
//go:uintptrescapes
func cl(name string, args ...uintptr) uintptr {
	r, _, _ := syscall.SyscallN(clProcs[name], args...)
	return r
}
func clStatus(name string, r uintptr) error {
	if int32(r) != 0 {
		return fmt.Errorf("%s failed (OpenCL %d)", name, int32(r))
	}
	return nil
}
func clCreated(name string, h uintptr, code int32) error {
	if code != 0 || h == 0 {
		return fmt.Errorf("%s failed (OpenCL %d, handle %x)", name, code, h)
	}
	return nil
}
func deviceInfo(id uintptr, param uintptr) (string, error) {
	var n uintptr
	if e := clStatus("clGetDeviceInfo", cl("clGetDeviceInfo", id, param, 0, 0, uintptr(unsafe.Pointer(&n)))); e != nil {
		return "", e
	}
	if n == 0 || n > 65536 {
		return "", fmt.Errorf("invalid device info length")
	}
	b := make([]byte, n)
	if e := clStatus("clGetDeviceInfo", cl("clGetDeviceInfo", id, param, n, uintptr(unsafe.Pointer(&b[0])), 0)); e != nil {
		return "", e
	}
	return strings.TrimRight(string(b), "\x00"), nil
}
func devices() ([]Device, error) {
	if e := loadCL(); e != nil {
		return nil, e
	}
	var n uint32
	if e := clStatus("clGetPlatformIDs", cl("clGetPlatformIDs", 0, 0, uintptr(unsafe.Pointer(&n)))); e != nil {
		return nil, fmt.Errorf("no usable OpenCL driver platform: %w", e)
	}
	if n == 0 || n > 128 {
		return nil, fmt.Errorf("no usable OpenCL platforms")
	}
	platforms := make([]uintptr, n)
	if e := clStatus("clGetPlatformIDs", cl("clGetPlatformIDs", uintptr(n), uintptr(unsafe.Pointer(&platforms[0])), 0)); e != nil {
		return nil, e
	}
	var ds []Device
	seen := map[uintptr]bool{}
	for _, p := range platforms {
		var count uint32
		r := cl("clGetDeviceIDs", p, 4, 0, 0, uintptr(unsafe.Pointer(&count))) // CL_DEVICE_TYPE_GPU
		if int32(r) == -1 {
			continue
		}
		if e := clStatus("clGetDeviceIDs", r); e != nil {
			return nil, e
		}
		if count == 0 {
			continue
		}
		if count > 256 {
			return nil, fmt.Errorf("invalid GPU count")
		}
		ids := make([]uintptr, count)
		if e := clStatus("clGetDeviceIDs", cl("clGetDeviceIDs", p, 4, uintptr(count), uintptr(unsafe.Pointer(&ids[0])), 0)); e != nil {
			return nil, e
		}
		for _, id := range ids {
			if seen[id] {
				continue
			}
			seen[id] = true
			name, e := deviceInfo(id, 0x102b)
			if e != nil {
				return nil, e
			}
			vendor, e := deviceInfo(id, 0x102c)
			if e != nil {
				return nil, e
			}
			ver, e := deviceInfo(id, 0x102f)
			if e != nil {
				return nil, e
			}
			ds = append(ds, Device{id, name, vendor, ver})
		}
	}
	if len(ds) == 0 {
		return nil, fmt.Errorf("no OpenCL GPU found; install the full graphics driver (CPU mining is disabled)")
	}
	return ds, nil
}

type openCLGPU struct {
	context, queue, program, scan, digests                   uintptr
	prefix, salt, target, hits, counter, nonceBuf, digestBuf uintptr
	prefixLen                                                int32
	fast, fastBuf                                            uintptr
	job                                                      *Job
	cached                                                   preparedFast
	cachedOK                                                 bool
	buffers                                                  []uintptr
}

func openGPU(d Device) (out GPU, err error) {
	if err = loadCL(); err != nil {
		return nil, err
	}
	g := &openCLGPU{}
	defer func() {
		if err != nil {
			g.Close()
		}
	}()
	var code int32
	id := d.ID
	g.context = cl("clCreateContext", 0, 1, uintptr(unsafe.Pointer(&id)), 0, 0, uintptr(unsafe.Pointer(&code)))
	if err = clCreated("clCreateContext", g.context, code); err != nil {
		return nil, err
	}
	g.queue = cl("clCreateCommandQueue", g.context, id, 0, uintptr(unsafe.Pointer(&code)))
	if err = clCreated("clCreateCommandQueue", g.queue, code); err != nil {
		return nil, err
	}
	source := kernelSource
	if kernelMode == "legacy" {
		source = "// WINEX legacy mode\n#define WNX_DISABLE_FAST 1\n" + source
	}
	src := []byte(source)
	size := uintptr(len(src))
	ptr := &src[0]
	// clCreateProgramWithSource copies the source synchronously. Pin nested data.
	var pin runtime.Pinner
	pin.Pin(ptr)
	g.program = cl("clCreateProgramWithSource", g.context, 1, uintptr(unsafe.Pointer(&ptr)), uintptr(unsafe.Pointer(&size)), uintptr(unsafe.Pointer(&code)))
	pin.Unpin()
	runtime.KeepAlive(src)
	if err = clCreated("clCreateProgramWithSource", g.program, code); err != nil {
		return nil, err
	}
	options := []byte("-cl-std=CL1.2\x00")
	if err = clStatus("clBuildProgram", cl("clBuildProgram", g.program, 1, uintptr(unsafe.Pointer(&id)), uintptr(unsafe.Pointer(&options[0])), 0, 0)); err != nil {
		var n uintptr
		cl("clGetProgramBuildInfo", g.program, id, 0x1183, 0, 0, uintptr(unsafe.Pointer(&n)))
		if n > 0 && n < 262144 {
			b := make([]byte, n)
			if cl("clGetProgramBuildInfo", g.program, id, 0x1183, n, uintptr(unsafe.Pointer(&b[0])), 0) == 0 {
				err = fmt.Errorf("%w\nDriver build log: %s", err, strings.TrimRight(string(b), "\x00"))
			}
		}
		return nil, err
	}
	for _, k := range []struct {
		name string
		h    *uintptr
	}{{"wnx_scan", &g.scan}, {"wnx_digests", &g.digests}} {
		s := []byte(k.name + "\x00")
		*k.h = cl("clCreateKernel", g.program, uintptr(unsafe.Pointer(&s[0])), uintptr(unsafe.Pointer(&code)))
		if err = clCreated("clCreateKernel "+k.name, *k.h, code); err != nil {
			return nil, err
		}
	}
	if kernelMode != "legacy" {
		s := []byte("wnx_fast_scan\x00")
		g.fast = cl("clCreateKernel", g.program, uintptr(unsafe.Pointer(&s[0])), uintptr(unsafe.Pointer(&code)))
		if err = clCreated("clCreateKernel wnx_fast_scan", g.fast, code); err != nil {
			return nil, err
		}
		g.fastBuf = cl("clCreateBuffer", g.context, 4, fastWords*4, 0, uintptr(unsafe.Pointer(&code)))
		if err = clCreated("clCreateBuffer fast", g.fastBuf, code); err != nil {
			return nil, err
		}
		g.buffers = append(g.buffers, g.fastBuf)
	}

	for _, b := range []struct {
		h           *uintptr
		size, flags uintptr
	}{{&g.prefix, 256, 4}, {&g.salt, 64, 4}, {&g.target, 32, 4}, {&g.hits, resultCap * 8, 2}, {&g.counter, 4, 1}, {&g.nonceBuf, 64 * 8, 4}, {&g.digestBuf, 64 * 32, 2}} {
		*b.h = cl("clCreateBuffer", g.context, b.flags, b.size, 0, uintptr(unsafe.Pointer(&code)))
		if err = clCreated("clCreateBuffer", *b.h, code); err != nil {
			return nil, err
		}
		g.buffers = append(g.buffers, *b.h)
	}
	return g, nil
}
func (g *openCLGPU) Close() {
	for _, h := range g.buffers {
		cl("clReleaseMemObject", h)
	}
	g.buffers = nil
	for _, v := range []struct {
		f string
		h *uintptr
	}{{"clReleaseKernel", &g.fast}, {"clReleaseKernel", &g.scan}, {"clReleaseKernel", &g.digests}, {"clReleaseProgram", &g.program}, {"clReleaseCommandQueue", &g.queue}, {"clReleaseContext", &g.context}} {
		if *v.h != 0 {
			cl(v.f, *v.h)
			*v.h = 0
		}
	}
}
func (g *openCLGPU) write(h uintptr, b []byte) error {
	if len(b) == 0 {
		return nil
	}
	return clStatus("clEnqueueWriteBuffer", cl("clEnqueueWriteBuffer", g.queue, h, 1, 0, uintptr(len(b)), uintptr(unsafe.Pointer(&b[0])), 0, 0, 0))
}
func (g *openCLGPU) read(h uintptr, b []byte) error {
	if len(b) == 0 {
		return nil
	}
	return clStatus("clEnqueueReadBuffer", cl("clEnqueueReadBuffer", g.queue, h, 1, 0, uintptr(len(b)), uintptr(unsafe.Pointer(&b[0])), 0, 0, 0))
}
func (g *openCLGPU) SetJob(j *Job, t [32]byte) error {
	if len(j.Prefix) > 256 || len(j.Prefix) < 16 || len(j.Salt) != 64 {
		return fmt.Errorf("job exceeds kernel input bounds")
	}
	g.prefixLen = int32(len(j.Prefix))
	g.job = j
	g.cachedOK = false
	if e := g.write(g.prefix, []byte(j.Prefix)); e != nil {
		return e
	}
	if e := g.write(g.salt, []byte(j.Salt)); e != nil {
		return e
	}
	var b [32]byte
	for i := 0; i < 8; i++ {
		binary.LittleEndian.PutUint32(b[i*4:], binary.BigEndian.Uint32(t[i*4:]))
	}
	return g.write(g.target, b[:])
}

// Kernel arguments are copied before clSetKernelArg returns.
func setMem(k uintptr, i int, h uintptr) error {
	return clStatus("clSetKernelArg(mem)", cl("clSetKernelArg", k, uintptr(i), 8, uintptr(unsafe.Pointer(&h))))
}
func setU32(k uintptr, i int, v uint32) error {
	return clStatus("clSetKernelArg(u32)", cl("clSetKernelArg", k, uintptr(i), 4, uintptr(unsafe.Pointer(&v))))
}
func setU64(k uintptr, i int, v uint64) error {
	return clStatus("clSetKernelArg(u64)", cl("clSetKernelArg", k, uintptr(i), 8, uintptr(unsafe.Pointer(&v))))
}
func (g *openCLGPU) run(k uintptr, n uint32) error {
	size := uintptr(n)
	return clStatus("clEnqueueNDRangeKernel", cl("clEnqueueNDRangeKernel", g.queue, k, 1, 0, uintptr(unsafe.Pointer(&size)), 0, 0, 0, 0))
}
func (g *openCLGPU) Scan(start uint64, count uint32) ([]uint64, uint32, error) {
	if count == 0 || count > maxBatch || start > maxNonce || uint64(count)-1 > maxNonce-start {
		return nil, 0, fmt.Errorf("invalid scan range")
	}
	if e := g.write(g.counter, make([]byte, 4)); e != nil {
		return nil, 0, e
	}
	k := g.scan
	data, offset := g.prefix, uint32(g.prefixLen)
	optimized := g.fast != 0 && eligibleFast(g.job, start, count)
	if optimized {
		group := start / suffixRange
		if !g.cachedOK || g.cached.group != group {
			prepared, e := prepareFast(g.job, group)
			if e != nil {
				return nil, 0, e
			}
			if e = g.write(g.fastBuf, prepared.data[:]); e != nil {
				return nil, 0, e
			}
			g.cached = prepared
			g.cachedOK = true
		}
		k = g.fast
		data = g.fastBuf
		offset = g.cached.offset
		if e := setU32(k, 2, uint32(start%suffixRange)); e != nil {
			return nil, 0, e
		}
	} else {
		if e := setMem(k, 2, g.salt); e != nil {
			return nil, 0, e
		}
	}
	for _, a := range []struct {
		i int
		h uintptr
	}{{0, data}, {3, g.target}, {6, g.hits}, {7, g.counter}} {
		if e := setMem(k, a.i, a.h); e != nil {
			return nil, 0, e
		}
	}
	for _, a := range []struct {
		i int
		v uint32
	}{{1, offset}, {5, count}, {8, resultCap}} {
		if e := setU32(k, a.i, a.v); e != nil {
			return nil, 0, e
		}
	}

	if e := setU64(k, 4, start); e != nil {
		return nil, 0, e
	}
	if e := g.run(k, count); e != nil {
		return nil, 0, e
	}
	var raw [4]byte
	if e := g.read(g.counter, raw[:]); e != nil {
		return nil, 0, e
	}
	total := binary.LittleEndian.Uint32(raw[:])
	if total > count {
		return nil, 0, fmt.Errorf("invalid GPU counter")
	}
	n := min(total, uint32(resultCap))
	b := make([]byte, n*8)
	if e := g.read(g.hits, b); e != nil {
		return nil, 0, e
	}
	out := make([]uint64, n)
	for i := range out {
		out[i] = binary.LittleEndian.Uint64(b[i*8:])
	}
	return out, total, nil
}
func (g *openCLGPU) Digests(j *Job, ns []uint64) ([][32]byte, error) {
	if len(ns) == 0 || len(ns) > 64 {
		return nil, fmt.Errorf("invalid digest count")
	}
	if e := g.SetJob(j, j.scanTarget()); e != nil {
		return nil, e
	}
	b := make([]byte, 8*len(ns))
	for i, n := range ns {
		binary.LittleEndian.PutUint64(b[i*8:], n)
	}
	if e := g.write(g.nonceBuf, b); e != nil {
		return nil, e
	}
	k := g.digests
	for _, a := range []struct {
		i int
		h uintptr
	}{{0, g.prefix}, {2, g.salt}, {3, g.nonceBuf}, {5, g.digestBuf}} {
		if e := setMem(k, a.i, a.h); e != nil {
			return nil, e
		}
	}
	if e := setU32(k, 1, uint32(g.prefixLen)); e != nil {
		return nil, e
	}
	if e := setU32(k, 4, uint32(len(ns))); e != nil {
		return nil, e
	}
	if e := g.run(k, uint32(len(ns))); e != nil {
		return nil, e
	}
	b = make([]byte, len(ns)*32)
	if e := g.read(g.digestBuf, b); e != nil {
		return nil, e
	}
	out := make([][32]byte, len(ns))
	for i := range out {
		for w := 0; w < 8; w++ {
			binary.BigEndian.PutUint32(out[i][4*w:], binary.LittleEndian.Uint32(b[32*i+4*w:]))
		}
	}
	return out, nil
}
