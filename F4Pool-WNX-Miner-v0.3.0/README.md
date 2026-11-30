# F4Pool WINEX GPU Miner v0.3.0 - portable Windows x64 test release

## Run the miner
1. Extract the release ZIP into a normal writable folder. Do not run it from inside the ZIP.
2. Open `Start Miner.cmd` (or `F4Pool-WNX-Miner.exe` from a terminal).
3. Create a profile. Choose PPLNS or SOLO, enter your public WINEX address and a worker name, and select one or all detected GPUs.
4. The profile is saved automatically. On the next launch, press Enter to use the most recent profile, select another profile, or enter N to create a new one.
5. Press Ctrl+C to stop. Nothing is installed as a service, and nothing starts automatically when Windows boots.

## Requirements and limits
- Windows 10/11 x64, and a working NVIDIA or AMD Radeon graphics driver with a GPU OpenCL C 1.2-compatible compiler.
- No Python, pip, NumPy, CuPy, CUDA toolkit, ROCm toolkit, Visual C++ redistributable, .NET runtime, or administrator access required by the miner itself.
- The EXE contains the Go application and OpenCL source. It uses the system OpenCL.dll supplied by the installed graphics driver. The driver compiles the embedded compute kernel for the actual GPU. This driver cannot be replaced by a generic bundled runtime.
- AMD/NVIDIA support is designed around OpenCL; actual Windows GPU execution, driver compatibility, speed, and thermals have not been tested in the build environment. Older GPUs, unsupported drivers, and non-NVIDIA/AMD OpenCL implementations may fail. The miner runs CPU and GPU known-answer self-tests before connecting and stops on a failure. No claim is made that every GPU model works or that OpenCL matches previous CUDA performance.
- This is an unsigned test build. Do not disable security software; verify the SHA-256 checksum and inspect the source if needed.
- Mining is opt-in and uses electricity and GPU resources. Monitor your GPU temperatures and power use using your normal driver tools.

## F4Pool connections
| Mode | Server | Port |
| --- | --- | --- |
| PPLNS | f4pool.com | 4460 |
| SOLO | f4pool.com | 4461 |

The Stratum protocol is the custom `winex-pow-v1` protocol. Plain TCP, public wallet address plus worker name, password `x`. No wallet keys are ever requested. Do not enter seed phrases or passwords. For compatibility with the deployed Miningcore2 authorization guard, the subscribe wire agent remains `F4Pool-WNX-CUDA/0.2.0`; the executable actually uses OpenCL and identifies itself locally as v0.3.0. This is not intended for arbitrary Stratum pools. The miner never follows server-supplied alternate endpoints.

**Pool is still private.** The current server allows only its approved two wallets, and automatic payouts of regular mined rewards are still locked. The client cannot change these server-side restrictions. Do not advertise the pool as paying public miners until reward allocation, payment settlement, and post-fork operation have been verified.

## Saved settings
`%LOCALAPPDATA%\F4Pool\WNXMiner\profiles.json` stores profile names, public addresses, mode, worker, and selected GPU(s). Enter N to create a separate profile for a different wallet or mining mode. It does not contain wallet secrets. The miner checks the selected GPU name on startup and prompts for a new GPU selection if the saved device no longer matches. When all GPUs are selected, separate connections and worker suffixes such as `rig-g0` and `rig-g1` keep their work and statistics separate. Back up the JSON file if you want to retain profiles. Do not edit it while a miner is running.

## Live logs
- NEW JOB: block height, pool share difficulty and share bits.
- SHARE ACCEPTED: a successful Stratum submission. Rejected and stale shares are counted separately. Skipped shares are unsubmitted stale work, not accepted shares.
- BLOCK CANDIDATE: a locally checked candidate meeting the applicable advertised target. The miner gives candidates priority over ordinary shares.
- BLOCK FOUND / GATEWAY ACCEPTED: the server has returned an explicit matching `gateway-accepted` acknowledgement. It is NOT a mature or paid block. A normal accepted share alone is not counted as a block.
- HASHRATE: actual attempted GPU hashes per elapsed wall-clock time, including time spent receiving jobs and submitting shares. Rescans of a full result buffer count as additional work. A combined total is shown for multiple GPUs.
- UNKNOWN share result: the request failed before a response was received; the miner does not resend that nonce. It reconnects to the configured pool on network errors, not on invalid authorization or a GPU verification failure.

## Hard fork
At height 1200 and later, the miner only checks block-candidate difficulty against that exact job's network target, rather than borrowing a newer job's target. Before height 1200, it also supports the server's legacy same-header target relaxation for returned hits. Clean job notifications invalidate prior work; old jobs are retained only when allowed by the protocol. The miner uses the pool-provided timestamp unchanged and sends hexadecimal nonce strings (nonnegative signed 64-bit range). It does not calculate rewards or confirmation counts. No Miningcore server patch is included or applied.

## Optional terminal commands
```bat
F4Pool-WNX-Miner.exe --list-gpus
F4Pool-WNX-Miner.exe --self-test
F4Pool-WNX-Miner.exe --benchmark 15
F4Pool-WNX-Miner.exe --cpu-self-test
F4Pool-WNX-Miner.exe --profile Home
```
The first four do not connect to the mining pool. `--self-test` and `--benchmark` initialize all detected OpenCL GPUs. A named profile starts mining explicitly. The initial OpenCL driver compilation can take a little time. If self-testing fails, retain the full error output.

## Build and offline verification
The source archive is separate from the portable release. Build with Go 1.23.2 (or compatible Go) using `build-windows.cmd`, or cross-compile from Linux:
```
CGO_ENABLED=0 GOOS=windows GOARCH=amd64 go build -trimpath -ldflags='-s -w -buildid=' -o F4Pool-WNX-Miner.exe .
```
No external Go modules. `go test ./...` tests CPU references, fork rules, nonce bounds and overflow, profiles, and mock Stratum communications. `python3 test_kernel.py` uses Linux clang and gcc to compile the exact OpenCL C hash arithmetic for host-only reference tests. Neither test requires a pool connection or a real GPU. See TEST-RESULTS.txt for the checks performed on this build.
