package js_test

import (
	"testing"

	. "webtyp.com/fmt"
	"webtyp.com/js"
)

// A Worker script carries the wasm_exec.js of the compiler its binary was built with, and only
// that one: a binary served with the other compiler's glue fails on a missing runtime import.
func TestWebWorker_CarriesTheGlueOfItsRuntime(t *testing.T) {
	tinySigs := []string{"runtime.sleepTicks", "runtime.ticks"}
	goSigs := []string{"runtime.scheduleTimeoutEvent", "runtime.wasmExit"}
	for _, tc := range []struct {
		rt        js.Runtime
		want, not []string
	}{
		{js.RuntimeTinyGo, tinySigs, goSigs},
		{js.RuntimeGo, goSigs, tinySigs},
	} {
		c := js.WebWorker("w.worker.js", "/w.wasm", tc.rt).Content
		for _, sig := range tc.want {
			if !Contains(c, sig) {
				t.Errorf("runtime %d: missing signature %q", tc.rt, sig)
			}
		}
		for _, sig := range tc.not {
			if Contains(c, sig) {
				t.Errorf("runtime %d: carries the other compiler's signature %q", tc.rt, sig)
			}
		}
	}
}

// The zero Runtime names no compiler: WebWorker refuses it instead of guessing.
func TestWebWorker_ZeroRuntimePanics(t *testing.T) {
	defer func() {
		if r := recover(); r == nil || !Contains(Sprint(r), "js.RuntimeTinyGo or js.RuntimeGo") {
			t.Errorf("panic = %v, want the message naming both runtimes", r)
		}
	}()
	js.WebWorker("w.worker.js", "/w.wasm", 0)
}

func TestWebWorker_UsesGivenName(t *testing.T) {
	s := js.WebWorker("parser.worker.js", "/parser.wasm", js.RuntimeTinyGo)
	if s.Name != "parser.worker.js" {
		t.Errorf("WebWorker().Name = %q, want \"parser.worker.js\"", s.Name)
	}
}

// The Worker runs its own binary (compiled for speed), never the page's browser.wasm, and
// queues messages that arrive before that binary calls ServeWorker.
func TestWebWorker_LoadsItsOwnBinaryAndQueuesEarlyMessages(t *testing.T) {
	c := js.WebWorker("model.worker.js", "/worker.wasm", js.RuntimeGo).Content
	if !Contains(c, `fetch("/worker.wasm")`) {
		t.Error("worker script must fetch its own wasm URL")
	}
	if Contains(c, "/browser.wasm") {
		t.Error("worker script must not load the page binary browser.wasm")
	}
	if !Contains(c, "__webtyp_worker_queue") || !Contains(c, "self.onmessage") {
		t.Error("worker script must queue messages until ServeWorker takes over")
	}
}
