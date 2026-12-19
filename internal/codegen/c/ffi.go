package c

import (
	"fmt"
	"strings"

	"github.com/claudioscheer/trux/internal/ast"
	"github.com/claudioscheer/trux/internal/ir"
)

func (e *funcEmitter) emitFFI(call *ir.FFICallExpr, arena string) (emittedExpr, error) {
	resultType := call.Typ.(*ast.TupleType).Types[0]
	outType, err := emitType(resultType)
	if err != nil {
		return emittedExpr{}, err
	}
	result, err := e.newTemp(call.Typ, "{0}")
	if err != nil {
		return emittedExpr{}, err
	}
	pre := []string{result.decl}
	params := []string{outType + "*"}
	values := []string{"&" + result.name + ".f0"}
	for _, arg := range call.Args {
		v, err := e.emitOrderedOperand(arg, e.scratch)
		if err != nil {
			return emittedExpr{}, err
		}
		pre = append(pre, v.prelude...)
		tmp, err := e.newTemp(arg.Type(), v.value)
		if err != nil {
			return emittedExpr{}, err
		}
		pre = append(pre, tmp.decl)
		t := arg.Type()
		slice, borrow := t.(*ast.SliceType)
		if borrow || t == ast.StringType {
			elem := "uint8_t"
			if borrow {
				elem, err = emitType(slice.Elem)
				if err != nil {
					return emittedExpr{}, err
				}
			}
			params = append(params, "const "+elem+"*", "size_t")
			values = append(values, tmp.name+".data", tmp.name+".len")
		} else {
			name, err := emitType(t)
			if err != nil {
				return emittedExpr{}, err
			}
			params = append(params, name)
			values = append(values, tmp.name)
		}
	}
	// The adapter definition and this prototype must agree. Never cast
	// native function pointers to force a mismatched call through.
	symbol := call.Symbol
	status := result.name + "_status"
	test := status + " != 0"
	if resultType == ast.FloatType {
		test += " || !isfinite(" + result.name + ".f0)"
	}
	pre = append(pre,
		fmt.Sprintf("extern int %s(%s);", symbol, strings.Join(params, ", ")),
		fmt.Sprintf("int %s = %s(%s);", status, symbol, strings.Join(values, ", ")),
		fmt.Sprintf("if (%s) { %s.f0 = 0; %s.f1 = rt_native_error(%s, %s); }", test, result.name, result.name, arena, status))
	return emittedExpr{prelude: pre, value: result.name}, nil
}
