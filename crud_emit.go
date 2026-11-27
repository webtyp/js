//go:build !wasm

package js

import (
	"encoding/json"
	"strings"
)

// CRUDFieldSpec describes one form/list field emitted from a model.Definition for the JS CRUD runtime.
type CRUDFieldSpec struct {
	Name            string   `json:"name"`
	Label           string   `json:"label"`
	Help            string   `json:"help,omitempty"`
	Kind            string   `json:"kind"` // text, email, phone, textarea, checkbox, select, date
	Required        bool     `json:"required,omitempty"`
	ItemRole        string   `json:"item_role,omitempty"` // label, description, badge
	ShownWhenField  string   `json:"shown_when_field,omitempty"`
	ShownWhenValues []string `json:"shown_when_values,omitempty"`
	Options         []string `json:"options,omitempty"`
}

// CRUDScreenSpec describes a declarative CRUD screen emitted from Go (D5: 90% of modules).
type CRUDScreenSpec struct {
	ID                   string          `json:"id"`
	Title                string          `json:"title"`
	Description          string          `json:"description,omitempty"`
	Endpoint             string          `json:"endpoint"` // e.g. /api/client_directory/client
	ListsOnlyAfterSearch bool            `json:"lists_only_after_search,omitempty"`
	Fields               []CRUDFieldSpec `json:"fields"`
}

// CRUDScreenScript emits an ES Module that mounts a full schema-driven CRUD screen into #app
// using runtime.js (signals + rpcCall) and the app's CSS design tokens — zero hand-written .js files.
func CRUDScreenScript(spec CRUDScreenSpec) *Script {
	specJSON, _ := json.Marshal(spec)
	var b strings.Builder
	b.WriteString("import { signal, rpcCall } from './runtime.js';\n")
	b.WriteString("const SPEC = ")
	b.Write(specJSON)
	b.WriteString(";\n")
	b.WriteString(`
function el(tag, attrs, ...children) {
  const n = document.createElement(tag);
  if (attrs) for (const [k, v] of Object.entries(attrs)) {
    if (k === 'class') n.className = v;
    else if (k.startsWith('on') && typeof v === 'function') n.addEventListener(k.slice(2), v);
    else if (v !== false && v != null) n.setAttribute(k, v === true ? '' : String(v));
  }
  for (const c of children) {
    if (c == null || c === false) continue;
    n.appendChild(typeof c === 'string' ? document.createTextNode(c) : c);
  }
  return n;
}

export function mountCRUD(root) {
  const items = signal([]);
  const query = signal('');
  const selected = signal(null);
  const status = signal('');
  const editing = signal({});

  async function loadList(q) {
    status.set('Loading...');
    const [data, err] = await rpcCall(SPEC.endpoint, { action: 'list', search: q || '' });
    if (err) { status.set('Error: ' + err); return; }
    const list = Array.isArray(data) ? data : (data && (data.items || data.records || data.data)) || [];
    items.set(list);
    status.set(list.length + ' records');
  }

  async function saveRecord(ev) {
    ev.preventDefault();
    const rec = editing.get();
    for (const f of SPEC.fields) {
      if (f.required && !String(rec[f.name] || '').trim()) {
        status.set(f.label + ' is required');
        return;
      }
    }
    const action = rec.id ? 'update' : 'create';
    status.set('Saving...');
    const [data, err] = await rpcCall(SPEC.endpoint, { action, record: rec });
    if (err) { status.set('Error: ' + err); return; }
    status.set('Saved');
    selected.set(data || rec);
    loadList(query.get());
  }

  function render() {
    root.replaceChildren();
    const rec = editing.get();
    const list = items.get();
    const searchInput = el('input', {
      type: 'search',
      placeholder: 'Search ' + SPEC.title.toLowerCase() + '...',
      value: query.get(),
      oninput: (e) => { query.set(e.target.value); if (e.target.value.length >= 2 || !SPEC.lists_only_after_search) loadList(e.target.value); }
    });
    const newBtn = el('button', {
      type: 'button',
      class: 'wt-btn-primary',
      onclick: () => { selected.set({}); editing.set({}); render(); }
    }, '+ New');

    const header = el('header', { class: 'wt-crud-header' },
      el('div', null, el('h1', null, SPEC.title), SPEC.description ? el('p', { class: 'wt-subtle' }, SPEC.description) : null),
      el('div', { class: 'wt-crud-actions' }, searchInput, newBtn)
    );

    const listEl = el('aside', { class: 'wt-crud-list' },
      list.length === 0
        ? el('p', { class: 'wt-empty' }, SPEC.lists_only_after_search && !query.get() ? 'Type to search records.' : 'No records found.')
        : el('ul', null, ...list.map((it) => {
            const labelField = SPEC.fields.find(f => f.item_role === 'label') || SPEC.fields[0];
            const descFields = SPEC.fields.filter(f => f.item_role === 'description');
            const title = (labelField && it[labelField.name]) || it.id || 'Record';
            const sub = descFields.map(f => it[f.name]).filter(Boolean).join(' · ');
            return el('li', {
              class: selected.get() && selected.get().id === it.id ? 'wt-row wt-selected' : 'wt-row',
              onclick: () => { selected.set(it); editing.set({ ...it }); render(); }
            }, el('strong', null, String(title)), sub ? el('span', { class: 'wt-subtle' }, sub) : null);
          }))
    );

    const formFields = SPEC.fields.map((f) => {
      if (f.shown_when_field && f.shown_when_values && !f.shown_when_values.includes(String(rec[f.shown_when_field] || ''))) {
        return null;
      }
      let ctrl;
      if (f.kind === 'checkbox') {
        ctrl = el('input', {
          type: 'checkbox',
          checked: Boolean(rec[f.name]),
          onchange: (e) => { editing.set({ ...editing.get(), [f.name]: e.target.checked }); }
        });
      } else if (f.kind === 'textarea') {
        ctrl = el('textarea', {
          rows: 3,
          oninput: (e) => { editing.set({ ...editing.get(), [f.name]: e.target.value }); }
        }, String(rec[f.name] || ''));
      } else if (f.kind === 'select' && f.options && f.options.length > 0) {
        ctrl = el('select', {
          onchange: (e) => { editing.set({ ...editing.get(), [f.name]: e.target.value }); render(); }
        }, ...f.options.map(opt => el('option', { value: opt, selected: String(rec[f.name] || '') === opt }, opt)));
      } else {
        ctrl = el('input', {
          type: f.kind === 'email' ? 'email' : (f.kind === 'date' ? 'date' : 'text'),
          value: String(rec[f.name] || ''),
          required: f.required,
          oninput: (e) => { editing.set({ ...editing.get(), [f.name]: e.target.value }); }
        });
      }
      return el('label', { class: 'wt-field' },
        el('span', { class: 'wt-label' }, f.label + (f.required ? ' *' : '')),
        ctrl,
        f.help ? el('small', { class: 'wt-help' }, f.help) : null
      );
    });

    const formEl = el('form', { class: 'wt-crud-form', onsubmit: saveRecord },
      el('div', { class: 'wt-grid' }, ...formFields),
      el('div', { class: 'wt-form-footer' },
        el('span', { class: 'wt-status' }, status.get()),
        el('button', { type: 'submit', class: 'wt-btn-primary' }, rec.id ? 'Update' : 'Create')
      )
    );

    root.appendChild(el('div', { class: 'wt-crud-shell' }, header, el('div', { class: 'wt-crud-body' }, listEl, formEl)));
  }

  items.subscribe(render);
  status.subscribe(render);
  render();
  if (!SPEC.lists_only_after_search) loadList('');
}

const appRoot = document.getElementById('app');
if (appRoot) mountCRUD(appRoot);
`)
	return &Script{Name: "", Content: b.String(), Module: true}
}
