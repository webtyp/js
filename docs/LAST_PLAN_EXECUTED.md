---
PLAN: "feat: typed ESM module builder, Go-to-ESM compiler subset, and client runtime"
EXECUTOR: local
REVIEWER: none
---

> Read AGENTS.md at the repo root before any change.
> **Finish by yourself:** when the delivery check passes, commit, push and open the pull request. Never ask whether to
> proceed or finalize — nobody answers, and a session that waits ends without your work.
> **Rama de trabajo:** `feat/frontend-js` (crear desde `main` antes de editar; nunca tocar `main` hasta cerrar la ola).

# Plan — `webtyp/js` (Fase 1a de `FRONTEND_JS_MASTER_PLAN`)

Objetivo: convertir `webtyp/js` en el motor tipado de emisión de módulos ES (`js.Module`) y compilación del subconjunto estricto de Go a ESM (`js/esm`) sobre `go/ast` + `go/types`, más el runtime cliente generado 100 % desde Go (señales, parcheo DOM, cliente RPC, cliente Worker perezoso), sin escribir archivos `.js` a mano.

## Tools

```bash
go install webtyp.com/devflow/cmd/gotest@latest
go install webtyp.com/lang/cmd/langc@latest
export PATH="$PATH:$(go env GOPATH)/bin"
export GOPRIVATE="webtyp.com/*,github.com/veltylabs/*"
export GOFLAGS="-mod=mod"
```

## Ecosystem search

- Buscado en `~/Dev/Project/webtyp` (`ls` + `grep -rli "esm\|transpil\|RenderJS"`): solo existe `webtyp/js` (hoy genera `PageBootstrap` y `WebWorker` con `wasm_exec.js` embebido) y `webtyp/sitec` (descubre `RenderJS() []*js.Script`). No existe ningún emisor de módulos ES ni transpilador Go → JS.
- Decisión: **extender** `webtyp/js` (mantiene su dominio único: generación tipada de JS para el navegador, espejo de `webtyp/css`).

## Design gate (api-design)

1. **Prior art:**
   - [`goesm`](https://github.com/goesm-dev/goesm): baja el AST tipado de Go directo a ES Modules anotados con `/* @__PURE__ */` para *tree-shaking* (PoC, dependencia externa inmadura).
   - [`GoScript`](https://github.com/s4wave/goscript): transpila Go completo a TypeScript legible, convirtiendo goroutines en `async/await` (arrastra complejidad de concurrencia Go completa que `webtyp` no necesita en widgets).
   - [`GopherJS`](https://github.com/gopherjs/gopherjs): transpila Go completo a JS clásico con planificador propio (desactualizado en versiones recientes de Go y sin ESM nativo).
   - **Por qué diferimos:** `webtyp` ya restringe el código cliente (sin `reflect`, sin `unsafe`, sin `map`, sin genéricos — skill **wasm** / **gocheck**). Un compilador acotado sobre `go/ast` + `go/types` en `webtyp/js/esm` cubre el 100 % del subconjunto `webtyp` (validadores `webtyp/input` + widgets complejos) con ~1.000 líneas auditables, sin dependencias externas ni planificador de goroutines.
2. **Novice-name test:**
   - `js.Script.Module` (`bool` en struct de configuración de salida: `true` emite `<script type="module">`, `false` script clásico) — claro junto a `Name` y `Content`.
   - `js.CompilePackage(dir string) (*js.Script, error)` en paquete `webtyp.com/js/esm` — verbo + objeto exacto.
   - `js.RuntimeScript() *js.Script` — runtime único (señales, parcheo DOM, `fetch` RPC, `LazyWorker`) emitido desde Go.
   - `js.LazyWorkerClient(name, workerURL string) *js.Script` — cliente JS que carga el Worker WASM solo al primer llamado.
3. **Complexity ledger:**
   - Conceptos que aprende el dev: `+1` (`js/esm` para compilar paquetes Go de cliente a ESM) / `−1` (adiós compilación LLVM/TinyGo para pantallas).
   - Archivos a tocar por módulo: `+0` / `−0` (sigue usando `RenderJS() []*js.Script`).
   - Líneas en el call site: `+0` / `−0`.
   - Formas de hacer lo mismo: `+0` (`PageBootstrap` se retira en Fase 4 cuando desaparece `browser.wasm`).
4. **Where it belongs:** `webtyp/js` es la única librería de emisión JS; el compilador vive en subpaquete `webtyp/js/esm` (`//go:build !wasm`, tooling de build consumido por `sitec`, nunca entra en binarios WASM). Evita acoplar `sitec` a la sintaxis de JS y evita acoplar `dom`/`input` a `sitec`.
5. **What it deletes:** en esta fase no borra `PageBootstrap` (aún usado por `main` hasta Fase 4); en Fase 4 borra `PageBootstrap`, `DefaultWasmURL` y `wasm_exec_go.js` (queda solo `wasm_exec_tinygo.js` para Workers WASM perezosos).

## APIs used

| Symbol | Exact signature | Tag | File |
|---|---|---|---|
| `js.Script` | `type Script struct { Name string; Content string; Module bool }` | local | `js.go` |
| `js.WebWorker` | `func WebWorker(name, wasmURL string) *Script` | v0.1.6 | `js.go` |
| `js.ServeWorker` | `func ServeWorker(h WebWorkerHandler)` | v0.1.6 | `worker_wasm.go` |

If a signature in the published tag differs from this table, stop and name the symbol in the PR; never adapt it by guessing.

## Etapas

### Etapa 1 — Diagrama de flujo y pruebas en rojo (TDD)
- Crear `docs/diagrams/ESM_PIPELINE.md` (mermaid `flowchart TD`: paquete Go → `go/types` + filtro de subconjunto → emisor ESM → `js.Script{Module: true}` → runtime + Worker perezoso).
- Crear `tests/esm_compile_test.go` y registrar filas en `docs/TESTS.md`:
  - `TestESM_CompileValidator`: compila una función pura Go equivalente a `NormalizeRUT` (bucles, slices, `strings`, `error`, múltiples retornos) y verifica que el ESM generado ejecuta en Node/Deno o parser sintáctico válido sin errores.
  - `TestESM_RejectUnsupported`: rechaza `unsafe`, `reflect`, `go fn()` y `chan` con error explícito `ErrUnsupportedConstruct` (`fmt.Err`).
  - `TestRuntime_EmitsValidESM`: verifica que `js.RuntimeScript()` emite un módulo ESM válido con `signal`, `mount`, `rpcCall` y `lazyWorker` (cero `.js` leídos de disco).

### Etapa 2 — `js.Script.Module` y `js.RuntimeScript()` (sin archivos `.js` manuales)
- Editar `js.go`: añadir campo `Module bool` a `Script` y constructores `RuntimeScript() *Script` y `LazyWorkerClient(name, workerURL string) *Script`.
- Crear `runtime_emit.go` (`//go:build !wasm`): construye el runtime ESM mínimo (señales reactivas, binding por id acuñado de `dom`, `fetch` RPC con manejo de errores, y `lazyWorker(scriptURL)` que instancia el `Worker` solo en la primera llamada y transfiere `ArrayBuffer`).
- **Anti-footgun:** este paquete en `!wasm` es tooling de build; no usar `//go:embed` de archivos `.js` escritos a mano para el runtime.

### Etapa 3 — Subpaquete `esm/` (compilador Go → ESM sobre `go/ast` + `go/types`)
- Crear `esm/compile.go`, `esm/expr.go`, `esm/stmt.go`, `esm/errors.go` (`//go:build !wasm`).
- Soportar el subconjunto `webtyp`: paquetes, constantes, structs, métodos, funciones con múltiples retornos (`[val, err]`), `if`/`else`, `for` (clásico y `range` sobre slices/strings), `switch`, slices, operadores aritméticos/lógicos y llamadas a primitivas del runtime (`dom`, `signal`, `rpc`).
- Rechazar en compilación `reflect`, `unsafe`, `map`, `go`, `chan` y genéricos con errores tipados (`fmt.Err`).
- Exportar `func CompilePackage(dir string) (*js.Script, error)`.

### Etapa 4 — PoC de medición (Fase 1 del master)
- Añadir prueba `tests/poc_metrics_test.go` que compile una pantalla de muestra (`form` + validador RUT + botón contador) a ESM, mida tiempo de compilación y tamaño gzip, y deje el resultado en `docs/ESM_BENCHMARK.md`.

### Etapa 5 — Traducciones y documentación
- Ejecutar `langc sync .` y rellenar cualquier clave vacía en `lang.json` (cero advertencias de reutilización).
- Actualizar `README.md` (≤150 líneas, 4 secciones de **documentation**) y `docs/ARCHITECTURE.md`.

## Delivery check

- `gotest` en verde (cero errores, cero advertencias de `docs/TESTS.md`).
- `langc sync .` sin claves faltantes ni advertencias.
- `grep -rn "TODO\|FIXME\|Deprecated" --include='*.go' .` sin hallazgos nuevos.
- Commit tras cada etapa en rama `feat/frontend-js`; nunca `git reset` ni `git checkout --`.

| Etapa | Qué | Estado |
|---|---|---|
| 1 | Diagrama `ESM_PIPELINE.md` + pruebas TDD en rojo | ⬜ |
| 2 | `Script.Module`, `RuntimeScript()`, `LazyWorkerClient()` | ⬜ |
| 3 | Compilador `esm/` sobre `go/ast` + `go/types` | ⬜ |
| 4 | PoC + medición tiempo/gzip en `docs/ESM_BENCHMARK.md` | ⬜ |
| 5 | `langc sync .` + `README.md` + `docs/ARCHITECTURE.md` | ⬜ |
