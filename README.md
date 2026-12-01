[# F4Pool WINEX GPU Miner

**Version 0.3.0 | Windows x64 | NVIDIA & AMD Radeon | OpenCL**

A portable GPU miner for WINEX (WNX), built for the custom WINEX Stratum protocol at [F4Pool.com](https://f4pool.com). Choose PPLNS or SOLO mining, save your wallet and worker settings, and monitor mining activity directly from the console.

> **Release status: Private testing / preview.** The executable has been compiled and passed offline verification. Physical Windows GPU testing is still required. The F4Pool WINEX pools currently restrict miner authorization to approved test wallets, and regular mining reward payouts remain locked. Public mining and automatic reward payments are not yet available.

## Downloads

Open the repository's **Releases** section and download `F4Pool-WNX-Miner-v0.3.0-Windows-x64.zip` when the release is published.

The portable package includes the Windows executable, a double-click launcher, documentation, executable checksum, test results, and bundled third-party license notices. The separate source archive is `F4Pool-WNX-Miner-v0.3.0-Source.zip`.

## Features

- Portable 64-bit Windows executable; no separate Python environment or development toolkit required.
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
| Operating system | Windows 10 or Windows 11, 64-bit |
| GPU | NVIDIA GeForce or AMD Radeon with compatible OpenCL support |
| Driver | Working GPU driver with OpenCL C 1.2-compatible compiler |
| Internet | Connection to the configured F4Pool Stratum server |
| Wallet | Public WINEX (WNX) address |

No separate Python, pip, NumPy, CuPy, CUDA Toolkit, ROCm Toolkit, .NET runtime, or Visual C++ redistributable installation is required by the miner itself. The miner loads the OpenCL runtime supplied by the installed graphics driver; this driver is still required.

Support is designed for both NVIDIA and AMD Radeon through OpenCL. Compatibility and performance are not guaranteed on every GPU or driver version. The executable is unsigned. Verify its checksum and obtain downloads from the official repository; do not disable security software to run it.

## Quick start

1. Download and extract the Windows x64 release ZIP into a writable folder.
2. Double-click `Start Miner.cmd` or open `F4Pool-WNX-Miner.exe` in a terminal.
3. Create a mining profile and choose PPLNS or SOLO.
4. Enter your public WINEX wallet address and a worker name, such as `GamingPC`.
5. Choose one GPU or all detected GPUs.
6. Allow the startup hash self-tests to complete before mining starts.

Your profile is saved automatically. Press Enter on the profile menu to reuse the last profile, select another saved profile, or enter `N` to create a new profile. Press `Ctrl+C` to stop mining. The miner does not install a service or start automatically with Windows.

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

The first four commands do not connect to the pool. `--self-test` and `--benchmark` initialize detected OpenCL GPUs. The named profile command starts mining using an existing profile named `Home`.

## Build from source

The source includes the Go application, embedded OpenCL kernel, tests, and Windows build script. There are no external Go modules. Building from source requires Go 1.23.2 or a compatible version; running the compiled miner does not require Go.

On Windows, run `build-windows.cmd` from the source directory. To cross-compile on Linux:

```bash
CGO_ENABLED=0 GOOS=windows GOARCH=amd64 go build -trimpath -ldflags='-s -w -buildid=' -o F4Pool-WNX-Miner.exe .
```

Offline tests:

```bash
go test ./...
go vet ./...
python3 test_kernel.py
```

The kernel test uses Python 3, clang and gcc on Linux to test the embedded OpenCL arithmetic on the host. These are development/test dependencies, not runtime requirements for the Windows release.

## Verification and release limitations

| Check | Result |
| --- | --- |
| Windows x64 cross-compilation | Passed |
| CPU reference hashes (including mainnet block #1) | Passed |
| Host-executed OpenCL hash comparisons | 1,472 passed |
| Scan target and capacity tests | 6 passed |
| Saved profiles and mocked Stratum communications | Passed |
| Fork target logic and nonce bounds | Passed |
| Physical Windows NVIDIA and AMD GPU execution | Not yet tested |
| Live connection with v0.3.0 and post-fork mining | Not yet tested |

See `TEST-RESULTS.txt` for full details. The miner refuses to connect if its mandatory hash self-tests fail.

Verify the extracted executable with PowerShell:

```powershell
Get-FileHash .\F4Pool-WNX-Miner.exe -Algorithm SHA256
```

Compare the result with `SHA256SUMS.txt` inside the release package.

### SHA-256 checksums for the original v0.3.0 archives

```text
c556c9b692fd2c58d10592a76a137c3e3632ad4abc3e130739338b2177b248fa  F4Pool-WNX-Miner-v0.3.0-Windows-x64.zip
e19b9a6c4059d1c84e7b93ed31a1edb81ba1ebd243d7ae2bdbea134902902a3b  F4Pool-WNX-Miner-v0.3.0-Source.zip
```

If the release archives are repackaged, publish newly calculated checksums.

## Troubleshooting and feedback

If no GPU is detected, confirm that the manufacturer's graphics driver and OpenCL runtime are installed. If the miner reports a GPU self-test failure, stop and report the error instead of bypassing verification. A pool authorization error may indicate that your address is not yet approved for private testing.

When opening a GitHub issue, include the miner version, GPU model, graphics driver version, Windows version, and relevant console output. Remove any private information before sharing logs.

Mining uses GPU resources and electricity. Monitor temperatures, cooling, and power consumption using your normal GPU tools. Only mine on hardware you own or have permission to use.

## License notices

Bundled third-party Go license and patent notices are included in `licenses/`. A separate license for the F4Pool miner source has not been specified in this release; consult the repository owner for redistribution and modification permissions.

## Links

- F4Pool: https://f4pool.com
- WINEX: https://winexcoin.com
- WINEX Core: https://github.com/WinexCoin/winex-core

---

**F4Pool WINEX GPU Miner v0.3.0** — portable GPU mining for WINEX, built with Go and OpenCL.
](https://github.com/emanwrxsti/winex-gpu/releases/tag/v0.3.1)
