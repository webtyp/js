//go:build !wasm

package esm

import (
	"go/ast"
	"go/token"
	"go/types"
	"strings"

	. "webtyp.com/fmt"
)

func (e *emitter) expr(ex ast.Expr) (string, error) {
	switch x := ex.(type) {
	case *ast.BasicLit:
		if x.Kind == token.CHAR {
			// Single-character literal like '0' -> char code number (matches Go byte/rune math)
			r := strings.Trim(x.Value, "'")
			if len(r) == 1 {
				return fmtInt(int(r[0])), nil
			}
			return x.Value, nil
		}
		return x.Value, nil
	case *ast.Ident:
		if x.Name == "nil" {
			return "null", nil
		}
		return x.Name, nil
	case *ast.ParenExpr:
		inner, err := e.expr(x.X)
		if err != nil {
			return "", err
		}
		return "(" + inner + ")", nil
	case *ast.UnaryExpr:
		inner, err := e.expr(x.X)
		if err != nil {
			return "", err
		}
		if x.Op == token.AND {
			return inner, nil
		}
		return x.Op.String() + inner, nil
	case *ast.BinaryExpr:
		l, err := e.expr(x.X)
		if err != nil {
			return "", err
		}
		r, err := e.expr(x.Y)
		if err != nil {
			return "", err
		}
		op := x.Op.String()
		switch x.Op {
		case token.EQL:
			op = "==="
		case token.NEQ:
			op = "!=="
		}
		if x.Op == token.QUO && e.isIntType(x.X) && e.isIntType(x.Y) {
			return "Math.trunc(" + l + " / " + r + ")", nil
		}
		return "(" + l + " " + op + " " + r + ")", nil
	case *ast.IndexExpr:
		base, err := e.expr(x.X)
		if err != nil {
			return "", err
		}
		idx, err := e.expr(x.Index)
		if err != nil {
			return "", err
		}
		if e.isStringType(x.X) {
			return base + ".charCodeAt(" + idx + ")", nil
		}
		return base + "[" + idx + "]", nil
	case *ast.SliceExpr:
		base, err := e.expr(x.X)
		if err != nil {
			return "", err
		}
		lo := "0"
		if x.Low != nil {
			lo, err = e.expr(x.Low)
			if err != nil {
				return "", err
			}
		}
		if x.High == nil {
			return base + ".slice(" + lo + ")", nil
		}
		hi, err := e.expr(x.High)
		if err != nil {
			return "", err
		}
		return base + ".slice(" + lo + ", " + hi + ")", nil
	case *ast.SelectorExpr:
		base, err := e.expr(x.X)
		if err != nil {
			return "", err
		}
		if base == "strings" {
			e.needStrHelpers = true
			return "__str." + x.Sel.Name, nil
		}
		if base == "errors" && x.Sel.Name == "New" {
			return "String", nil
		}
		return base + "." + x.Sel.Name, nil
	case *ast.CompositeLit:
		return e.emitCompositeLit(x)
	case *ast.FuncLit:
		var params []string
		if x.Type.Params != nil {
			for _, field := range x.Type.Params.List {
				for _, n := range field.Names {
					params = append(params, n.Name)
				}
			}
		}
		sub := &emitter{fset: e.fset, info: e.info, indent: e.indent}
		if err := sub.emitBlock(x.Body); err != nil {
			return "", err
		}
		e.needStrHelpers = e.needStrHelpers || sub.needStrHelpers
		return "(" + strings.Join(params, ", ") + ") => " + sub.buf.String(), nil
	case *ast.CallExpr:
		return e.emitCall(x)
	default:
		return "", Err(ErrUnsupportedConstruct, "expression")
	}
}

func (e *emitter) emitCompositeLit(x *ast.CompositeLit) (string, error) {
	if _, isSlice := x.Type.(*ast.ArrayType); isSlice {
		var elems []string
		for _, el := range x.Elts {
			v, err := e.expr(el)
			if err != nil {
				return "", err
			}
			elems = append(elems, v)
		}
		return "[" + strings.Join(elems, ", ") + "]", nil
	}
	var fields []string
	for _, el := range x.Elts {
		kv, ok := el.(*ast.KeyValueExpr)
		if !ok {
			return "", Err(ErrUnsupportedConstruct, "unkeyed struct literal")
		}
		k, err := e.expr(kv.Key)
		if err != nil {
			return "", err
		}
		v, err := e.expr(kv.Value)
		if err != nil {
			return "", err
		}
		fields = append(fields, k+": "+v)
	}
	return "{" + strings.Join(fields, ", ") + "}", nil
}

func (e *emitter) emitCall(x *ast.CallExpr) (string, error) {
	if id, ok := x.Fun.(*ast.Ident); ok {
		switch id.Name {
		case "len":
			arg, err := e.expr(x.Args[0])
			if err != nil {
				return "", err
			}
			return arg + ".length", nil
		case "append":
			base, err := e.expr(x.Args[0])
			if err != nil {
				return "", err
			}
			var rest []string
			for _, a := range x.Args[1:] {
				v, err := e.expr(a)
				if err != nil {
					return "", err
				}
				rest = append(rest, v)
			}
			return "[..." + base + ", " + strings.Join(rest, ", ") + "]", nil
		case "string":
			arg, err := e.expr(x.Args[0])
			if err != nil {
				return "", err
			}
			if e.isIntType(x.Args[0]) {
				return "String.fromCharCode(" + arg + ")", nil
			}
			return "String(" + arg + ")", nil
		case "int", "int64", "int32", "byte", "rune":
			arg, err := e.expr(x.Args[0])
			if err != nil {
				return "", err
			}
			return "Math.trunc(" + arg + ")", nil
		}
	}
	fn, err := e.expr(x.Fun)
	if err != nil {
		return "", err
	}
	var args []string
	for _, a := range x.Args {
		v, err := e.expr(a)
		if err != nil {
			return "", err
		}
		args = append(args, v)
	}
	return fn + "(" + strings.Join(args, ", ") + ")", nil
}

func (e *emitter) isStringType(ex ast.Expr) bool {
	tv, ok := e.info.Types[ex]
	if !ok || tv.Type == nil {
		return false
	}
	b, ok := tv.Type.Underlying().(*types.Basic)
	return ok && b.Kind() == types.String
}

func (e *emitter) isIntType(ex ast.Expr) bool {
	tv, ok := e.info.Types[ex]
	if !ok || tv.Type == nil {
		return false
	}
	b, ok := tv.Type.Underlying().(*types.Basic)
	return ok && (b.Info()&types.IsInteger) != 0
}

func fmtInt(n int) string {
	if n == 0 {
		return "0"
	}
	var digits [20]byte
	i := len(digits)
	for n > 0 {
		i--
		digits[i] = byte('0' + n%10)
		n /= 10
	}
	return string(digits[i:])
}
