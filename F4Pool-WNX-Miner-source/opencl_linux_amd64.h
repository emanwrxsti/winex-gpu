#ifndef WNX_OPENCL_LINUX_H
#define WNX_OPENCL_LINUX_H
#include <stdint.h>
#include <stddef.h>
#include <stdio.h>
#include <stdlib.h>
#include <dlfcn.h>

// Minimal OpenCL 1.2 ABI declarations for Linux x86-64 (LP64).
// No OpenCL development headers or link-time OpenCL dependency required.
// Opaque OpenCL handles are pointers. Flags/bitfields are uint64_t.
typedef void *cl_h;
typedef int32_t cl_i;
typedef uint32_t cl_u;
typedef uint64_t cl_bits;
typedef void (*cl_context_cb)(const char *, const void *, size_t, void *);
typedef void (*cl_program_cb)(cl_h, void *);
#define CL_API_LIST(X) \
 X(cl_i,clGetPlatformIDs,(cl_u,cl_h*,cl_u*)) \
 X(cl_i,clGetDeviceIDs,(cl_h,cl_bits,cl_u,cl_h*,cl_u*)) \
 X(cl_i,clGetDeviceInfo,(cl_h,cl_u,size_t,void*,size_t*)) \
 X(cl_h,clCreateContext,(const intptr_t*,cl_u,const cl_h*,cl_context_cb,void*,cl_i*)) \
 X(cl_h,clCreateCommandQueue,(cl_h,cl_h,cl_bits,cl_i*)) \
 X(cl_h,clCreateProgramWithSource,(cl_h,cl_u,const char**,const size_t*,cl_i*)) \
 X(cl_i,clBuildProgram,(cl_h,cl_u,const cl_h*,const char*,cl_program_cb,void*)) \
 X(cl_i,clGetProgramBuildInfo,(cl_h,cl_h,cl_u,size_t,void*,size_t*)) \
 X(cl_h,clCreateKernel,(cl_h,const char*,cl_i*)) \
 X(cl_h,clCreateBuffer,(cl_h,cl_bits,size_t,void*,cl_i*)) \
 X(cl_i,clSetKernelArg,(cl_h,cl_u,size_t,const void*)) \
 X(cl_i,clEnqueueWriteBuffer,(cl_h,cl_h,cl_u,size_t,size_t,const void*,cl_u,const cl_h*,cl_h*)) \
 X(cl_i,clEnqueueReadBuffer,(cl_h,cl_h,cl_u,size_t,size_t,void*,cl_u,const cl_h*,cl_h*)) \
 X(cl_i,clEnqueueNDRangeKernel,(cl_h,cl_h,cl_u,const size_t*,const size_t*,const size_t*,cl_u,const cl_h*,cl_h*)) \
 X(cl_i,clReleaseMemObject,(cl_h)) \
 X(cl_i,clReleaseKernel,(cl_h)) \
 X(cl_i,clReleaseProgram,(cl_h)) \
 X(cl_i,clReleaseCommandQueue,(cl_h)) \
 X(cl_i,clReleaseContext,(cl_h))
#define DECL(ret,name,args) static ret (*p_##name) args;
CL_API_LIST(DECL)
#undef DECL
static void *wnx_cl_lib;
static char wnx_cl_error[1024];
static const char *wnx_load(const char *fallback) {
    wnx_cl_lib=dlopen("libOpenCL.so.1",RTLD_NOW|RTLD_LOCAL);
    // Use the packaged generic ICD loader only if the system one is missing.
    if(!wnx_cl_lib && fallback && *fallback) wnx_cl_lib=dlopen(fallback,RTLD_NOW|RTLD_LOCAL);
    if(!wnx_cl_lib) { const char *e=dlerror(); snprintf(wnx_cl_error,sizeof(wnx_cl_error),"%s",e?e:"cannot load libOpenCL.so.1"); return wnx_cl_error; }
#define LOAD(ret,name,args) do { p_##name=(ret (*) args)dlsym(wnx_cl_lib,#name); if(!p_##name) { snprintf(wnx_cl_error,sizeof(wnx_cl_error),"missing OpenCL symbol %s",#name); dlclose(wnx_cl_lib); wnx_cl_lib=NULL; return wnx_cl_error; } } while(0);
    CL_API_LIST(LOAD)
#undef LOAD
    // Keep driver loaded for the whole process. No pointer to Go memory retained.
    return NULL;
}
static cl_i wnx_platforms(cl_u n,uintptr_t *ids,cl_u *count) {return p_clGetPlatformIDs(n,(cl_h*)ids,count);}
static cl_i wnx_devices(uintptr_t p,cl_u n,uintptr_t *ids,cl_u *count) {return p_clGetDeviceIDs((cl_h)p,4,n,(cl_h*)ids,count);}
static cl_i wnx_info(uintptr_t d,cl_u param,size_t n,void *out,size_t *actual) {return p_clGetDeviceInfo((cl_h)d,param,n,out,actual);}
static uintptr_t wnx_context(uintptr_t d,cl_i *code) {cl_h dev=(cl_h)d;return (uintptr_t)p_clCreateContext(NULL,1,&dev,NULL,NULL,code);}
static uintptr_t wnx_queue(uintptr_t c,uintptr_t d,cl_i *code) {return (uintptr_t)p_clCreateCommandQueue((cl_h)c,(cl_h)d,0,code);}
static uintptr_t wnx_program(uintptr_t c,const char *src,size_t n,cl_i *code) {return (uintptr_t)p_clCreateProgramWithSource((cl_h)c,1,&src,&n,code);}
static cl_i wnx_build(uintptr_t p,uintptr_t d) {cl_h dev=(cl_h)d;return p_clBuildProgram((cl_h)p,1,&dev,"-cl-std=CL1.2",NULL,NULL);}
static cl_i wnx_buildlog(uintptr_t p,uintptr_t d,size_t n,void *out,size_t *actual) {return p_clGetProgramBuildInfo((cl_h)p,(cl_h)d,0x1183,n,out,actual);}
static uintptr_t wnx_kernel(uintptr_t p,const char *name,cl_i *code) {return (uintptr_t)p_clCreateKernel((cl_h)p,name,code);}
static uintptr_t wnx_buffer(uintptr_t c,cl_bits flags,size_t n,cl_i *code) {return (uintptr_t)p_clCreateBuffer((cl_h)c,flags,n,NULL,code);}
static cl_i wnx_arg_mem(uintptr_t k,cl_u i,uintptr_t h) {cl_h mem=(cl_h)h;return p_clSetKernelArg((cl_h)k,i,sizeof(mem),&mem);}
static cl_i wnx_arg_u32(uintptr_t k,cl_u i,cl_u v) {return p_clSetKernelArg((cl_h)k,i,sizeof(v),&v);}
static cl_i wnx_arg_u64(uintptr_t k,cl_u i,cl_bits v) {return p_clSetKernelArg((cl_h)k,i,sizeof(v),&v);}
// Blocking transfers guarantee the driver has finished accessing host memory
// before the cgo call returns. The command queue is in-order.
static cl_i wnx_write(uintptr_t q,uintptr_t h,size_t n,const void *b) {return p_clEnqueueWriteBuffer((cl_h)q,(cl_h)h,1,0,n,b,0,NULL,NULL);}
static cl_i wnx_read(uintptr_t q,uintptr_t h,size_t n,void *b) {return p_clEnqueueReadBuffer((cl_h)q,(cl_h)h,1,0,n,b,0,NULL,NULL);}
static cl_i wnx_run(uintptr_t q,uintptr_t k,size_t n) {return p_clEnqueueNDRangeKernel((cl_h)q,(cl_h)k,1,NULL,&n,NULL,0,NULL,NULL);}
static void wnx_release(int kind,uintptr_t h) {switch(kind) {case 0:p_clReleaseMemObject((cl_h)h);break;case 1:p_clReleaseKernel((cl_h)h);break;case 2:p_clReleaseProgram((cl_h)h);break;case 3:p_clReleaseCommandQueue((cl_h)h);break;case 4:p_clReleaseContext((cl_h)h);break;}}
#endif
