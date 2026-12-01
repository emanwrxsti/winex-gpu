//go:build linux && amd64 && cgo

package main

/*
#cgo LDFLAGS: -ldl
#include "opencl_linux_amd64.h"
*/
import "C"

import (
	_ "embed"
	"encoding/binary"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"unsafe"
)

//go:embed wnx.cl
var kernelSource string
var clOnce sync.Once
var clErr error

func loadCL() error {
	clOnce.Do(func() {
		var fallback *C.char
		if exe, e := os.Executable(); e == nil {
			candidate := filepath.Join(filepath.Dir(exe), "lib", "libOpenCL.so.1")
			if st, e := os.Stat(candidate); e == nil && st.Mode().IsRegular() {
				fallback = C.CString(candidate)
				defer C.free(unsafe.Pointer(fallback))
			}
		}
		if p := C.wnx_load(fallback); p != nil {
			clErr = fmt.Errorf("OpenCL runtime unavailable: %s. Install a GPU driver with OpenCL support and the system OpenCL ICD loader (libOpenCL.so.1)", C.GoString(p))
		}
	})
	return clErr
}
func clStatus(name string, code C.int32_t) error {
	if code != 0 {
		return fmt.Errorf("%s failed (OpenCL %d)", name, int32(code))
	}
	return nil
}
func clCreated(name string, h uintptr, code C.int32_t) error {
	if code != 0 || h == 0 {
		return fmt.Errorf("%s failed (OpenCL %d, handle %x)", name, int32(code), h)
	}
	return nil
}
func deviceInfo(id uintptr, param uint32) (string, error) {
	var n C.size_t
	if e := clStatus("clGetDeviceInfo", C.wnx_info(C.uintptr_t(id), C.uint32_t(param), 0, nil, &n)); e != nil {
		return "", e
	}
	if n == 0 || n > 65536 {
		return "", fmt.Errorf("invalid device info length")
	}
	b := make([]byte, int(n))
	if e := clStatus("clGetDeviceInfo", C.wnx_info(C.uintptr_t(id), C.uint32_t(param), n, unsafe.Pointer(&b[0]), nil)); e != nil {
		return "", e
	}
	return strings.TrimRight(string(b), "\x00"), nil
}
func devices() ([]Device, error) {
	if e := loadCL(); e != nil {
		return nil, e
	}
	var n C.uint32_t
	if e := clStatus("clGetPlatformIDs", C.wnx_platforms(0, nil, &n)); e != nil {
		return nil, fmt.Errorf("no usable OpenCL driver platform: %w", e)
	}
	if n == 0 || n > 128 {
		return nil, fmt.Errorf("no usable OpenCL platforms")
	}
	platforms := make([]C.uintptr_t, int(n))
	if e := clStatus("clGetPlatformIDs", C.wnx_platforms(n, &platforms[0], nil)); e != nil {
		return nil, e
	}
	var ds []Device
	seen := map[uintptr]bool{}
	for _, p := range platforms {
		var count C.uint32_t
		code := C.wnx_devices(p, 0, nil, &count)
		if code == -1 {
			continue
		} // CL_DEVICE_NOT_FOUND
		if e := clStatus("clGetDeviceIDs", code); e != nil {
			return nil, e
		}
		if count == 0 {
			continue
		}
		if count > 256 {
			return nil, fmt.Errorf("invalid GPU count")
		}
		ids := make([]C.uintptr_t, int(count))
		if e := clStatus("clGetDeviceIDs", C.wnx_devices(p, count, &ids[0], nil)); e != nil {
			return nil, e
		}
		for _, raw := range ids {
			id := uintptr(raw)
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
			var little C.uint32_t
			if e := clStatus("CL_DEVICE_ENDIAN_LITTLE", C.wnx_info(raw, 0x1026, 4, unsafe.Pointer(&little), nil)); e != nil {
				return nil, e
			}
			if little == 0 {
				return nil, fmt.Errorf("GPU %s uses unsupported big-endian device memory", name)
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
	var code C.int32_t
	id := C.uintptr_t(d.ID)
	g.context = uintptr(C.wnx_context(id, &code))
	if err = clCreated("clCreateContext", g.context, code); err != nil {
		return nil, err
	}
	g.queue = uintptr(C.wnx_queue(C.uintptr_t(g.context), id, &code))
	if err = clCreated("clCreateCommandQueue", g.queue, code); err != nil {
		return nil, err
	}
	source := kernelSource
	if kernelMode == "legacy" {
		source = "// WINEX legacy mode\n#define WNX_DISABLE_FAST 1\n" + source
	}
	src := []byte(source)
	// The C wrapper creates the string-pointer array in C memory; OpenCL copies
	// source before returning. Only the pointer-free byte array crosses cgo.
	g.program = uintptr(C.wnx_program(C.uintptr_t(g.context), (*C.char)(unsafe.Pointer(&src[0])), C.size_t(len(src)), &code))
	if err = clCreated("clCreateProgramWithSource", g.program, code); err != nil {
		return nil, err
	}
	if err = clStatus("clBuildProgram", C.wnx_build(C.uintptr_t(g.program), id)); err != nil {
		var n C.size_t
		C.wnx_buildlog(C.uintptr_t(g.program), id, 0, nil, &n)
		if n > 0 && n < 262144 {
			b := make([]byte, int(n))
			if C.wnx_buildlog(C.uintptr_t(g.program), id, n, unsafe.Pointer(&b[0]), nil) == 0 {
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
		*k.h = uintptr(C.wnx_kernel(C.uintptr_t(g.program), (*C.char)(unsafe.Pointer(&s[0])), &code))
		if err = clCreated("clCreateKernel "+k.name, *k.h, code); err != nil {
			return nil, err
		}
	}
	if kernelMode != "legacy" {
		s := []byte("wnx_fast_scan\x00")
		g.fast = uintptr(C.wnx_kernel(C.uintptr_t(g.program), (*C.char)(unsafe.Pointer(&s[0])), &code))
		if err = clCreated("clCreateKernel wnx_fast_scan", g.fast, code); err != nil {
			return nil, err
		}
		g.fastBuf = uintptr(C.wnx_buffer(C.uintptr_t(g.context), 4, C.size_t(fastWords*4), &code))
		if err = clCreated("clCreateBuffer fast", g.fastBuf, code); err != nil {
			return nil, err
		}
		g.buffers = append(g.buffers, g.fastBuf)
	}

	for _, b := range []struct {
		h           *uintptr
		size, flags uintptr
	}{{&g.prefix, 256, 4}, {&g.salt, 64, 4}, {&g.target, 32, 4}, {&g.hits, resultCap * 8, 2}, {&g.counter, 4, 1}, {&g.nonceBuf, 64 * 8, 4}, {&g.digestBuf, 64 * 32, 2}} {
		*b.h = uintptr(C.wnx_buffer(C.uintptr_t(g.context), C.uint64_t(b.flags), C.size_t(b.size), &code))
		if err = clCreated("clCreateBuffer", *b.h, code); err != nil {
			return nil, err
		}
		g.buffers = append(g.buffers, *b.h)
	}
	return g, nil
}
func (g *openCLGPU) Close() {
	for _, h := range g.buffers {
		C.wnx_release(0, C.uintptr_t(h))
	}
	g.buffers = nil
	for _, v := range []struct {
		kind C.int
		h    *uintptr
	}{{1, &g.fast}, {1, &g.scan}, {1, &g.digests}, {2, &g.program}, {3, &g.queue}, {4, &g.context}} {
		if *v.h != 0 {
			C.wnx_release(v.kind, C.uintptr_t(*v.h))
			*v.h = 0
		}
	}
}
func (g *openCLGPU) write(h uintptr, b []byte) error {
	if len(b) == 0 {
		return nil
	}
	return clStatus("clEnqueueWriteBuffer", C.wnx_write(C.uintptr_t(g.queue), C.uintptr_t(h), C.size_t(len(b)), unsafe.Pointer(&b[0])))
}
func (g *openCLGPU) read(h uintptr, b []byte) error {
	if len(b) == 0 {
		return nil
	}
	return clStatus("clEnqueueReadBuffer", C.wnx_read(C.uintptr_t(g.queue), C.uintptr_t(h), C.size_t(len(b)), unsafe.Pointer(&b[0])))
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

// Scalar and memory-object arguments are copied from C stack variables.
func setMem(k uintptr, i int, h uintptr) error {
	return clStatus("clSetKernelArg(mem)", C.wnx_arg_mem(C.uintptr_t(k), C.uint32_t(i), C.uintptr_t(h)))
}
func setU32(k uintptr, i int, v uint32) error {
	return clStatus("clSetKernelArg(u32)", C.wnx_arg_u32(C.uintptr_t(k), C.uint32_t(i), C.uint32_t(v)))
}
func setU64(k uintptr, i int, v uint64) error {
	return clStatus("clSetKernelArg(u64)", C.wnx_arg_u64(C.uintptr_t(k), C.uint32_t(i), C.uint64_t(v)))
}
func (g *openCLGPU) run(k uintptr, n uint32) error {
	return clStatus("clEnqueueNDRangeKernel", C.wnx_run(C.uintptr_t(g.queue), C.uintptr_t(k), C.size_t(n)))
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
