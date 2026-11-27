//go:build !wasm

package esm

import (
	"go/ast"
	"go/importer"
	"go/parser"
	"go/token"
	"go/types"
	"os"
	"path/filepath"
	"sort"
	"strings"

	. "webtyp.com/fmt"
	"webtyp.com/js"
)

// CompilePackage compiles a strict-subset Go package directory to an ES Module Script.
func CompilePackage(dir string) (*js.Script, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, Err(ErrCompileFailed, err)
	}
	fset := token.NewFileSet()
	var files []*ast.File
	var pkgName string
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".go") || strings.HasSuffix(e.Name(), "_test.go") {
			continue
		}
		full := filepath.Join(dir, e.Name())
		f, err := parser.ParseFile(fset, full, nil, 0)
		if err != nil {
			return nil, Err(ErrCompileFailed, err)
		}
		if pkgName == "" {
			pkgName = f.Name.Name
		}
		files = append(files, f)
	}
	if len(files) == 0 {
		return nil, Err(ErrCompileFailed, "no Go files in directory")
	}
	sort.Slice(files, func(i, j int) bool {
		return fset.File(files[i].Pos()).Name() < fset.File(files[j].Pos()).Name()
	})
	return compileFiles(fset, pkgName+".js", files)
}

// CompileSource compiles a single strict-subset Go source string to an ES Module Script.
func CompileSource(name, src string) (*js.Script, error) {
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, name+".go", src, 0)
	if err != nil {
		return nil, Err(ErrCompileFailed, err)
	}
	return compileFiles(fset, name+".js", []*ast.File{f})
}

func compileFiles(fset *token.FileSet, outName string, files []*ast.File) (*js.Script, error) {
	info := &types.Info{
		Types:      make(map[ast.Expr]types.TypeAndValue),
		Defs:       make(map[*ast.Ident]types.Object),
		Uses:       make(map[*ast.Ident]types.Object),
		Selections: make(map[*ast.SelectorExpr]*types.Selection),
	}
	conf := types.Config{Importer: importer.Default()}
	if _, err := conf.Check(outName, fset, files, info); err != nil {
		return nil, Err(ErrCompileFailed, err)
	}

	e := &emitter{fset: fset, info: info}
	for _, f := range files {
		if err := e.checkFile(f); err != nil {
			return nil, err
		}
	}
	for _, f := range files {
		if err := e.emitFile(f); err != nil {
			return nil, err
		}
	}

	var out strings.Builder
	if e.needStrHelpers {
		out.WriteString(strHelpersJS)
	}
	out.WriteString(e.buf.String())
	return &js.Script{Name: outName, Content: out.String(), Module: true}, nil
}

type emitter struct {
	fset           *token.FileSet
	info           *types.Info
	buf            strings.Builder
	indent         int
	needStrHelpers bool
}

func (e *emitter) checkFile(f *ast.File) error {
	for _, imp := range f.Imports {
		path := strings.Trim(imp.Path.Value, `"`)
		if path == "unsafe" || path == "reflect" {
			return Err(ErrUnsupportedConstruct, path)
		}
	}
	var bad error
	ast.Inspect(f, func(n ast.Node) bool {
		if bad != nil || n == nil {
			return false
		}
		switch x := n.(type) {
		case *ast.GoStmt:
			bad = Err(ErrUnsupportedConstruct, "go statement")
		case *ast.ChanType:
			bad = Err(ErrUnsupportedConstruct, "chan")
		case *ast.SendStmt:
			bad = Err(ErrUnsupportedConstruct, "chan send")
		case *ast.SelectStmt:
			bad = Err(ErrUnsupportedConstruct, "select")
		case *ast.MapType:
			bad = Err(ErrUnsupportedConstruct, "map")
		case *ast.FuncDecl:
			if x.Type.TypeParams != nil && len(x.Type.TypeParams.List) > 0 {
				bad = Err(ErrUnsupportedConstruct, "generics")
			}
		case *ast.TypeSpec:
			if x.TypeParams != nil && len(x.TypeParams.List) > 0 {
				bad = Err(ErrUnsupportedConstruct, "generics")
			}
		}
		return bad == nil
	})
	return bad
}

func (e *emitter) emitFile(f *ast.File) error {
	for _, decl := range f.Decls {
		switch d := decl.(type) {
		case *ast.GenDecl:
			if d.Tok == token.IMPORT || d.Tok == token.TYPE {
				continue
			}
			for _, spec := range d.Specs {
				vs := spec.(*ast.ValueSpec)
				for i, name := range vs.Names {
					if name.Name == "_" {
						continue
					}
					prefix := ""
					if ast.IsExported(name.Name) {
						prefix = "export "
					}
					kw := "let "
					if d.Tok == token.CONST {
						kw = "const "
					}
					val := "null"
					if i < len(vs.Values) {
						v, err := e.expr(vs.Values[i])
						if err != nil {
							return err
						}
						val = v
					}
					e.write(prefix, kw, name.Name, " = ", val, ";\n")
				}
			}
		case *ast.FuncDecl:
			if d.Recv != nil {
				continue // methods emitted as plain functions Receiver_Method
			}
			if err := e.emitFunc(d); err != nil {
				return err
			}
		}
	}
	return nil
}

func (e *emitter) emitFunc(fn *ast.FuncDecl) error {
	if ast.IsExported(fn.Name.Name) {
		e.buf.WriteString("export ")
	}
	e.write("function ", fn.Name.Name, "(")
	var params []string
	if fn.Type.Params != nil {
		for _, field := range fn.Type.Params.List {
			for _, n := range field.Names {
				params = append(params, n.Name)
			}
		}
	}
	e.write(strings.Join(params, ", "), ") ")
	if err := e.emitBlock(fn.Body); err != nil {
		return err
	}
	e.buf.WriteByte('\n')
	return nil
}

func (e *emitter) write(parts ...string) {
	for _, p := range parts {
		e.buf.WriteString(p)
	}
}

func (e *emitter) writeIndent() {
	for i := 0; i < e.indent; i++ {
		e.buf.WriteString("  ")
	}
}

const strHelpersJS = `const __str = {
  TrimSpace: (s) => s.trim(),
  ToUpper: (s) => s.toUpperCase(),
  ToLower: (s) => s.toLowerCase(),
  Contains: (s, sub) => s.includes(sub),
  HasPrefix: (s, p) => s.startsWith(p),
  HasSuffix: (s, suf) => s.endsWith(suf),
  ReplaceAll: (s, o, n) => s.split(o).join(n),
  Split: (s, sep) => s.split(sep),
  Join: (arr, sep) => arr.join(sep),
};
`
