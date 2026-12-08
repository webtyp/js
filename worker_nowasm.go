//go:build !wasm

package js

// Worker is a no-op handle on non-WASM builds so browser packages that use Web Workers
// (such as webtyp.com/pdf/frontend) compile cleanly under host `go test` and `sitec`.
type Worker struct{}

// NewWorker returns a no-op Worker on non-WASM builds.
func NewWorker(scriptURL string, onReply func(msg *Message, err error)) *Worker {
	return &Worker{}
}

// Post is a no-op on non-WASM builds.
func (w *Worker) Post(msg *Message) {}

// Terminate is a no-op on non-WASM builds.
func (w *Worker) Terminate() {}
