# Go to ESM Compilation Pipeline

How `webtyp/js` and `webtyp/js/esm` emit the browser runtime and compile strict-subset Go packages to ES Modules with zero hand-written `.js` files.

```mermaid
flowchart TD
    GoPkg["Go package (input / widget)"] --> Parse["go/parser + go/types"]
    Parse --> Guard{"Strict webtyp subset?"}
    Guard -->|"unsafe / reflect / map / go / chan / generics"| Err["ErrUnsupportedConstruct"]
    Guard -->|valid| Emit["esm.CompilePackage(dir)"]
    Emit --> Mod["js.Script{Name, Content, Module: true}"]
    RT["js.RuntimeScript()"] --> ModRT["signals + DOM bind + rpcCall + lazyWorker"]
    Mod --> Sitec["webtyp/sitec (cache + minify + SRI)"]
    ModRT --> Sitec
```

1. `esm.CompilePackage` parses and type-checks a Go package using stdlib `go/parser` and `go/types`.
2. Any forbidden construct (`unsafe`, `reflect`, `map`, `go`, `chan`, generics) fails immediately with `ErrUnsupportedConstruct`.
3. Valid functions, constants, structs, and methods are lowered directly to ES Module syntax (`export function ...`).
4. `js.RuntimeScript()` emits the shared browser runtime (signals, DOM bindings, `rpcCall`, `lazyWorker`) from Go with zero `.js` files on disk.
5. `webtyp/sitec` caches, minifies, hashes, and emits `<script type="module" integrity="...">`.
