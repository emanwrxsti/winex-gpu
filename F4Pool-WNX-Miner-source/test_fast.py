"""Compare the production prepared OpenCL fast path with independent hashlib."""
import ctypes as C, hashlib, json, os, pathlib, struct, subprocess, tempfile
root=pathlib.Path(__file__).resolve().parent
os.chdir(root)
with tempfile.TemporaryDirectory() as tmp:
    vectors=pathlib.Path(tmp)/'vectors.json'; obj=pathlib.Path(tmp)/'kernel.o'; so=pathlib.Path(tmp)/'kernel.so'
    subprocess.run(['go','test','-count=1','-run','^TestExportFastVectors$'],env={**os.environ,'WNX_FAST_VECTORS':str(vectors)},check=True)
    subprocess.run(['clang','-x','cl','-cl-std=CL1.2','-DWNX_HOST_TEST','-O2','-fPIC','-c','wnx.cl','-o',str(obj)],check=True)
    subprocess.run(['gcc','-shared','-Wl,--no-undefined',str(obj),'-o',str(so)],check=True)
    lib=C.CDLL(str(so));u32=C.c_uint32;u64=C.c_uint64
    lib.wnx_host_fast_digest.argtypes=[C.POINTER(u32),u32,u32,C.POINTER(u32)];lib.wnx_host_fast_digest.restype=None
    lib.wnx_host_fast_scan.argtypes=[C.POINTER(u32),u32,u32,C.POINTER(u32),u64,u32,C.POINTER(u64),C.POINTER(u32),u32];lib.wnx_host_fast_scan.restype=None
    def digest(r,n):return hashlib.sha256(hashlib.sha256((r['Prefix']+str(n)).encode()).hexdigest().encode()+r['Salt'].encode()).digest()
    rows=json.loads(vectors.read_text());cases=0;checks=0;offsets=set()
    for r in rows:
        data=(u32*88)(*struct.unpack('<88I',bytes.fromhex(r['Data'])));offsets.add(r['Offset'])
        base=r['Group']*100000000
        for low in r['Suffixes']:
            out=(u32*8)();lib.wnx_host_fast_digest(data,r['Offset'],low,out)
            assert struct.pack('>8I',*out)==digest(r,base+low),(r['Offset'],base+low)
            cases+=1
        # Whole scan, capped result list, and exact <= comparison.
        low=12345;count=257;start=base+low;target=2**254-1;words=(u32*8)(*struct.unpack('>8I',target.to_bytes(32,'big')))
        expected=[n for n in range(start,start+count) if int.from_bytes(digest(r,n),'big')<=target]
        for cap in [1,512]:
            hits=(u64*cap)();total=u32();lib.wnx_host_fast_scan(data,r['Offset'],low,words,start,count,hits,C.byref(total),cap)
            assert total.value==len(expected) and list(hits)[:min(cap,total.value)]==expected[:cap]
            checks+=1
    assert offsets==set(range(48)),offsets
    print(f'PASS: {cases} optimized digest comparisons across {len(offsets)} tail offsets; {checks} scan/capacity checks.')
