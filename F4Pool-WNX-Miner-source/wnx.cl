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

// Performance kernel: precomputed host midstate, fixed-length decimal suffix,
// register-resident message schedule, and pre-expanded salt/padding rounds.
#ifndef WNX_DISABLE_FAST
#ifdef WNX_HOST_TEST
#define FR(x,n) rr((x),(n))
#define FCH(e,f,g) (((e)&(f))^(~(e)&(g)))
#define FMAJ(a,b,c) (((a)&(b))^((a)&(c))^((b)&(c)))
#else
#define FR(x,n) rotate((uint)(x),(uint)(32-(n)))
#define FCH(e,f,g) bitselect((g),(f),(e))
#define FMAJ(a,b,c) bitselect((a),(b),(a)^(c))
#endif
#define FS0(x) (FR(x,7)^FR(x,18)^((x)>>3))
#define FS1(x) (FR(x,17)^FR(x,19)^((x)>>10))
#define FB0(x) (FR(x,2)^FR(x,13)^FR(x,22))
#define FB1(x) (FR(x,6)^FR(x,11)^FR(x,25))
#define FROUND(a,b,c,d,e,f,g,h,kw) do { \
  uint t1=(h)+FB1(e)+FCH(e,f,g)+(kw); \
  (d)+=t1; (h)=t1+FB0(a)+FMAJ(a,b,c); \
} while(0)
#define FLOAD uint a=st[0],b=st[1],c=st[2],d=st[3],e=st[4],f=st[5],g=st[6],h=st[7]
#define FSTORE st[0]+=a;st[1]+=b;st[2]+=c;st[3]+=d;st[4]+=e;st[5]+=f;st[6]+=g;st[7]+=h
static inline void fast_variable(uint *st, const uint *words) {
    FLOAD;
    uint w0=words[0];
    uint w1=words[1];
    uint w2=words[2];
    uint w3=words[3];
    uint w4=words[4];
    uint w5=words[5];
    uint w6=words[6];
    uint w7=words[7];
    uint w8=words[8];
    uint w9=words[9];
    uint w10=words[10];
    uint w11=words[11];
    uint w12=words[12];
    uint w13=words[13];
    uint w14=words[14];
    uint w15=words[15];
    FROUND(a,b,c,d,e,f,g,h,w0+0x428a2f98u);
    FROUND(h,a,b,c,d,e,f,g,w1+0x71374491u);
    FROUND(g,h,a,b,c,d,e,f,w2+0xb5c0fbcfu);
    FROUND(f,g,h,a,b,c,d,e,w3+0xe9b5dba5u);
    FROUND(e,f,g,h,a,b,c,d,w4+0x3956c25bu);
    FROUND(d,e,f,g,h,a,b,c,w5+0x59f111f1u);
    FROUND(c,d,e,f,g,h,a,b,w6+0x923f82a4u);
    FROUND(b,c,d,e,f,g,h,a,w7+0xab1c5ed5u);
    FROUND(a,b,c,d,e,f,g,h,w8+0xd807aa98u);
    FROUND(h,a,b,c,d,e,f,g,w9+0x12835b01u);
    FROUND(g,h,a,b,c,d,e,f,w10+0x243185beu);
    FROUND(f,g,h,a,b,c,d,e,w11+0x550c7dc3u);
    FROUND(e,f,g,h,a,b,c,d,w12+0x72be5d74u);
    FROUND(d,e,f,g,h,a,b,c,w13+0x80deb1feu);
    FROUND(c,d,e,f,g,h,a,b,w14+0x9bdc06a7u);
    FROUND(b,c,d,e,f,g,h,a,w15+0xc19bf174u);
    w0+=FS0(w1)+w9+FS1(w14);
    FROUND(a,b,c,d,e,f,g,h,w0+0xe49b69c1u);
    w1+=FS0(w2)+w10+FS1(w15);
    FROUND(h,a,b,c,d,e,f,g,w1+0xefbe4786u);
    w2+=FS0(w3)+w11+FS1(w0);
    FROUND(g,h,a,b,c,d,e,f,w2+0x0fc19dc6u);
    w3+=FS0(w4)+w12+FS1(w1);
    FROUND(f,g,h,a,b,c,d,e,w3+0x240ca1ccu);
    w4+=FS0(w5)+w13+FS1(w2);
    FROUND(e,f,g,h,a,b,c,d,w4+0x2de92c6fu);
    w5+=FS0(w6)+w14+FS1(w3);
    FROUND(d,e,f,g,h,a,b,c,w5+0x4a7484aau);
    w6+=FS0(w7)+w15+FS1(w4);
    FROUND(c,d,e,f,g,h,a,b,w6+0x5cb0a9dcu);
    w7+=FS0(w8)+w0+FS1(w5);
    FROUND(b,c,d,e,f,g,h,a,w7+0x76f988dau);
    w8+=FS0(w9)+w1+FS1(w6);
    FROUND(a,b,c,d,e,f,g,h,w8+0x983e5152u);
    w9+=FS0(w10)+w2+FS1(w7);
    FROUND(h,a,b,c,d,e,f,g,w9+0xa831c66du);
    w10+=FS0(w11)+w3+FS1(w8);
    FROUND(g,h,a,b,c,d,e,f,w10+0xb00327c8u);
    w11+=FS0(w12)+w4+FS1(w9);
    FROUND(f,g,h,a,b,c,d,e,w11+0xbf597fc7u);
    w12+=FS0(w13)+w5+FS1(w10);
    FROUND(e,f,g,h,a,b,c,d,w12+0xc6e00bf3u);
    w13+=FS0(w14)+w6+FS1(w11);
    FROUND(d,e,f,g,h,a,b,c,w13+0xd5a79147u);
    w14+=FS0(w15)+w7+FS1(w12);
    FROUND(c,d,e,f,g,h,a,b,w14+0x06ca6351u);
    w15+=FS0(w0)+w8+FS1(w13);
    FROUND(b,c,d,e,f,g,h,a,w15+0x14292967u);
    w0+=FS0(w1)+w9+FS1(w14);
    FROUND(a,b,c,d,e,f,g,h,w0+0x27b70a85u);
    w1+=FS0(w2)+w10+FS1(w15);
    FROUND(h,a,b,c,d,e,f,g,w1+0x2e1b2138u);
    w2+=FS0(w3)+w11+FS1(w0);
    FROUND(g,h,a,b,c,d,e,f,w2+0x4d2c6dfcu);
    w3+=FS0(w4)+w12+FS1(w1);
    FROUND(f,g,h,a,b,c,d,e,w3+0x53380d13u);
    w4+=FS0(w5)+w13+FS1(w2);
    FROUND(e,f,g,h,a,b,c,d,w4+0x650a7354u);
    w5+=FS0(w6)+w14+FS1(w3);
    FROUND(d,e,f,g,h,a,b,c,w5+0x766a0abbu);
    w6+=FS0(w7)+w15+FS1(w4);
    FROUND(c,d,e,f,g,h,a,b,w6+0x81c2c92eu);
    w7+=FS0(w8)+w0+FS1(w5);
    FROUND(b,c,d,e,f,g,h,a,w7+0x92722c85u);
    w8+=FS0(w9)+w1+FS1(w6);
    FROUND(a,b,c,d,e,f,g,h,w8+0xa2bfe8a1u);
    w9+=FS0(w10)+w2+FS1(w7);
    FROUND(h,a,b,c,d,e,f,g,w9+0xa81a664bu);
    w10+=FS0(w11)+w3+FS1(w8);
    FROUND(g,h,a,b,c,d,e,f,w10+0xc24b8b70u);
    w11+=FS0(w12)+w4+FS1(w9);
    FROUND(f,g,h,a,b,c,d,e,w11+0xc76c51a3u);
    w12+=FS0(w13)+w5+FS1(w10);
    FROUND(e,f,g,h,a,b,c,d,w12+0xd192e819u);
    w13+=FS0(w14)+w6+FS1(w11);
    FROUND(d,e,f,g,h,a,b,c,w13+0xd6990624u);
    w14+=FS0(w15)+w7+FS1(w12);
    FROUND(c,d,e,f,g,h,a,b,w14+0xf40e3585u);
    w15+=FS0(w0)+w8+FS1(w13);
    FROUND(b,c,d,e,f,g,h,a,w15+0x106aa070u);
    w0+=FS0(w1)+w9+FS1(w14);
    FROUND(a,b,c,d,e,f,g,h,w0+0x19a4c116u);
    w1+=FS0(w2)+w10+FS1(w15);
    FROUND(h,a,b,c,d,e,f,g,w1+0x1e376c08u);
    w2+=FS0(w3)+w11+FS1(w0);
    FROUND(g,h,a,b,c,d,e,f,w2+0x2748774cu);
    w3+=FS0(w4)+w12+FS1(w1);
    FROUND(f,g,h,a,b,c,d,e,w3+0x34b0bcb5u);
    w4+=FS0(w5)+w13+FS1(w2);
    FROUND(e,f,g,h,a,b,c,d,w4+0x391c0cb3u);
    w5+=FS0(w6)+w14+FS1(w3);
    FROUND(d,e,f,g,h,a,b,c,w5+0x4ed8aa4au);
    w6+=FS0(w7)+w15+FS1(w4);
    FROUND(c,d,e,f,g,h,a,b,w6+0x5b9cca4fu);
    w7+=FS0(w8)+w0+FS1(w5);
    FROUND(b,c,d,e,f,g,h,a,w7+0x682e6ff3u);
    w8+=FS0(w9)+w1+FS1(w6);
    FROUND(a,b,c,d,e,f,g,h,w8+0x748f82eeu);
    w9+=FS0(w10)+w2+FS1(w7);
    FROUND(h,a,b,c,d,e,f,g,w9+0x78a5636fu);
    w10+=FS0(w11)+w3+FS1(w8);
    FROUND(g,h,a,b,c,d,e,f,w10+0x84c87814u);
    w11+=FS0(w12)+w4+FS1(w9);
    FROUND(f,g,h,a,b,c,d,e,w11+0x8cc70208u);
    w12+=FS0(w13)+w5+FS1(w10);
    FROUND(e,f,g,h,a,b,c,d,w12+0x90befffau);
    w13+=FS0(w14)+w6+FS1(w11);
    FROUND(d,e,f,g,h,a,b,c,w13+0xa4506cebu);
    w14+=FS0(w15)+w7+FS1(w12);
    FROUND(c,d,e,f,g,h,a,b,w14+0xbef9a3f7u);
    w15+=FS0(w0)+w8+FS1(w13);
    FROUND(b,c,d,e,f,g,h,a,w15+0xc67178f2u);
    FSTORE;
}
static inline void fast_salt(uint *st,__constant const uint *kw) {
    FLOAD;
    FROUND(a,b,c,d,e,f,g,h,kw[0]);
    FROUND(h,a,b,c,d,e,f,g,kw[1]);
    FROUND(g,h,a,b,c,d,e,f,kw[2]);
    FROUND(f,g,h,a,b,c,d,e,kw[3]);
    FROUND(e,f,g,h,a,b,c,d,kw[4]);
    FROUND(d,e,f,g,h,a,b,c,kw[5]);
    FROUND(c,d,e,f,g,h,a,b,kw[6]);
    FROUND(b,c,d,e,f,g,h,a,kw[7]);
    FROUND(a,b,c,d,e,f,g,h,kw[8]);
    FROUND(h,a,b,c,d,e,f,g,kw[9]);
    FROUND(g,h,a,b,c,d,e,f,kw[10]);
    FROUND(f,g,h,a,b,c,d,e,kw[11]);
    FROUND(e,f,g,h,a,b,c,d,kw[12]);
    FROUND(d,e,f,g,h,a,b,c,kw[13]);
    FROUND(c,d,e,f,g,h,a,b,kw[14]);
    FROUND(b,c,d,e,f,g,h,a,kw[15]);
    FROUND(a,b,c,d,e,f,g,h,kw[16]);
    FROUND(h,a,b,c,d,e,f,g,kw[17]);
    FROUND(g,h,a,b,c,d,e,f,kw[18]);
    FROUND(f,g,h,a,b,c,d,e,kw[19]);
    FROUND(e,f,g,h,a,b,c,d,kw[20]);
    FROUND(d,e,f,g,h,a,b,c,kw[21]);
    FROUND(c,d,e,f,g,h,a,b,kw[22]);
    FROUND(b,c,d,e,f,g,h,a,kw[23]);
    FROUND(a,b,c,d,e,f,g,h,kw[24]);
    FROUND(h,a,b,c,d,e,f,g,kw[25]);
    FROUND(g,h,a,b,c,d,e,f,kw[26]);
    FROUND(f,g,h,a,b,c,d,e,kw[27]);
    FROUND(e,f,g,h,a,b,c,d,kw[28]);
    FROUND(d,e,f,g,h,a,b,c,kw[29]);
    FROUND(c,d,e,f,g,h,a,b,kw[30]);
    FROUND(b,c,d,e,f,g,h,a,kw[31]);
    FROUND(a,b,c,d,e,f,g,h,kw[32]);
    FROUND(h,a,b,c,d,e,f,g,kw[33]);
    FROUND(g,h,a,b,c,d,e,f,kw[34]);
    FROUND(f,g,h,a,b,c,d,e,kw[35]);
    FROUND(e,f,g,h,a,b,c,d,kw[36]);
    FROUND(d,e,f,g,h,a,b,c,kw[37]);
    FROUND(c,d,e,f,g,h,a,b,kw[38]);
    FROUND(b,c,d,e,f,g,h,a,kw[39]);
    FROUND(a,b,c,d,e,f,g,h,kw[40]);
    FROUND(h,a,b,c,d,e,f,g,kw[41]);
    FROUND(g,h,a,b,c,d,e,f,kw[42]);
    FROUND(f,g,h,a,b,c,d,e,kw[43]);
    FROUND(e,f,g,h,a,b,c,d,kw[44]);
    FROUND(d,e,f,g,h,a,b,c,kw[45]);
    FROUND(c,d,e,f,g,h,a,b,kw[46]);
    FROUND(b,c,d,e,f,g,h,a,kw[47]);
    FROUND(a,b,c,d,e,f,g,h,kw[48]);
    FROUND(h,a,b,c,d,e,f,g,kw[49]);
    FROUND(g,h,a,b,c,d,e,f,kw[50]);
    FROUND(f,g,h,a,b,c,d,e,kw[51]);
    FROUND(e,f,g,h,a,b,c,d,kw[52]);
    FROUND(d,e,f,g,h,a,b,c,kw[53]);
    FROUND(c,d,e,f,g,h,a,b,kw[54]);
    FROUND(b,c,d,e,f,g,h,a,kw[55]);
    FROUND(a,b,c,d,e,f,g,h,kw[56]);
    FROUND(h,a,b,c,d,e,f,g,kw[57]);
    FROUND(g,h,a,b,c,d,e,f,kw[58]);
    FROUND(f,g,h,a,b,c,d,e,kw[59]);
    FROUND(e,f,g,h,a,b,c,d,kw[60]);
    FROUND(d,e,f,g,h,a,b,c,kw[61]);
    FROUND(c,d,e,f,g,h,a,b,kw[62]);
    FROUND(b,c,d,e,f,g,h,a,kw[63]);
    FSTORE;
}
static inline void fast_padding(uint *st) {
    FLOAD;
    FROUND(a,b,c,d,e,f,g,h,0xc28a2f98u);
    FROUND(h,a,b,c,d,e,f,g,0x71374491u);
    FROUND(g,h,a,b,c,d,e,f,0xb5c0fbcfu);
    FROUND(f,g,h,a,b,c,d,e,0xe9b5dba5u);
    FROUND(e,f,g,h,a,b,c,d,0x3956c25bu);
    FROUND(d,e,f,g,h,a,b,c,0x59f111f1u);
    FROUND(c,d,e,f,g,h,a,b,0x923f82a4u);
    FROUND(b,c,d,e,f,g,h,a,0xab1c5ed5u);
    FROUND(a,b,c,d,e,f,g,h,0xd807aa98u);
    FROUND(h,a,b,c,d,e,f,g,0x12835b01u);
    FROUND(g,h,a,b,c,d,e,f,0x243185beu);
    FROUND(f,g,h,a,b,c,d,e,0x550c7dc3u);
    FROUND(e,f,g,h,a,b,c,d,0x72be5d74u);
    FROUND(d,e,f,g,h,a,b,c,0x80deb1feu);
    FROUND(c,d,e,f,g,h,a,b,0x9bdc06a7u);
    FROUND(b,c,d,e,f,g,h,a,0xc19bf574u);
    FROUND(a,b,c,d,e,f,g,h,0x649b69c1u);
    FROUND(h,a,b,c,d,e,f,g,0xf23e4787u);
    FROUND(g,h,a,b,c,d,e,f,0x0fe1edc6u);
    FROUND(f,g,h,a,b,c,d,e,0x240ca2dcu);
    FROUND(e,f,g,h,a,b,c,d,0x4fe9346fu);
    FROUND(d,e,f,g,h,a,b,c,0x4b1e84aau);
    FROUND(c,d,e,f,g,h,a,b,0x61b9431eu);
    FROUND(b,c,d,e,f,g,h,a,0x36f9b39au);
    FROUND(a,b,c,d,e,f,g,h,0xfa465156u);
    FROUND(h,a,b,c,d,e,f,g,0xb85a8e77u);
    FROUND(g,h,a,b,c,d,e,f,0xb01d681du);
    FROUND(f,g,h,a,b,c,d,e,0x5e59c7eau);
    FROUND(e,f,g,h,a,b,c,d,0x2faa3291u);
    FROUND(d,e,f,g,h,a,b,c,0x07e2a6fbu);
    FROUND(c,d,e,f,g,h,a,b,0x1f515a8eu);
    FROUND(b,c,d,e,f,g,h,a,0x6f915f0au);
    FROUND(a,b,c,d,e,f,g,h,0x5fb4221du);
    FROUND(h,a,b,c,d,e,f,g,0x612cc90au);
    FROUND(g,h,a,b,c,d,e,f,0x35c3e883u);
    FROUND(f,g,h,a,b,c,d,e,0xa925d9d4u);
    FROUND(e,f,g,h,a,b,c,d,0x8b82d1b9u);
    FROUND(d,e,f,g,h,a,b,c,0x92848088u);
    FROUND(c,d,e,f,g,h,a,b,0x9a5b7704u);
    FROUND(b,c,d,e,f,g,h,a,0x034ba272u);
    FROUND(a,b,c,d,e,f,g,h,0x9f594686u);
    FROUND(h,a,b,c,d,e,f,g,0x6f480592u);
    FROUND(g,h,a,b,c,d,e,f,0xe49bee62u);
    FROUND(f,g,h,a,b,c,d,e,0xc1cf12ebu);
    FROUND(e,f,g,h,a,b,c,d,0x3ef55e11u);
    FROUND(d,e,f,g,h,a,b,c,0x1f0f59a3u);
    FROUND(c,d,e,f,g,h,a,b,0x327a0634u);
    FROUND(b,c,d,e,f,g,h,a,0xbfa4d9bcu);
    FROUND(a,b,c,d,e,f,g,h,0x770df572u);
    FROUND(h,a,b,c,d,e,f,g,0x9b9fbf40u);
    FROUND(g,h,a,b,c,d,e,f,0xc21be9e9u);
    FROUND(f,g,h,a,b,c,d,e,0xf5001d69u);
    FROUND(e,f,g,h,a,b,c,d,0x840ec6dau);
    FROUND(d,e,f,g,h,a,b,c,0x8a337f83u);
    FROUND(c,d,e,f,g,h,a,b,0xb737625au);
    FROUND(b,c,d,e,f,g,h,a,0xe9b9ecd0u);
    FROUND(a,b,c,d,e,f,g,h,0xfe5d6d40u);
    FROUND(h,a,b,c,d,e,f,g,0xa52dab8du);
    FROUND(g,h,a,b,c,d,e,f,0xee944592u);
    FROUND(f,g,h,a,b,c,d,e,0x5f2d004au);
    FROUND(e,f,g,h,a,b,c,d,0x3bc8cb2eu);
    FROUND(d,e,f,g,h,a,b,c,0x36d964a4u);
    FROUND(c,d,e,f,g,h,a,b,0x5eb10cafu);
    FROUND(b,c,d,e,f,g,h,a,0x6289d971u);
    FSTORE;
}
#undef FLOAD
#undef FSTORE
#undef FROUND
#undef FB0
#undef FB1
#undef FS0
#undef FS1
#undef FR
#undef FCH
#undef FMAJ
// Convert four packed nibbles into four lowercase ASCII hex bytes.
static inline uint hex4(uint x) {
    uint b=((x&0xf000u)<<12)|((x&0x0f00u)<<8)|((x&0x00f0u)<<4)|(x&15u);
    return b+0x30303030u+(((b+0x06060606u)&0x10101010u)>>4)*39u;
}
static inline uint dec4(uint x) {
    uint a=x/1000u,b=(x/100u)%10u,c=(x/10u)%10u,d=x%10u;
    return 0x30303030u+(a<<24)+(b<<16)+(c<<8)+d;
}
static inline void fast_hash(__constant const uint *data,uint offset,uint suffix,uint *out) {
    uint first[8],w[16];
    uint x=dec4(suffix/10000u),y=dec4(suffix%10000u);
    uint shift=(offset&3u)*8u,idx=offset>>2;
    // Masked shift avoids undefined shift by 32. The insertion bytes in the
    // prepared block are zero, so OR preserves all fixed header/padding bytes.
    uint a=x>>shift,b=(y>>shift)|(shift?x<<(32u-shift):0u),c=shift?y<<(32u-shift):0u;
    #pragma unroll
    for(uint i=0;i<16;i++) w[i]=data[8+i] | (i==idx?a:(i==idx+1?b:(i==idx+2?c:0u)));
    #pragma unroll
    for(int i=0;i<8;i++) first[i]=data[i];
    fast_variable(first,w);
    #pragma unroll
    for(int i=0;i<8;i++) {w[2*i]=hex4(first[i]>>16);w[2*i+1]=hex4(first[i]&65535u);}
    init(out);
    fast_variable(out,w);
    fast_salt(out,data+24);
    fast_padding(out);
}
#ifndef WNX_HOST_TEST
__kernel void wnx_fast_scan(__constant const uint *data,uint offset,uint low,
                         __constant const uint *target,ulong start,uint count,__global ulong *hits,
                         volatile __global uint *hitcount,uint cap) {
    uint i=(uint)get_global_id(0);
    if(i>=count)return;
    uint h[8]; fast_hash(data,offset,low+i,h);
    if(meets(h,target)) {uint pos=atomic_inc(hitcount);if(pos<cap)hits[pos]=start+(ulong)i;}
}
#else
__kernel void wnx_host_fast_digest(__constant const uint *data,uint offset,uint low,__global uint *out) {
    uint h[8];fast_hash(data,offset,low,h);for(int j=0;j<8;j++)out[j]=h[j];
}
__kernel void wnx_host_fast_scan(__constant const uint *data,uint offset,uint low,__constant const uint *target,
                          ulong start,uint count,__global ulong *hits,__global uint *total,uint cap) {
    uint h[8],t=0;for(uint i=0;i<count;i++) {fast_hash(data,offset,low+i,h);if(meets(h,target)){if(t<cap)hits[t]=start+i;t++;}}*total=t;
}
#endif
#endif
