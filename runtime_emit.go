//go:build !wasm

package js

import "strings"

// RuntimeScript emits the single shared ES Module runtime for webtyp browser apps:
// reactive signals, DOM bindings, JSON RPC caller, and lazy Web Worker client.
// Emitted directly from Go so zero hand-written .js files exist in the ecosystem.
func RuntimeScript() *Script {
	var b strings.Builder
	b.WriteString("export function signal(initial){\n")
	b.WriteString("  let v=initial;const subs=new Set();\n")
	b.WriteString("  return{get:()=>v,set(next){if(Object.is(v,next))return;v=next;for(const fn of subs)fn(v);},subscribe(fn){subs.add(fn);return()=>subs.delete(fn);}};\n")
	b.WriteString("}\n")
	b.WriteString("export function bindText(el,src){const u=()=>el.textContent=String(typeof src==='function'?src():src.get());u();if(src&&src.subscribe)return src.subscribe(u);}\n")
	b.WriteString("export function bindState(el,key,val,src){const a='data-'+key;const u=()=>{const on=Boolean(typeof src==='function'?src():src.get());if(on)el.setAttribute(a,val);else el.removeAttribute(a);};u();if(src&&src.subscribe)return src.subscribe(u);}\n")
	b.WriteString("export async function rpcCall(url,payload){\n")
	b.WriteString("  try{\n")
	b.WriteString("    const res=await fetch(url,{method:'POST',credentials:'same-origin',headers:{'Content-Type':'application/json'},body:JSON.stringify(payload)});\n")
	b.WriteString("    const data=await res.json().catch(()=>null);\n")
	b.WriteString("    if(!res.ok)return[null,(data&&data.error)||res.statusText||'request failed'];\n")
	b.WriteString("    return[data,null];\n")
	b.WriteString("  }catch(e){return[null,String(e&&e.message||e)];}\n")
	b.WriteString("}\n")
	b.WriteString("export function lazyWorker(scriptURL){\n")
	b.WriteString("  let w=null;const q=[];\n")
	b.WriteString("  const ensure=()=>{if(w)return w;w=new Worker(scriptURL);w.onmessage=e=>{const p=q.shift();if(!p)return;const d=e.data||{};if(d.error)p.resolve([null,d.error]);else p.resolve([d.data||null,null]);};w.onerror=e=>{const p=q.shift();if(p)p.resolve([null,String(e.message||'worker error')]);};return w;};\n")
	b.WriteString("  return{call(payload){return new Promise(resolve=>{const bytes=payload instanceof Uint8Array?payload:new TextEncoder().encode(typeof payload==='string'?payload:JSON.stringify(payload));q.push({resolve});ensure().postMessage(bytes,[bytes.buffer]);});},terminate(){if(w){w.terminate();w=null;}}};\n")
	b.WriteString("}\n")
	return &Script{Name: "runtime.js", Content: b.String(), Module: true}
}

// LazyWorkerClient emits a tiny ES Module that lazily starts workerURL (e.g. "/pdf.worker.js")
// only on the first call, keeping initial page load at 0 KB of WASM.
func LazyWorkerClient(name, workerURL string) *Script {
	s := &Script{Name: name, Module: true}
	s.validate()
	var b strings.Builder
	b.WriteString("import { lazyWorker } from './runtime.js';\n")
	b.WriteString("const client = lazyWorker(")
	b.WriteString(quoteJSString(workerURL))
	b.WriteString(");\n")
	b.WriteString("export function call(payload){ return client.call(payload); }\n")
	b.WriteString("export function terminate(){ client.terminate(); }\n")
	s.Content = b.String()
	return s
}

func quoteJSString(s string) string {
	var b strings.Builder
	b.WriteByte('"')
	for i := 0; i < len(s); i++ {
		switch s[i] {
		case '\\':
			b.WriteString(`\\`)
		case '"':
			b.WriteString(`\"`)
		case '\n':
			b.WriteString(`\n`)
		default:
			b.WriteByte(s[i])
		}
	}
	b.WriteByte('"')
	return b.String()
}

// PageBootstrapESM returns the ES Module entrypoint Script that preloads webtyp-lang
// (if present in <meta name="webtyp-lang">) and dynamically imports the goesm-compiled
// application module (e.g. "/browser.js"). Zero wasm_exec.js, Trusted-Types safe.
func PageBootstrapESM(moduleURL string) *Script {
	if moduleURL == "" {
		panic("js: PageBootstrapESM needs the module URL (e.g. /browser.js)")
	}
	var b strings.Builder
	b.WriteString("const langMeta = document.querySelector('meta[name=\"webtyp-lang\"]');\n")
	b.WriteString("if (langMeta && langMeta.content) {\n")
	b.WriteString("  try { const r = await fetch(langMeta.content); if (r.ok) self.__webtypLang = await r.json(); } catch {}\n")
	b.WriteString("}\n")
	b.WriteString("await import(")
	b.WriteString(quoteJSString(moduleURL))
	b.WriteString(");\n")
	return &Script{Name: "", Content: b.String(), Module: true}
}
