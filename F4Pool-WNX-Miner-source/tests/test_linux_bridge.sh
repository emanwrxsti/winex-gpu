#!/usr/bin/env bash
# No real GPU or pool connection. Simulated OpenCL driver uses host hash code.
set -euo pipefail
cd -- "$(dirname -- "$0")/.."
bin=${1:-./f4pool-wnx-miner}
bin=$(realpath -- "$bin")
tmp=$(mktemp -d)
trap 'rm -rf -- "$tmp"' EXIT
clang -x cl -cl-std=CL1.2 -DWNX_HOST_TEST -O2 -fPIC -c wnx.cl -o "$tmp/kernel.o"
gcc -shared -fPIC -O2 -Wl,--no-undefined tests/mock_opencl.c "$tmp/kernel.o" -o "$tmp/libOpenCL.so.1"
LD_LIBRARY_PATH="$tmp" "$bin" --list-gpus | tee "$tmp/list.log"
grep -q 'MOCK NVIDIA' "$tmp/list.log"
grep -q 'MOCK Radeon' "$tmp/list.log"
LD_LIBRARY_PATH="$tmp" "$bin" --self-test | tee "$tmp/self.log"
grep -q 'PASS: GPU0 digest and nonce-search self-tests' "$tmp/self.log"
grep -q 'PASS: GPU1 digest and nonce-search self-tests' "$tmp/self.log"
LD_LIBRARY_PATH="$tmp" "$bin" --kernel legacy --self-test --gpu 0 | tee "$tmp/legacy.log"
grep -q 'PASS: GPU0 digest and nonce-search self-tests' "$tmp/legacy.log"
# Quit at the menu, with no profile or network request.
printf 'q\n' | XDG_CONFIG_HOME="$tmp/config" LD_LIBRARY_PATH="$tmp" "$bin" | tee "$tmp/menu.log"
grep -q 'Create new profile' "$tmp/menu.log"
test ! -e "$tmp/config/F4Pool/WNXMiner/profiles.json"
echo 'PASS: Linux cgo bridge, two simulated devices, self-tests, menu exit; no real GPU benchmark or pool connection.'
