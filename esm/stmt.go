//go:build !wasm

package esm

import (
	"go/ast"
	"go/token"
	"strings"

	. "webtyp.com/fmt"
)

func (e *emitter) emitBlock(b *ast.BlockStmt) error {
	e.buf.WriteString("{\n")
	e.indent++
	for _, st := range b.List {
		if err := e.emitStmt(st); err != nil {
			return err
		}
	}
	e.indent--
	e.writeIndent()
	e.buf.WriteByte('}')
	return nil
}

func (e *emitter) emitStmt(st ast.Stmt) error {
	switch s := st.(type) {
	case *ast.BlockStmt:
		e.writeIndent()
		if err := e.emitBlock(s); err != nil {
			return err
		}
		e.buf.WriteByte('\n')
	case *ast.DeclStmt:
		gd := s.Decl.(*ast.GenDecl)
		for _, spec := range gd.Specs {
			vs, ok := spec.(*ast.ValueSpec)
			if !ok {
				continue
			}
			for i, name := range vs.Names {
				e.writeIndent()
				val := e.zeroValue(vs.Type)
				if i < len(vs.Values) {
					v, err := e.expr(vs.Values[i])
					if err != nil {
						return err
					}
					val = v
				}
				e.write("let ", name.Name, " = ", val, ";\n")
			}
		}
	case *ast.AssignStmt:
		return e.emitAssign(s)
	case *ast.IncDecStmt:
		x, err := e.expr(s.X)
		if err != nil {
			return err
		}
		e.writeIndent()
		e.write(x, s.Tok.String() + ";\n")
	case *ast.ExprStmt:
		x, err := e.expr(s.X)
		if err != nil {
			return err
		}
		e.writeIndent()
		e.write(x, ";\n")
	case *ast.ReturnStmt:
		e.writeIndent()
		if len(s.Results) == 0 {
			e.buf.WriteString("return;\n")
			return nil
		}
		if len(s.Results) == 1 {
			v, err := e.expr(s.Results[0])
			if err != nil {
				return err
			}
			e.write("return ", v, ";\n")
			return nil
		}
		var parts []string
		for _, r := range s.Results {
			v, err := e.expr(r)
			if err != nil {
				return err
			}
			parts = append(parts, v)
		}
		e.write("return [", strings.Join(parts, ", "), "];\n")
	case *ast.IfStmt:
		return e.emitIf(s, true)
	case *ast.ForStmt:
		return e.emitFor(s)
	case *ast.RangeStmt:
		return e.emitRange(s)
	case *ast.SwitchStmt:
		return e.emitSwitch(s)
	case *ast.BranchStmt:
		e.writeIndent()
		e.write(s.Tok.String(), ";\n")
	default:
		return Err(ErrUnsupportedConstruct, "statement")
	}
	return nil
}

func (e *emitter) emitAssign(s *ast.AssignStmt) error {
	e.writeIndent()
	if len(s.Lhs) > 1 && len(s.Rhs) == 1 {
		var lhs []string
		for _, l := range s.Lhs {
			x, err := e.expr(l)
			if err != nil {
				return err
			}
			if x == "_" {
				lhs = append(lhs, "")
			} else {
				lhs = append(lhs, x)
			}
		}
		rhs, err := e.expr(s.Rhs[0])
		if err != nil {
			return err
		}
		kw := ""
		if s.Tok == token.DEFINE {
			kw = "let "
		}
		e.write(kw, "[", strings.Join(lhs, ", ") + "] = " + rhs + ";\n")
		return nil
	}
	for i := range s.Lhs {
		if i > 0 {
			e.writeIndent()
		}
		l, err := e.expr(s.Lhs[i])
		if err != nil {
			return err
		}
		r, err := e.expr(s.Rhs[i])
		if err != nil {
			return err
		}
		if l == "_" {
			e.write(r, ";\n")
			continue
		}
		if s.Tok == token.DEFINE {
			e.write("let ", l, " = ", r, ";\n")
		} else {
			e.write(l, " ", s.Tok.String() + " " + r + ";\n")
		}
	}
	return nil
}

func (e *emitter) emitIf(s *ast.IfStmt, leadIndent bool) error {
	if s.Init != nil {
		if leadIndent {
			e.writeIndent()
		}
		e.buf.WriteString("{\n")
		e.indent++
		if err := e.emitStmt(s.Init); err != nil {
			return err
		}
		noInit := *s
		noInit.Init = nil
		if err := e.emitIf(&noInit, true); err != nil {
			return err
		}
		e.indent--
		e.writeIndent()
		e.buf.WriteString("}\n")
		return nil
	}
	cond, err := e.expr(s.Cond)
	if err != nil {
		return err
	}
	if leadIndent {
		e.writeIndent()
	}
	e.write("if (", cond, ") ")
	if err := e.emitBlock(s.Body); err != nil {
		return err
	}
	if s.Else != nil {
		e.buf.WriteString(" else ")
		switch el := s.Else.(type) {
		case *ast.IfStmt:
			return e.emitIf(el, false)
		case *ast.BlockStmt:
			if err := e.emitBlock(el); err != nil {
				return err
			}
		}
	}
	e.buf.WriteByte('\n')
	return nil
}

func (e *emitter) emitFor(s *ast.ForStmt) error {
	e.writeIndent()
	initStr := ""
	if s.Init != nil {
		sub := &emitter{fset: e.fset, info: e.info}
		if err := sub.emitStmt(s.Init); err != nil {
			return err
		}
		initStr = strings.TrimSuffix(strings.TrimSpace(sub.buf.String()), ";")
		e.needStrHelpers = e.needStrHelpers || sub.needStrHelpers
	}
	condStr := ""
	if s.Cond != nil {
		c, err := e.expr(s.Cond)
		if err != nil {
			return err
		}
		condStr = c
	}
	postStr := ""
	if s.Post != nil {
		sub := &emitter{fset: e.fset, info: e.info}
		if err := sub.emitStmt(s.Post); err != nil {
			return err
		}
		postStr = strings.TrimSuffix(strings.TrimSpace(sub.buf.String()), ";")
		e.needStrHelpers = e.needStrHelpers || sub.needStrHelpers
	}
	e.write("for (", initStr, "; ", condStr, "; ", postStr, ") ")
	if err := e.emitBlock(s.Body); err != nil {
		return err
	}
	e.buf.WriteByte('\n')
	return nil
}

func (e *emitter) emitRange(s *ast.RangeStmt) error {
	x, err := e.expr(s.X)
	if err != nil {
		return err
	}
	idxName := "__i"
	if s.Key != nil {
		if id, ok := s.Key.(*ast.Ident); ok && id.Name != "_" {
			idxName = id.Name
		}
	}
	e.writeIndent()
	e.write("for (let ", idxName, " = 0; ", idxName, " < ", x, ".length; ", idxName, "++) {\n")
	e.indent++
	if s.Value != nil {
		if id, ok := s.Value.(*ast.Ident); ok && id.Name != "_" {
			e.writeIndent()
			e.write("const ", id.Name, " = ", x, "[", idxName, "];\n")
		}
	}
	for _, st := range s.Body.List {
		if err := e.emitStmt(st); err != nil {
			return err
		}
	}
	e.indent--
	e.writeIndent()
	e.buf.WriteString("}\n")
	return nil
}

func (e *emitter) emitSwitch(s *ast.SwitchStmt) error {
	tag := "true"
	if s.Tag != nil {
		t, err := e.expr(s.Tag)
		if err != nil {
			return err
		}
		tag = t
	}
	e.writeIndent()
	e.write("switch (", tag, ") {\n")
	e.indent++
	for _, item := range s.Body.List {
		cc := item.(*ast.CaseClause)
		if len(cc.List) == 0 {
			e.writeIndent()
			e.buf.WriteString("default:\n")
		} else {
			for _, v := range cc.List {
				ex, err := e.expr(v)
				if err != nil {
					return err
				}
				e.writeIndent()
				e.write("case ", ex, ":\n")
			}
		}
		e.indent++
		for _, st := range cc.Body {
			if err := e.emitStmt(st); err != nil {
				return err
			}
		}
		e.writeIndent()
		e.buf.WriteString("break;\n")
		e.indent--
	}
	e.indent--
	e.writeIndent()
	e.buf.WriteString("}\n")
	return nil
}

func (e *emitter) zeroValue(t ast.Expr) string {
	switch x := t.(type) {
	case *ast.Ident:
		switch x.Name {
		case "string":
			return `""`
		case "bool":
			return "false"
		case "int", "int64", "int32", "uint", "uint64", "float64", "float32", "byte", "rune":
			return "0"
		}
	case *ast.ArrayType:
		return "[]"
	}
	return "null"
}
