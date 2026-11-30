// WINEX v4 PoW, OpenCL C 1.2. Port of the F4Pool CUDA reference kernel.
// Only the decimal nonce changes within a job; hash lowercase ASCII hex.
__constant uint K[64] = {
    0x428a2f98u,0x71374491u,0xb5c0fbcfu,0xe9b5dba5u,0x3956c25bu,0x59f111f1u,0x923f82a4u,0xab1c5ed5u,
    0xd807aa98u,0x12835b01u,0x243185beu,0x550c7dc3u,0x72be5d74u,0x80deb1feu,0x9bdc06a7u,0xc19bf174u,
    0xe49b69c1u,0xefbe4786u,0x0fc19dc6u,0x240ca1ccu,0x2de92c6fu,0x4a7484aau,0x5cb0a9dcu,0x76f988dau,
    0x983e5152u,0xa831c66du,0xb00327c8u,0xbf597fc7u,0xc6e00bf3u,0xd5a79147u,0x06ca6351u,0x14292967u,
    0x27b70a85u,0x2e1b2138u,0x4d2c6dfcu,0x53380d13u,0x650a7354u,0x766a0abbu,0x81c2c92eu,0x92722c85u,
    0xa2bfe8a1u,0xa81a664bu,0xc24b8b70u,0xc76c51a3u,0xd192e819u,0xd6990624u,0xf40e3585u,0x106aa070u,
    0x19a4c116u,0x1e376c08u,0x2748774cu,0x34b0bcb5u,0x391c0cb3u,0x4ed8aa4au,0x5b9cca4fu,0x682e6ff3u,
    0x748f82eeu,0x78a5636fu,0x84c87814u,0x8cc70208u,0x90befffau,0xa4506cebu,0xbef9a3f7u,0xc67178f2u
};

static inline uint rr(uint x, uint n) { return (x >> n) | (x << (32u-n)); }
static inline void init(uint *s) {
    s[0]=0x6a09e667u; s[1]=0xbb67ae85u; s[2]=0x3c6ef372u; s[3]=0xa54ff53au;
    s[4]=0x510e527fu; s[5]=0x9b05688cu; s[6]=0x1f83d9abu; s[7]=0x5be0cd19u;
}
static inline uint read32(const uchar *p) {
    return ((uint)p[0]<<24)|((uint)p[1]<<16)|((uint)p[2]<<8)|(uint)p[3];
}
static inline void compress(uint *s, const uchar *p) {
    uint w[16];
    #pragma unroll
    for(int i=0;i<16;i++) w[i]=read32(p+4*i);
    uint a=s[0],b=s[1],c=s[2],d=s[3],e=s[4],f=s[5],g=s[6],h=s[7];
    #pragma unroll 8
    for(int i=0;i<64;i++) {
        if(i>=16) {
            const uint x=w[(i-15)&15], y=w[(i-2)&15];
            w[i&15]+=(rr(x,7)^rr(x,18)^(x>>3))+w[(i-7)&15]+(rr(y,17)^rr(y,19)^(y>>10));
        }
        const uint t1=h+(rr(e,6)^rr(e,11)^rr(e,25))+((e&f)^((~e)&g))+K[i]+w[i&15];
        const uint t2=(rr(a,2)^rr(a,13)^rr(a,22))+((a&b)^(a&c)^(b&c));
        h=g;g=f;f=e;e=d+t1;d=c;c=b;b=a;a=t1+t2;
    }
    s[0]+=a;s[1]+=b;s[2]+=c;s[3]+=d;s[4]+=e;s[5]+=f;s[6]+=g;s[7]+=h;
}
static inline void prefix_state(__constant const uchar *prefix, int n, uint *s) {
    init(s);
    uchar chunk[64];
    for(int i=0;i+64<=n;i+=64) {
        #pragma unroll
        for(int j=0;j<64;j++) chunk[j]=prefix[i+j];
        compress(s,chunk);
    }
}
static inline uchar digit(uint n) { return (uchar)(n<10 ? '0'+n : 'a'+n-10); }
static inline void pow_hash(__constant const uchar *prefix, int n, __constant const uchar *salt,
                     const uint *mid, ulong nonce, uint *out) {
    uchar tail[128];
    #pragma unroll
    for(int i=0;i<128;i++) tail[i]=0;
    const int remain=n&63, offset=n-remain;
    for(int i=0;i<remain;i++) tail[i]=prefix[offset+i];
    uchar rev[20]; int digits=0;
    do { rev[digits++]=(uchar)('0'+nonce%10UL); nonce/=10UL; } while(nonce);
    for(int i=0;i<digits;i++) tail[remain+i]=rev[digits-i-1];
    const int end=remain+digits, padded=end<56?64:128;
    tail[end]=0x80;
    const ulong bits=(ulong)(n+digits)*8UL;
    for(int i=0;i<8;i++) tail[padded-1-i]=(uchar)(bits>>(8*i));
    uint first[8];
    #pragma unroll
    for(int i=0;i<8;i++) first[i]=mid[i];
    compress(first,tail);
    if(padded==128) compress(first,tail+64);
    #pragma unroll
    for(int i=0;i<8;i++) {
        #pragma unroll
        for(int j=0;j<8;j++) tail[8*i+j]=digit((first[i]>>(28-4*j))&15u);
    }
    init(out); compress(out,tail);
    #pragma unroll
    for(int i=0;i<64;i++) tail[i]=salt[i];
    compress(out,tail);
    #pragma unroll
    for(int i=0;i<64;i++) tail[i]=0;
    tail[0]=0x80; tail[62]=4;
    compress(out,tail);
}
static inline int meets(const uint *h,__constant const uint *target) {
    #pragma unroll
    for(int i=0;i<8;i++) { if(h[i]<target[i]) return 1; if(h[i]>target[i]) return 0; }
    return 1;
}
#ifndef WNX_HOST_TEST
__kernel void wnx_scan(__constant const uchar *prefix,int n,__constant const uchar *salt,
                       __constant const uint *target,ulong start,uint count,__global ulong *hits,
                       volatile __global uint *hitcount,uint cap) {
    __local uint shared_mid[8];
    uint mid[8];
    if(get_local_id(0)==0) {
        prefix_state(prefix,n,mid);
        for(int j=0;j<8;j++) shared_mid[j]=mid[j];
    }
    barrier(CLK_LOCAL_MEM_FENCE);
    const size_t i=get_global_id(0);
    if(i>=count) return;
    for(int j=0;j<8;j++) mid[j]=shared_mid[j];
    uint h[8]; pow_hash(prefix,n,salt,mid,start+(ulong)i,h);
    if(meets(h,target)) {
        const uint pos=atomic_inc(hitcount);
        if(pos<cap) hits[pos]=start+(ulong)i;
    }
}
__kernel void wnx_digests(__constant const uchar *prefix,int n,__constant const uchar *salt,
                          __global const ulong *nonces,uint count,__global uint *out) {
    const size_t i=get_global_id(0);
    if(i>=count) return;
    uint mid[8],h[8]; prefix_state(prefix,n,mid); pow_hash(prefix,n,salt,mid,nonces[i],h);
    for(int j=0;j<8;j++) out[i*8+j]=h[j];
}
#else
// CPU execution of the exact OpenCL arithmetic for offline verification only.
__kernel void wnx_host_digest(__constant const uchar *prefix,int n,__constant const uchar *salt,
                              ulong nonce,__global uint *out) {
    uint mid[8],h[8]; prefix_state(prefix,n,mid); pow_hash(prefix,n,salt,mid,nonce,h);
    for(int j=0;j<8;j++) out[j]=h[j];
}
__kernel void wnx_host_scan(__constant const uchar *prefix,int n,__constant const uchar *salt,
                            __constant const uint *target,ulong start,uint count,__global ulong *hits,
                            __global uint *total,uint cap) {
    uint mid[8],h[8],t=0; prefix_state(prefix,n,mid);
    for(uint i=0;i<count;i++) { pow_hash(prefix,n,salt,mid,start+i,h); if(meets(h,target)) { if(t<cap) hits[t]=start+i; t++; } }
    *total=t;
}
#endif
