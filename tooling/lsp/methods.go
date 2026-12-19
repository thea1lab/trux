package main

import "github.com/claudioscheer/trux/internal/ast"

func (s *Server) receiverMethods(path, text string, pos Position, name string) []*ast.FuncDecl {
	g := loadSourceGraph(path, text, s.documents)
	file := g.files[path]
	if file == nil {
		return nil
	}
	cursor := tokenPositionFromLSP(pos)
	var typ ast.Type
	for _, fn := range file.program.Functions {
		if !containsPosition(fn.Body.Start, fn.Body.End, cursor) {
			continue
		}
		scope := map[string]localDefinition{}
		for _, p := range fn.Params {
			scope[p.Name] = localDefinition{Type: p.Type}
		}
		typ = visibleLocalsInBlock(fn.Body, scope, cursor)[name].Type
		break
	}
	ptr, pointer := typ.(*ast.PointerType)
	if pointer {
		typ = ptr.Elem
	}
	st, ok := typ.(*ast.StructType)
	if !ok {
		return nil
	}
	files := samePackageFiles(g, file)
	if st.Package != "" {
		files = nil
		for _, pkg := range directImportedPackages(path, text, s.documents) {
			if pkg.name == st.Package {
				files = pkg.files
				break
			}
		}
	}
	var methods []*ast.FuncDecl
	for _, unit := range files {
		for _, fn := range unit.program.Functions {
			if fn.Method == "" || st.Package != "" && !fn.Public {
				continue
			}
			t := fn.Params[0].Type
			p, isPtr := t.(*ast.PointerType)
			if isPtr != pointer {
				continue
			}
			if isPtr {
				t = p.Elem
			}
			if t.String() == st.Name {
				methods = append(methods, fn)
			}
		}
	}
	return methods
}
