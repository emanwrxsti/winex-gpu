# F4Pool WINEX GPU Miner

**Version 0.3.0 | Windows & Linux x64 | NVIDIA & AMD Radeon | OpenCL**

A portable GPU miner for WINEX (WNX), built for the custom WINEX Stratum protocol at [F4Pool.com](https://f4pool.com). Choose PPLNS or SOLO mining, save your wallet and worker settings, and monitor mining activity directly from the console.

> **Release status: Private testing / preview.** Both executables have been compiled and passed offline verification. Physical NVIDIA and AMD GPU testing is still required on Windows and Linux. The F4Pool WINEX pools currently restrict miner authorization to approved test wallets, and regular mining reward payouts remain locked. Public mining and automatic reward payments are not yet available.

## Downloads

Choose the appropriate asset in the repository's **Releases** section:

| Platform | Release archive |
| --- | --- |
| Windows 10/11 x64 | `F4Pool-WNX-Miner-v0.3.0-Windows-x64.zip` |
| Linux x86-64 (glibc 2.34+) | `F4Pool-WNX-Miner-v0.3.0-Linux-x64.tar.gz` |
| Complete Windows/Linux source | `F4Pool-WNX-Miner-v0.3.0-CrossPlatform-Source.zip` |

The portable packages contain the compiled executable, launcher, documentation, checksums, test results, and third-party license notices. Linux additionally includes a generic OpenCL ICD loader as a fallback. Neither archive installs a graphics driver.

## Features

- Portable 64-bit Windows and Linux executables; no separate Python environment or development toolkit required.
- GPU detection and OpenCL mining for compatible NVIDIA and AMD Radeon graphics cards.
- Single-GPU or multi-GPU operation with per-device worker names and statistics.
- Interactive PPLNS / SOLO selection, wallet address, and worker setup.
- Multiple saved profiles, with an option to reuse the most recent profile or create a new one.
- Live GPU hashrate, new jobs, accepted shares, rejected shares, and stale shares.
- Block candidate detection and an explicit gateway-accepted block counter.
- Automatic reconnect after network failures, without resubmitting an uncertain share.
- Startup CPU and GPU hash self-tests.
- WINEX Mainnet v4.1.0 hard-fork-aware candidate validation at block #1200.

## System requirements

| Component | Requirement |
| --- | --- |
| Operating system | Windows 10/11 x64, or Linux x86-64 with glibc 2.34+ (e.g. Ubuntu 22.04/24.04, Debian 12/13) |
| GPU | NVIDIA GeForce or AMD Radeon with compatible OpenCL support |
| Driver | Working GPU driver with OpenCL C 1.2-compatible compiler |
| Internet | Connection to the configured F4Pool Stratum server |
| Wallet | Public WINEX (WNX) address |

No separate Python, pip, NumPy, CuPy, CUDA Toolkit, ROCm Toolkit, .NET runtime, or Visual C++ redistributable installation is required by the miner itself. The miner loads the OpenCL runtime supplied by the installed graphics driver; this driver is still required. The Linux executable dynamically links to the operating system's glibc (minimum 2.34) and uses the system `libOpenCL.so.1` if present, falling back to the included generic ICD loader in `lib/`. The GPU vendor's actual OpenCL implementation and ICD registration must already be installed and accessible to the current user. No additional development SDK is needed. Ubuntu 20.04, Alpine/musl, ARM and 32-bit Linux are not supported by the precompiled Linux package.

Support is designed for both NVIDIA and AMD Radeon through OpenCL. Compatibility and performance are not guaranteed on every GPU or driver version. The executable is unsigned. Verify its checksum and obtain downloads from the official repository; do not disable security software to run it.

## Quick start

### Windows

1. Download and extract the Windows x64 release ZIP into a writable folder.
2. Double-click `Start Miner.cmd` or open `F4Pool-WNX-Miner.exe` in a terminal.
3. Create a mining profile and choose PPLNS or SOLO.
4. Enter your public WINEX wallet address and a worker name, such as `GamingPC`.
5. Choose one GPU or all detected GPUs.
6. Allow the startup hash self-tests to complete before mining starts.

Your profile is saved automatically. Press Enter on the profile menu to reuse the last profile, select another saved profile, or enter `N` to create a new profile. Press `Ctrl+C` to stop mining. The miner does not install a service or start automatically with the operating system.

### Linux

Extract the archive and start the miner from a terminal (no sudo needed):

```bash
tar -xzf F4Pool-WNX-Miner-v0.3.0-Linux-x64.tar.gz
cd F4Pool-WNX-Miner-v0.3.0-Linux-x64
./start-miner.sh
```

Choose a profile as on Windows. Press Ctrl+C to stop. The GPU must be accessible to your user account; a graphical desktop is not required if your installed OpenCL driver supports headless use. To test GPU discovery without connecting to F4Pool, run `./f4pool-wnx-miner --list-gpus`.

**Only enter your public wallet address. Never enter a seed phrase, private key, or wallet password.**

## Mining modes and connections

| Mode | Stratum server | Port |
| --- | --- | ---: |
| PPLNS | `f4pool.com` | `4460` |
| SOLO | `f4pool.com` | `4461` |

- **PPLNS (Pay Per Last N Shares):** rewards are distributed according to eligible share contributions in the pool's reward window.
- **SOLO:** the miner who finds an accepted block is eligible for its reward under the pool's rules.

The client uses the custom `winex-pow-v1` protocol over plain TCP. Login consists of the public wallet address and worker name, with password `x`. The miner is intended for the F4Pool WINEX implementation, not arbitrary Stratum pools. For server compatibility, the subscribe agent remains `F4Pool-WNX-CUDA/0.2.0`, although this release uses OpenCL and identifies itself locally as v0.3.0.

The pool, not the miner, controls wallet authorization, fees, minimum payouts, maturity, and payment processing.

## Saved profiles

Settings are stored locally at:

```text
%LOCALAPPDATA%\F4Pool\WNXMiner\profiles.json
```

On Linux, profiles are stored in `$XDG_CONFIG_HOME/F4Pool/WNXMiner/profiles.json`, or `~/.config/F4Pool/WNXMiner/profiles.json` by default.

Profiles store public wallet addresses, mining modes, worker names and GPU selections. They do not contain private wallet keys. Use the profile menu to create separate configurations for PPLNS, SOLO, or another wallet. Back up this JSON file to preserve your profiles; do not edit it while the miner is running.

When mining with multiple GPUs, device-specific worker suffixes such as `rig-g0` and `rig-g1` distinguish their submissions. Changed GPU selections may require a new selection at startup.

## Understanding the mining console

| Message | Meaning |
| --- | --- |
| `NEW JOB` | New mining work, including block height and share difficulty. |
| `SHARE ACCEPTED` | A share accepted by the pool. |
| Rejected / stale shares | Submissions that were rejected or are no longer valid. Skipped stale work is not counted as accepted. |
| `HASHRATE` | Actual attempted GPU hashes per elapsed wall-clock time, including communication time; combined total when using multiple GPUs. |
| `BLOCK CANDIDATE` | A locally checked hash meeting the applicable advertised network target. |
| `BLOCK FOUND / GATEWAY ACCEPTED` | Explicit acknowledgement of an accepted block from the pool/gateway. |
| Unknown share result | The connection failed before a response was received. The miner does not resend that nonce. |

A block candidate is not necessarily an accepted block. An accepted block is not necessarily mature or paid. Ordinary accepted shares are not counted as blocks found.

## WINEX v4.1.0 compatibility

The miner includes candidate-validation logic for the [WINEX v4.1.0 hard fork](https://github.com/WinexCoin/winex-core/releases/tag/v4.1.0) at block #1200. At and after activation, it checks block candidates against the target of the exact job being mined. Before activation, it supports the server's legacy same-header target relaxation. Clean-job notifications invalidate previous work.

The miner uses the supplied job timestamp and does not set block rewards, network difficulty, or payout confirmation thresholds. Node and pool software must be upgraded separately. Real post-fork mining has not yet been verified for this release.

## Command-line options

Run these commands from the extracted release directory in Command Prompt:

```bat
F4Pool-WNX-Miner.exe --list-gpus
F4Pool-WNX-Miner.exe --cpu-self-test
F4Pool-WNX-Miner.exe --self-test
F4Pool-WNX-Miner.exe --benchmark 15
F4Pool-WNX-Miner.exe --profile Home
```

On Linux, the same options are available:

```bash
./f4pool-wnx-miner --list-gpus
./f4pool-wnx-miner --cpu-self-test
./f4pool-wnx-miner --self-test
./f4pool-wnx-miner --benchmark 15
./f4pool-wnx-miner --profile Home
```

The first four commands on either platform do not connect to the pool. `--self-test` and `--benchmark` initialize detected OpenCL GPUs. The named profile command starts mining using an existing profile named `Home`.

## Build from source

The source includes the Go application, embedded OpenCL kernel, tests, and Windows/Linux build scripts. There are no external Go modules. Building from source requires Go 1.23.2 or a compatible version; running the compiled miner does not require Go.

On Windows, run `build-windows.cmd` from the source directory. To cross-compile on Linux:

```bash
CGO_ENABLED=0 GOOS=windows GOARCH=amd64 go build -trimpath -ldflags='-s -w -buildid=' -o F4Pool-WNX-Miner.exe .
```

To build the Linux x64 executable on Linux, install Go 1.23+ and a glibc C compiler for development, then run:

```bash
bash build-linux.sh
```

The cgo bridge dynamically loads OpenCL, so OpenCL SDK headers and link-time OpenCL libraries are not required. The actual glibc requirement of a locally rebuilt binary depends on its build environment; inspect it with `readelf --version-info f4pool-wnx-miner`. The precompiled release requires no Go or C compiler.

Offline tests:

```bash
go test ./...
go vet ./...
python3 test_kernel.py
# Linux only, after building:
bash tests/test_linux_bridge.sh ./f4pool-wnx-miner
```

The kernel test uses Python 3, clang and gcc on Linux to test the embedded OpenCL arithmetic on the host. The Linux bridge test uses a temporary CPU-only mock OpenCL library to exercise GPU discovery and driver calls without physical GPUs. These are development/test dependencies, not runtime requirements. Never use the mock library for mining.

## Verification and release limitations

| Check | Result |
| --- | --- |
| Windows x64 cross-compilation | Passed |
| Linux x86-64 native compilation and CPU self-test | Passed |
| Linux OpenCL ABI bridge (two simulated GPUs) | Passed |
| Linux ELF dependency inspection | glibc 2.34+; OpenCL loaded at runtime |
| CPU reference hashes (including mainnet block #1) | Passed |
| Host-executed OpenCL hash comparisons | 1,472 passed |
| Scan target and capacity tests | 6 passed |
| Saved profiles and mocked Stratum communications | Passed |
| Fork target logic and nonce bounds | Passed |
| Physical Windows/Linux NVIDIA and AMD GPU execution | Not yet tested |
| Live connection with v0.3.0 and post-fork mining | Not yet tested |

See `TEST-RESULTS.txt` for full details. The miner refuses to connect if its mandatory hash self-tests fail.

Verify the extracted executable with PowerShell:

```powershell
Get-FileHash .\F4Pool-WNX-Miner.exe -Algorithm SHA256
```

Compare the result with `SHA256SUMS.txt` inside the release package.

On Linux, verify the executable and bundled loader after extracting:

```bash
sha256sum -c SHA256SUMS.txt
```

Archive checksums are published separately; if repackaging, generate new checksums.

## Troubleshooting and feedback

If no GPU is detected, confirm that the manufacturer's graphics driver and OpenCL runtime are installed. If the miner reports a GPU self-test failure, stop and report the error instead of bypassing verification. A pool authorization error may indicate that your address is not yet approved for private testing.

On Linux, OpenCL error -1001 means no usable vendor platform was detected. Check the installed vendor OpenCL driver, `/etc/OpenCL/vendors/` registration, and GPU device permissions. The generic loader alone cannot mine. Do not run the miner as root to bypass permissions.

When opening a GitHub issue, include the miner version, GPU model, graphics driver version, operating system version, and relevant console output. Remove any private information before sharing logs.

Mining uses GPU resources and electricity. Monitor temperatures, cooling, and power consumption using your normal GPU tools. Only mine on hardware you own or have permission to use.

## License notices

Bundled third-party Go license and patent notices are included in `licenses/`. The Linux release additionally includes Debian's unmodified ocl-icd loader 2.3.3-1 (BSD-2-Clause, Khronos header notices included) and its license notices. The actual GPU vendor driver is not bundled. A separate license for the F4Pool miner source has not been specified in this release; consult the repository owner for redistribution and modification permissions.

## Links

- F4Pool: https://f4pool.com
- WINEX: https://winexcoin.com
- WINEX Core: https://github.com/WinexCoin/winex-core

---

**F4Pool WINEX GPU Miner v0.3.0** — portable GPU mining for WINEX, built with Go and OpenCL.
