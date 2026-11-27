//go:build !wasm

package js_test

import (
	"bytes"
	"compress/gzip"
	"os/exec"
	"strings"
	"testing"
	"time"

	"webtyp.com/js"
	"webtyp.com/js/esm"
)

const rutValidatorGo = `package rut

import (
	"errors"
	"strings"
)

func NormalizeRUT(raw string) (string, error) {
	s := strings.ToUpper(strings.ReplaceAll(strings.ReplaceAll(strings.TrimSpace(raw), ".", ""), "-", ""))
	if len(s) < 2 {
		return "", errors.New("rut too short")
	}
	body := s[:len(s)-1]
	dv := s[len(s)-1]
	sum := 0
	mult := 2
	for i := len(body) - 1; i >= 0; i-- {
		c := body[i]
		if c < '0' || c > '9' {
			return "", errors.New("rut invalid digit")
		}
		sum += int(c-'0') * mult
		mult++
		if mult > 7 {
			mult = 2
		}
	}
	rem := 11 - (sum % 11)
	expected := byte('0')
	if rem == 11 {
		expected = '0'
	} else if rem == 10 {
		expected = 'K'
	} else {
		expected = byte('0' + rem)
	}
	if dv != expected {
		return "", errors.New("rut invalid check digit")
	}
	return body + "-" + string(dv), nil
}
`

func TestESM_CompileValidator(t *testing.T) {
	start := time.Now()
	scr, err := esm.CompileSource("rut", rutValidatorGo)
	elapsed := time.Since(start)
	if err != nil {
		t.Fatalf("CompileSource failed: %v", err)
	}
	if !scr.Module || scr.Name != "rut.js" {
		t.Fatalf("unexpected script metadata: %+v", scr)
	}

	// Execute generated ESM in Node to prove 100% runtime parity with Go.
	runner := scr.Content + `
const [okVal, okErr] = NormalizeRUT("12.345.678-5");
if (okErr !== null || okVal !== "12345678-5") throw new Error("valid failed: " + okVal + " / " + okErr);
const [badVal, badErr] = NormalizeRUT("12.345.678-9");
if (badErr !== "rut invalid check digit") throw new Error("invalid failed: " + badVal + " / " + badErr);
console.log("OK");
`
	cmd := exec.Command("node", "--input-type=module", "-e", runner)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("node execution failed (%v):\n%s\n--- generated JS ---\n%s", err, string(out), scr.Content)
	}
	if strings.TrimSpace(string(out)) != "OK" {
		t.Fatalf("unexpected node output: %q", string(out))
	}

	var gz bytes.Buffer
	zw := gzip.NewWriter(&gz)
	_, _ = zw.Write([]byte(scr.Content))
	_ = zw.Close()
	t.Logf("rut.js compiled in %v (%d B raw, %d B gzip)", elapsed, len(scr.Content), gz.Len())
}

func TestESM_RejectUnsupported(t *testing.T) {
	cases := []struct {
		name string
		src  string
	}{
		{"unsafe", `package p; import "unsafe"; func F(x *int) uintptr { return uintptr(unsafe.Pointer(x)) }`},
		{"reflect", `package p; import "reflect"; func F(x any) string { return reflect.TypeOf(x).String() }`},
		{"map", `package p; func F() { m := map[string]int{}; _ = m }`},
		{"goroutine", `package p; func F() { go func() {}() }`},
		{"chan", `package p; func F() { ch := make(chan int); _ = ch }`},
		{"generics", `package p; func F[T any](v T) T { return v }`},
	}
	for _, tc := range cases {
		if _, err := esm.CompileSource(tc.name, tc.src); err == nil {
			t.Errorf("%s: expected error for unsupported construct, got nil", tc.name)
		}
	}
}

func TestRuntime_EmitsValidESM(t *testing.T) {
	rt := js.RuntimeScript()
	if !rt.Module || rt.Name != "runtime.js" {
		t.Fatalf("unexpected runtime metadata: %+v", rt)
	}
	workerCli := js.LazyWorkerClient("pdf_client.js", "/pdf.worker.js")
	if !workerCli.Module || !strings.Contains(workerCli.Content, "/pdf.worker.js") {
		t.Fatalf("unexpected worker client: %+v", workerCli)
	}

	check := rt.Content + `
const count = signal(0);
let seen = -1;
count.subscribe(v => { seen = v; });
count.set(3);
if (count.get() !== 3 || seen !== 3) throw new Error("signal failed");
console.log("RT_OK");
`
	cmd := exec.Command("node", "--input-type=module", "-e", check)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("runtime node execution failed (%v):\n%s", err, string(out))
	}
	if strings.TrimSpace(string(out)) != "RT_OK" {
		t.Fatalf("unexpected output: %q", string(out))
	}

	var gz bytes.Buffer
	zw := gzip.NewWriter(&gz)
	_, _ = zw.Write([]byte(rt.Content))
	_ = zw.Close()
	t.Logf("runtime.js: %d B raw, %d B gzip", len(rt.Content), gz.Len())
}
