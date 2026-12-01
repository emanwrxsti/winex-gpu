/* Offline-only CPU mock of the OpenCL ABI, for testing the Linux driver bridge.
 * Uses the original OpenCL arithmetic compiled as host code. Never distribute
 * this shared library as a GPU driver, or use it for real mining. */
#include <stdint.h>
#include <stdlib.h>
#include <string.h>
#include <stddef.h>
typedef void *H;
typedef uint32_t U;
typedef int32_t I;
typedef uint64_t B;
static int platform, devices[2];
extern void wnx_host_digest(const unsigned char*,int,const unsigned char*,uint64_t,uint32_t*);
extern void wnx_host_scan(const unsigned char*,int,const unsigned char*,const uint32_t*,uint64_t,uint32_t,uint64_t*,uint32_t*,uint32_t);
extern void wnx_host_fast_scan(const uint32_t*,uint32_t,uint32_t,const uint32_t*,uint64_t,uint32_t,uint64_t*,uint32_t*,uint32_t);
typedef struct { size_t n; unsigned char data[]; } Mem;
typedef struct { int scan; uint64_t arg[9]; size_t size[9]; } Kernel;
I clGetPlatformIDs(U n,H *out,U *count) { if(count)*count=1; if(out&&n)out[0]=&platform; return 0; }
I clGetDeviceIDs(H p,B type,U n,H *out,U *count) { if(p!=&platform||type!=4)return -30; if(count)*count=2; if(out&&n>=2){out[0]=&devices[0];out[1]=&devices[1];} return 0; }
I clGetDeviceInfo(H d,U param,size_t n,void *out,size_t *actual) { if(d!=&devices[0]&&d!=&devices[1])return -33; const char *s=NULL; U little=1; switch(param){case 0x102b:s=d==&devices[0]?"MOCK NVIDIA (CPU only)":"MOCK Radeon (CPU only)";break;case 0x102c:s=d==&devices[0]?"Mock NVIDIA":"Mock AMD";break;case 0x102f:s="OpenCL 1.2 CPU mock";break;case 0x1026:if(actual)*actual=4;if(out){if(n<4)return -30;memcpy(out,&little,4);}return 0;default:return -30;} size_t len=strlen(s)+1;if(actual)*actual=len;if(out){if(n<len)return -30;memcpy(out,s,len);}return 0; }
static H dummy(I *code){H h=calloc(1,1);*code=h?0:-6;return h;}
H clCreateContext(const intptr_t *props,U count,const H *ds,void(*cb)(const char*,const void*,size_t,void*),void *user,I *code){if(props||count!=1||!ds||(ds[0]!=&devices[0]&&ds[0]!=&devices[1])||cb||user){*code=-30;return NULL;}return dummy(code);}
H clCreateCommandQueue(H ctx,H dev,B props,I *code){if(!ctx||!dev||props){*code=-30;return NULL;}return dummy(code);}
H clCreateProgramWithSource(H ctx,U count,const char **s,const size_t *len,I *code){if(!ctx||count!=1||!s||!len||*len<1000||memcmp(*s,"// WINEX",8)){*code=-30;return NULL;}return dummy(code);}
I clBuildProgram(H p,U count,const H *dev,const char *options,void(*cb)(H,void*),void *u){return (!p||count!=1||!dev||strcmp(options,"-cl-std=CL1.2")||cb||u)?-30:0;}
I clGetProgramBuildInfo(H p,H d,U param,size_t n,void *out,size_t *actual){if(actual)*actual=1;if(out&&n)((char*)out)[0]=0;return 0;}
H clCreateKernel(H p,const char *name,I *code){if(!p||(strcmp(name,"wnx_scan")&&strcmp(name,"wnx_digests")&&strcmp(name,"wnx_fast_scan"))){*code=-30;return NULL;}Kernel*k=calloc(1,sizeof(*k));*code=k?0:-6;if(k)k->scan=!strcmp(name,"wnx_fast_scan")?2:!strcmp(name,"wnx_scan");return k;}
H clCreateBuffer(H c,B flags,size_t n,void*host,I *code){if(!c||host||!n||n>65536){*code=-30;return NULL;}Mem*m=calloc(1,sizeof(*m)+n);*code=m?0:-6;if(m)m->n=n;return m;}
I clSetKernelArg(H h,U i,size_t n,const void *arg){Kernel*k=h;if(!k||i>=9||!arg||(n!=4&&n!=8))return -30;k->arg[i]=0;memcpy(&k->arg[i],arg,n);k->size[i]=n;return 0;}
I clEnqueueWriteBuffer(H q,H h,U blocking,size_t off,size_t n,const void*b,U wc,const H*w,H*evt){Mem*m=h;if(!q||!m||blocking!=1||off>m->n||n>m->n-off||wc||w||evt)return -30;memcpy(m->data+off,b,n);return 0;}
I clEnqueueReadBuffer(H q,H h,U blocking,size_t off,size_t n,void*b,U wc,const H*w,H*evt){Mem*m=h;if(!q||!m||blocking!=1||off>m->n||n>m->n-off||wc||w||evt)return -30;memcpy(b,m->data+off,n);return 0;}
static Mem*mem(Kernel*k,int i){return k->size[i]==8?(Mem*)(uintptr_t)k->arg[i]:NULL;}
I clEnqueueNDRangeKernel(H q,H h,U dim,const size_t*offset,const size_t*global,const size_t*local,U wc,const H*w,H*evt){Kernel*k=h;if(!q||!k||dim!=1||offset||local||!global||wc||w||evt)return -30;if(k->scan==2){Mem*p=mem(k,0),*t=mem(k,3),*hits=mem(k,6),*counter=mem(k,7);if(!p||p->n!=352||!t||!hits||!counter||k->size[1]!=4||k->arg[1]>47||k->size[2]!=4||k->arg[2]+*global>100000000||k->size[4]!=8||k->size[5]!=4||k->arg[5]!=*global||k->size[8]!=4||k->arg[8]>hits->n/8)return -30;wnx_host_fast_scan((uint32_t*)p->data,(U)k->arg[1],(U)k->arg[2],(uint32_t*)t->data,k->arg[4],(U)k->arg[5],(uint64_t*)hits->data,(U*)counter->data,(U)k->arg[8]);return 0;}Mem*p=mem(k,0),*s=mem(k,2);if(!p||!s||k->size[1]!=4||k->arg[1]>p->n)return -30; if(k->scan){Mem*t=mem(k,3),*hits=mem(k,6),*counter=mem(k,7);if(!t||!hits||!counter||k->size[4]!=8||k->size[5]!=4||k->size[8]!=4||k->arg[5]!=*global||k->arg[8]>hits->n/8)return -30;wnx_host_scan(p->data,(int)k->arg[1],s->data,(uint32_t*)t->data,k->arg[4],(U)k->arg[5],(uint64_t*)hits->data,(U*)counter->data,(U)k->arg[8]);}else{Mem*ns=mem(k,3),*out=mem(k,5);if(!ns||!out||k->size[4]!=4||k->arg[4]!=*global||*global>ns->n/8||*global>out->n/32)return -30;for(size_t i=0;i<*global;i++)wnx_host_digest(p->data,(int)k->arg[1],s->data,((uint64_t*)ns->data)[i],((uint32_t*)out->data)+8*i);}return 0;}
I clReleaseMemObject(H h){free(h);return 0;}
I clReleaseKernel(H h){free(h);return 0;}
I clReleaseProgram(H h){free(h);return 0;}
I clReleaseCommandQueue(H h){free(h);return 0;}
I clReleaseContext(H h){free(h);return 0;}
