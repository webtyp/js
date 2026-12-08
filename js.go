//go:generate go run scripts/update_wasm_exec.go

package js

import (
	_ "embed"

	"webtyp.com/context"
	. "webtyp.com/fmt"
)

// Script represents a JS fragment produced by an SSR module.
// - Empty Name: Content is bundled into the global script.js.
// - Non-empty Name: Content is written as /public/<Name> (standalone file).
type Script struct {
	Name                string // Simple filename (e.g., "sw.js"); no separators or path traversals.
	Content             string
	Module              bool // True emits <script type="module">; false emits a classic script.
	BlobWorker          bool // True declares that this script spawns blob: Web Workers (emits worker-src 'self' blob: via csp.json).
	BlobMedia           bool // True declares that this package renders or prints blob: documents/media (emits frame-src/img-src/media-src blob: via csp.json).
	Camera              bool // True declares that this package opens the camera (emits Permissions-Policy camera=(self) via csp.json); without it the server keeps the camera closed.
	CrossOriginIsolated bool // True declares that this script needs SharedArrayBuffer (emits COOP/COEP headers via csp.json).
}

// String returns the raw content (for parity with webtyp/css Stylesheet.String()).
func (s *Script) String() string {
	return s.Content
}

// validate ensures Name is a simple filename.
func (s *Script) validate() {
	if s.Name == "" {
		return
	}
	if Contains(s.Name, "/") || Contains(s.Name, "\\") || Contains(s.Name, "..") {
		panic("js: Script.Name must be a simple filename, got " + s.Name)
	}
}

// Message is the payload of postMessage of a Web Worker.
type Message struct {
	Data []byte
}

// WebWorkerHandler answers the messages a Web Worker receives. It runs inside the Worker's own
// binary, registered with ServeWorker. A nil reply sends nothing back; an error reaches the
// page's onReply as its error.
type WebWorkerHandler interface {
	OnMessage(ctx *context.Context, msg *Message) (*Message, error)
}

// Runtime is the compiler a Web Worker binary was built with; its script must carry that
// compiler's wasm_exec.js, or the binary fails to instantiate on a missing runtime import. The
// zero value is not a compiler: WebWorker refuses it.
type Runtime uint8

const (
	// RuntimeTinyGo: small binaries and simd128 (webworker/main.go with //go:build wasm && tinygo).
	RuntimeTinyGo Runtime = iota + 1
	// RuntimeGo: the full standard library (webworker/main.go with //go:build wasm && !tinygo).
	RuntimeGo
)

//go:embed assets/wasm_exec_go.js
var wasmExecGo string

//go:embed assets/wasm_exec_tinygo.js
var wasmExecTinyGo string

const errUnknownRuntime = "js: WebWorker needs js.RuntimeTinyGo or js.RuntimeGo"

// glue returns the wasm_exec.js of r.
func (r Runtime) glue() string {
	switch r {
	case RuntimeTinyGo:
		return wasmExecTinyGo
	case RuntimeGo:
		return wasmExecGo
	}
	panic(errUnknownRuntime)
}

// WebWorker returns the standalone script that starts a Web Worker running its own binary,
// wasmURL (e.g. "/pdf.wasm"), built with rt: Web Workers are the only WebAssembly in a webtyp app
// (the page and the edge are ES Modules compiled with goesm). Inside that binary, js.ServeWorker(handler) answers the
// messages; the page talks to it with js.NewWorker(name, onReply). Messages that arrive while the
// binary is still starting are queued, not lost.
func WebWorker(name, wasmURL string, rt Runtime) *Script {
	s := &Script{Name: name}
	s.validate()

	content := rt.glue() + `
self.` + workerQueueName + ` = [];
self.onmessage = e => self.` + workerQueueName + `.push(e.data);
const go = new Go();
WebAssembly.instantiateStreaming(fetch("` + wasmURL + `"), go.importObject).then((result) => {
	go.run(result.instance);
});
`
	return &Script{Name: name, Content: content}
}

// workerQueueName is the global where the Worker script queues messages until ServeWorker runs.
const workerQueueName = "__webtyp_worker_queue"
