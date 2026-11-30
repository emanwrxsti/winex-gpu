"""Offline test of the exact OpenCL C hashing arithmetic on a host CPU."""
import ctypes as C
import hashlib, pathlib, random, subprocess, tempfile
ROOT=pathlib.Path(__file__).resolve().parent
PREV='00003789c9e082b2310f3212f4af4aa6daded8d3e8861285ea6c74fd37cfd1a4'
MERKLE='879ea5b070d23edb1e8adb304c589c66192c5ff882aab6c97f79a6cb95c167d7'
ADDR='WNX8D4B5CED15F50A144899A8B3551C8CD4'
def header(index='1',ts='1792676880.2285',prev=PREV,merkle=MERKLE,addr=ADDR):
    p=f'{index}:{prev}:{merkle}:{addr}:{ts}:'.encode('ascii')
    return p,hashlib.sha256(addr.encode('ascii')+p[:16]).hexdigest().encode('ascii')
def digest(p,s,n):return hashlib.sha256(hashlib.sha256(p+str(n).encode()).hexdigest().encode()+s).hexdigest()
with tempfile.TemporaryDirectory() as tmp:
    so=pathlib.Path(tmp)/'kernel.so'
    obj=pathlib.Path(tmp)/'kernel.o'
    subprocess.run(['clang','-x','cl','-cl-std=CL1.2','-fsyntax-only',str(ROOT/'wnx.cl')],check=True)
    subprocess.run(['clang','-x','cl','-cl-std=CL1.2','-DWNX_HOST_TEST','-O2','-fPIC','-c',str(ROOT/'wnx.cl'),'-o',str(obj)],check=True)
    subprocess.run(['gcc','-shared','-Wl,--no-undefined',str(obj),'-o',str(so)],check=True)
    lib=C.CDLL(str(so));lib.wnx_host_digest.argtypes=[C.c_char_p,C.c_int,C.c_char_p,C.c_uint64,C.POINTER(C.c_uint32)];lib.wnx_host_digest.restype=None
    lib.wnx_host_scan.argtypes=[C.c_char_p,C.c_int,C.c_char_p,C.POINTER(C.c_uint32),C.c_uint64,C.c_uint32,C.POINTER(C.c_uint64),C.POINTER(C.c_uint32),C.c_uint32];lib.wnx_host_scan.restype=None
    a=header();b=header('46','1740000000.1230',PREV,'19c953d653b9c618dd9ac292b1583d72555f44812bfc32673fa2227268af2444','WNX0123456789ABCDEF0123456789ABCDEF')
    assert digest(*a,1249895218)=='0000000f625c7586bf209fa0d1d802f8bfdcc609fc5944eb1c66db545bb8ddab'
    assert digest(*b,1284729)=='ed6d4fbffdfe66321c1caeb465bfab0f3955054c703a882afc7c710f479fd336'
    jobs=[a,b,header('1200','1796000000.1234'),header('9223372036854775807')]
    jobs.extend(header('9'*i,'1'*i+'.0123','aB'*32,'Cd'*32) for i in range(1,20))
    rng=random.Random(1704);ns=[0,1,9,10,99,100,999,1000,1249895218,1284729,2**32-1,2**32,2**53+1,2**63-1]+[rng.randrange(2**63) for _ in range(50)]
    tests=0
    for p,s in jobs:
        for n in ns:
            out=(C.c_uint32*8)();lib.wnx_host_digest(p,len(p),s,n,out)
            assert ''.join(f'{w:08x}' for w in out)==digest(p,s,n),(p,n)
            tests+=1
    p,s=a;target=2**248-1;words=(C.c_uint32*8)(*[(target>>(32*(7-i)))&0xffffffff for i in range(8)])
    for start,count in [(0,4096),(9999,1024),(2**63-1024,1024)]:
        expected=[n for n in range(start,start+count) if int(digest(p,s,n),16)<=target]
        for cap in [1,4096]:
            hits=(C.c_uint64*cap)();total=C.c_uint32();lib.wnx_host_scan(p,len(p),s,words,start,count,hits,C.byref(total),cap)
            assert total.value==len(expected)
            assert list(hits)[:min(total.value,cap)]==expected[:cap]
    print(f'PASS: {tests} exact OpenCL C / Python reference digest comparisons; 6 scan and capacity checks.')
