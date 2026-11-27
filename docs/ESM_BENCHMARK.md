# Go → ESM PoC Benchmark (2026-11-27)

Measured via `go test -v ./tests -run 'TestESM_|TestRuntime_'` on `feat/frontend-js`:

| Artifact | Compile time | Raw size | Gzip size | Notes |
|---|---|---|---|---|
| `runtime.js` (`js.RuntimeScript()`) | < 1 ms | 1,695 B | **824 B** | `signal`, `bindText`, `bindState`, `rpcCall`, `lazyWorker` — 0 hand-written `.js` files |
| `rut.js` (`esm.CompileSource` — full `NormalizeRUT`) | **39.3 ms** | 1,307 B | **610 B** | Executed in Node v22 (`--input-type=module`) with 100 % Go parity |
| Baseline `browser.wasm` (TinyGo, `WASM_SIZE_MASTER_PLAN`) | ~25–30 s | 1.44 MB | **472 KB** | Monolithic LLVM build |
| Lazy `/pdf.wasm` Worker (`webtyp/pdf` `feat/frontend-js`) | ~20 s | 759 KB | **287 KB** | Loaded on demand in Web Worker (0 KB on initial page load) |
