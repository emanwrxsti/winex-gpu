# v0.3.1 Performance Edition (pre-release)

- Prepared SHA-256 midstate, expanded constant schedules, register-oriented rounds and packed hex/decimal conversions.
- Larger adaptive scan batches with exact nonce boundary handling.
- Fast and legacy OpenCL kernel modes; `--gpu` for targeted offline tests.
- Independent fatal runtime GPU session handling (healthy sessions continue).
- Compatible with existing saved profiles and WINEX Stratum wire protocol.
- No driver SDK, Python or additional runtime installation required beyond a working OpenCL graphics driver and supported OS.

Physical GPU validation and speed measurement are pending. See TEST-RESULTS.txt.
