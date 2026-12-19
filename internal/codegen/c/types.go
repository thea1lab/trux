package c

import (
	"bytes"
	"fmt"
	"sort"
	"strings"

	"github.com/claudioscheer/trux/internal/ast"
	"github.com/claudioscheer/trux/internal/ir"
	semtypes "github.com/claudioscheer/trux/internal/types"
)

func isOpaqueRuntimeStructName(name string) bool {
	return ir.IsOpaqueRuntimeStructName(name)
}

func isOpaqueRuntimePointer(typ ast.Type) bool {
	return ir.IsOpaqueRuntimePointer(typ)
}

func isStringBuilderPointer(typ ast.Type) bool {
	return ir.IsStringBuilderPointer(typ)
}

func isRandRngPointer(typ ast.Type) bool {
	return ir.IsRandRngPointer(typ)
}

func emitDefaultValueForProgram(program *ir.Program, typ ast.Type, targetArena string) (string, error) {
	switch t := typ.(type) {
	case ast.ScalarType:
		switch {
		case ast.TypeEqual(t, ast.IntType):
			return "0", nil
		case ast.TypeEqual(t, ast.Int32Type):
			return "((int32_t)0)", nil
		case ast.TypeEqual(t, ast.Uint8Type):
			return "((uint8_t)0)", nil
		case ast.TypeEqual(t, ast.Uint32Type):
			return "((uint32_t)0)", nil
		case ast.TypeEqual(t, ast.FloatType):
			return "0.0", nil
		case ast.TypeEqual(t, ast.Float32Type):
			return "0.0f", nil
		case ast.TypeEqual(t, ast.BoolType):
			return "false", nil
		case ast.TypeEqual(t, ast.StringType):
			return "RT_LIT(rt_string, NULL, 0)", nil
		case ast.TypeEqual(t, ast.ErrorType):
			return "NULL", nil
		default:
			return "", fmt.Errorf("unsupported default value type %s", typ)
		}
	case *ast.EnumType:
		return "0", nil
	case *ast.PointerType:
		return "NULL", nil
	case *ast.SliceType:
		cType, err := emitType(t)
		if err != nil {
			return "", err
		}
		return fmt.Sprintf("RT_LIT(%s, NULL, 0)", cType), nil
	case *ast.ArrayType:
		cType, err := emitType(t)
		if err != nil {
			return "", err
		}
		elemCType, err := emitType(t.Elem)
		if err != nil {
			return "", err
		}
		return fmt.Sprintf("RT_LIT(%s, (%s*)rt_arena_alloc_count(%s, %d, sizeof(%s), true), %d)", cType, elemCType, targetArena, t.Length, elemCType, t.Length), nil
	case *ast.ListType:
		newFn, err := listHelper("new", t)
		if err != nil {
			return "", err
		}
		return fmt.Sprintf("%s(%s, 0)", newFn, targetArena), nil
	case *ast.MapType:
		mapName, err := mapRuntimeName(t)
		if err != nil {
			return "", err
		}
		return fmt.Sprintf("rt_map_%s_new(%s, 0)", mapName, targetArena), nil
	case *ast.StructType:
		cType, err := emitType(t)
		if err != nil {
			return "", err
		}
		if program == nil {
			return fmt.Sprintf("RT_LIT(%s, 0)", cType), nil
		}
		sig, ok := program.Structs[t.TargetName()]
		if !ok || len(sig.Fields) == 0 {
			return fmt.Sprintf("RT_LIT(%s, 0)", cType), nil
		}
		var vals []string
		for _, f := range sig.Fields {
			v, err := emitDefaultValueForProgram(program, f.Type, targetArena)
			if err != nil {
				return "", err
			}
			vals = append(vals, v)
		}
		return fmt.Sprintf("RT_LIT(%s, %s)", cType, strings.Join(vals, ", ")), nil
	default:
		return "", fmt.Errorf("unsupported default value type %s", typ)
	}
}

func emitType(typ ast.Type) (string, error) {
	switch typ := typ.(type) {
	case *ast.FunctionType:
		name := "trux_callback_" + typ.Result.String()
		for _, arg := range typ.Params {
			name += "_" + arg.String()
		}
		return name, nil
	case ast.ScalarType:
		switch {
		case ast.TypeEqual(typ, ast.IntType):
			return "int64_t", nil
		case ast.TypeEqual(typ, ast.Int32Type):
			return "int32_t", nil
		case ast.TypeEqual(typ, ast.Uint8Type):
			return "uint8_t", nil
		case ast.TypeEqual(typ, ast.Uint32Type):
			return "uint32_t", nil
		case ast.TypeEqual(typ, ast.FloatType):
			return "double", nil
		case ast.TypeEqual(typ, ast.Float32Type):
			return "float", nil
		case ast.TypeEqual(typ, ast.StringType):
			return "rt_string", nil
		case ast.TypeEqual(typ, ast.BoolType):
			return "bool", nil
		case ast.TypeEqual(typ, ast.ErrorType):
			return "rt_error", nil
		default:
			return "", fmt.Errorf("unsupported type %s", typ)
		}
	case *ast.EnumType:
		return "int64_t", nil
	case *ast.TupleType:
		return tupleTypeName(typ)
	case *ast.StructType:
		if typ.TargetName() == "trux_sqlite_db" {
			return "trux_sqlite_db", nil
		}
		if typ.TargetName() == "trux_sqlite_stmt" {
			return "trux_sqlite_stmt", nil
		}
		if typ.TargetName() == "trux_string_builder" {
			return "trux_string_builder", nil
		}
		if typ.TargetName() == "trux_rand_rng" {
			return "trux_rand_rng", nil
		}
		if isOpaqueRuntimeStruct(typ.TargetName()) {
			return typ.TargetName(), nil
		}
		return mangleStruct(typ.TargetName()), nil
	case *ast.PointerType:
		elem, err := emitType(typ.Elem)
		if err != nil {
			return "", err
		}
		return elem + "*", nil
	case *ast.MapType:
		name, err := mapRuntimeName(typ)
		if err != nil {
			return "", err
		}
		return "rt_map_" + name + "*", nil
	case *ast.ArrayType:
		name, err := elemRuntimeName(typ.Elem)
		if err != nil {
			return "", err
		}
		return "rt_array_" + name, nil
	case *ast.SliceType:
		name, err := elemRuntimeName(typ.Elem)
		if err != nil {
			return "", err
		}
		return "rt_slice_" + name, nil
	case *ast.ListType:
		name, err := elemRuntimeName(typ.Elem)
		if err != nil {
			return "", err
		}
		return "rt_list_" + name + "*", nil
	case *ast.GPUBufferType:
		name, err := gpuElemName(typ.Elem)
		if err != nil {
			return "", err
		}
		return "rt_gpu_buffer_" + name, nil
	default:
		return "", fmt.Errorf("unsupported type %s", typ)
	}
}

func emitClone(typ ast.Type, targetArena string, value string) (string, error) {
	cloneFn, err := cloneHelper(typ)
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("%s(%s, %s)", cloneFn, targetArena, value), nil
}

func isCollectionType(typ ast.Type) bool {
	_, ok := ast.ElementType(typ)
	return ok
}

func isDynamicType(typ ast.Type) bool {
	if tuple, ok := typ.(*ast.TupleType); ok {
		for _, elem := range tuple.Types {
			if isDynamicType(elem) {
				return true
			}
		}
		return false
	}
	switch typ.(type) {
	case *ast.StructType, *ast.PointerType, *ast.MapType:
		return true
	}
	return ast.TypeEqual(typ, ast.StringType) || ast.TypeEqual(typ, ast.ErrorType) || isCollectionType(typ)
}

func collectionHelper(op string, typ ast.Type) (string, error) {
	switch typ := typ.(type) {
	case *ast.ArrayType:
		name, err := elemRuntimeName(typ.Elem)
		if err != nil {
			return "", err
		}
		return "rt_array_" + name + "_" + op, nil
	case *ast.SliceType:
		name, err := elemRuntimeName(typ.Elem)
		if err != nil {
			return "", err
		}
		return "rt_slice_" + name + "_" + op, nil
	case *ast.ListType:
		return listHelper(op, typ)
	case *ast.MapType:
		name, err := mapRuntimeName(typ)
		if err != nil {
			return "", err
		}
		return "rt_map_" + name + "_" + op, nil
	default:
		return "", fmt.Errorf("unsupported collection type %s", typ)
	}
}

func listHelper(op string, typ ast.Type) (string, error) {
	listType, ok := typ.(*ast.ListType)
	if !ok {
		return "", fmt.Errorf("unsupported list type %s", typ)
	}
	name, err := elemRuntimeName(listType.Elem)
	if err != nil {
		return "", err
	}
	return "rt_list_" + name + "_" + op, nil
}

func sliceMakeHelper(typ ast.Type) (string, error) {
	sliceType, ok := typ.(*ast.SliceType)
	if !ok {
		return "", fmt.Errorf("make expects slice type, got %s", typ)
	}
	name, err := elemRuntimeName(sliceType.Elem)
	if err != nil {
		return "", err
	}
	return "rt_make_slice_" + name, nil
}

func cloneHelper(typ ast.Type) (string, error) {
	if ast.TypeEqual(typ, ast.StringType) {
		return "rt_string_clone", nil
	}
	if ast.TypeEqual(typ, ast.ErrorType) {
		return "rt_error_clone", nil
	}
	if isCollectionType(typ) {
		return collectionHelper("clone", typ)
	}
	switch t := typ.(type) {
	case *ast.StructType:
		return mangleStruct(t.TargetName()) + "_clone", nil
	case *ast.PointerType:
		name, err := elemRuntimeName(t)
		if err != nil {
			return "", err
		}
		return "rt_" + name + "_clone", nil
	case *ast.MapType:
		name, err := mapRuntimeName(t)
		if err != nil {
			return "", err
		}
		return "rt_map_" + name + "_clone", nil
	}
	return "", fmt.Errorf("clone does not support %s", typ)
}

func mapRuntimeName(typ *ast.MapType) (string, error) {
	k, err := elemRuntimeName(typ.Key)
	if err != nil {
		return "", err
	}
	v, err := elemRuntimeName(typ.Value)
	if err != nil {
		return "", err
	}
	return k + "_" + v, nil
}

func elemRuntimeName(typ ast.Type) (string, error) {
	switch typ := typ.(type) {
	case ast.ScalarType:
		switch {
		case ast.TypeEqual(typ, ast.IntType):
			return "int", nil
		case ast.TypeEqual(typ, ast.Int32Type):
			return "int32", nil
		case ast.TypeEqual(typ, ast.Uint8Type):
			return "uint8", nil
		case ast.TypeEqual(typ, ast.Uint32Type):
			return "uint32", nil
		case ast.TypeEqual(typ, ast.FloatType):
			return "float", nil
		case ast.TypeEqual(typ, ast.Float32Type):
			return "float32", nil
		case ast.TypeEqual(typ, ast.BoolType):
			return "bool", nil
		case ast.TypeEqual(typ, ast.StringType):
			return "string", nil
		case ast.TypeEqual(typ, ast.ErrorType):
			return "error", nil
		default:
			return "", fmt.Errorf("unsupported element type %s", typ)
		}
	case *ast.EnumType:
		return "int", nil
	case *ast.StructType:
		name := typ.TargetName()
		return fmt.Sprintf("struct_%d_%s", len(name), name), nil
	case *ast.PointerType:
		name, err := elemRuntimeName(typ.Elem)
		if err != nil {
			return "", err
		}
		return "ptr_" + name, nil
	case *ast.MapType:
		name, err := mapRuntimeName(typ)
		if err != nil {
			return "", err
		}
		return "map_" + name, nil
	case *ast.ArrayType:
		name, err := elemRuntimeName(typ.Elem)
		if err != nil {
			return "", err
		}
		return "array_" + name, nil
	case *ast.SliceType:
		name, err := elemRuntimeName(typ.Elem)
		if err != nil {
			return "", err
		}
		return "slice_" + name, nil
	case *ast.ListType:
		name, err := elemRuntimeName(typ.Elem)
		if err != nil {
			return "", err
		}
		return "list_" + name, nil
	case *ast.GPUBufferType:
		name, err := gpuElemName(typ.Elem)
		if err != nil {
			return "", err
		}
		return "gpu_buffer_" + name, nil
	default:
		return "", fmt.Errorf("unsupported element type %s", typ)
	}
}

func isBuiltinCollectionElem(typ ast.Type) bool {
	if _, isEnum := typ.(*ast.EnumType); isEnum {
		return true
	}
	return ast.TypeEqual(typ, ast.IntType) ||
		ast.TypeEqual(typ, ast.Int32Type) ||
		ast.TypeEqual(typ, ast.Uint8Type) ||
		ast.TypeEqual(typ, ast.Uint32Type) ||
		ast.TypeEqual(typ, ast.FloatType) ||
		ast.TypeEqual(typ, ast.Float32Type) ||
		ast.TypeEqual(typ, ast.BoolType) ||
		ast.TypeEqual(typ, ast.StringType)
}

type mapFamily struct {
	typ      *ast.MapType
	name     string
	keyName  string
	keyCType string
	valName  string
	valCType string
	eqFn     string
	hashFn   string
	zeroVal  string
}

func mapKeyHelpers(keyType ast.Type) (string, string, error) {
	if _, isEnum := keyType.(*ast.EnumType); isEnum {
		return "rt_eq_int", "rt_hash_int", nil
	}
	switch {
	case ast.TypeEqual(keyType, ast.IntType):
		return "rt_eq_int", "rt_hash_int", nil
	case ast.TypeEqual(keyType, ast.Int32Type):
		return "rt_eq_int32", "rt_hash_int32", nil
	case ast.TypeEqual(keyType, ast.Uint8Type):
		return "rt_eq_uint8", "rt_hash_uint8", nil
	case ast.TypeEqual(keyType, ast.Uint32Type):
		return "rt_eq_uint32", "rt_hash_uint32", nil
	case ast.TypeEqual(keyType, ast.BoolType):
		return "rt_eq_bool", "rt_hash_bool", nil
	case ast.TypeEqual(keyType, ast.StringType):
		return "rt_eq_string", "rt_hash_string", nil
	case isPointerType(keyType):
		return "rt_eq_ptr", "rt_hash_ptr", nil
	default:
		return "", "", fmt.Errorf("unsupported map key type %s", keyType)
	}
}

func isPointerType(typ ast.Type) bool {
	_, ok := typ.(*ast.PointerType)
	return ok
}

func emitStaticZeroValue(program *ir.Program, typ ast.Type) (string, error) {
	switch t := typ.(type) {
	case ast.ScalarType:
		switch {
		case ast.TypeEqual(t, ast.IntType):
			return "0", nil
		case ast.TypeEqual(t, ast.Int32Type):
			return "((int32_t)0)", nil
		case ast.TypeEqual(t, ast.Uint8Type):
			return "((uint8_t)0)", nil
		case ast.TypeEqual(t, ast.Uint32Type):
			return "((uint32_t)0)", nil
		case ast.TypeEqual(t, ast.FloatType):
			return "0.0", nil
		case ast.TypeEqual(t, ast.Float32Type):
			return "0.0f", nil
		case ast.TypeEqual(t, ast.BoolType):
			return "false", nil
		case ast.TypeEqual(t, ast.StringType):
			return "RT_LIT(rt_string, NULL, 0)", nil
		case ast.TypeEqual(t, ast.ErrorType):
			return "NULL", nil
		default:
			return "", fmt.Errorf("unsupported zero value type %s", typ)
		}
	case *ast.EnumType:
		return "0", nil
	case *ast.PointerType, *ast.ListType, *ast.MapType:
		return "NULL", nil
	case *ast.ArrayType, *ast.SliceType:
		cType, err := emitType(t)
		if err != nil {
			return "", err
		}
		return fmt.Sprintf("RT_LIT(%s, NULL, 0)", cType), nil
	case *ast.StructType:
		cType, err := emitType(t)
		if err != nil {
			return "", err
		}
		if program == nil {
			return fmt.Sprintf("RT_LIT(%s, 0)", cType), nil
		}
		sig, ok := program.Structs[t.TargetName()]
		if !ok || len(sig.Fields) == 0 {
			return fmt.Sprintf("RT_LIT(%s, 0)", cType), nil
		}
		vals := make([]string, 0, len(sig.Fields))
		for _, f := range sig.Fields {
			v, err := emitStaticZeroValue(program, f.Type)
			if err != nil {
				return "", err
			}
			vals = append(vals, v)
		}
		return fmt.Sprintf("RT_LIT(%s, %s)", cType, strings.Join(vals, ", ")), nil
	default:
		return "", fmt.Errorf("unsupported zero value type %s", typ)
	}
}

func emitCloneValueExpr(typ ast.Type, arenaExpr string, valueExpr string) (string, error) {
	switch t := typ.(type) {
	case ast.ScalarType:
		if ast.IsNumericType(typ) || ast.TypeEqual(typ, ast.BoolType) {
			return valueExpr, nil
		}
	case *ast.EnumType:
		return valueExpr, nil
	case *ast.GPUBufferType:
		return valueExpr, nil
	case *ast.PointerType:
		if isOpaqueRuntimePointer(t) {
			return valueExpr, nil
		}
	case *ast.StructType:
		if isOpaqueRuntimeStructName(t.TargetName()) {
			return valueExpr, nil
		}
	}
	fn, err := cloneHelper(typ)
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("%s(%s, %s)", fn, arenaExpr, valueExpr), nil
}

func emitProgramTypes(out *bytes.Buffer, program *ir.Program) error {
	for _, typ := range program.UsedTypes {
		if callback, ok := typ.(*ast.FunctionType); ok {
			name, _ := emitType(callback)
			result, err := emitType(callback.Result)
			if err != nil {
				return err
			}
			args := []string{"rt_context*", "rt_arena*"}
			for _, param := range callback.Params {
				arg, err := emitType(param)
				if err != nil {
					return err
				}
				args = append(args, arg)
			}
			fmt.Fprintf(out, "typedef %s (*%s)(%s);\n", result, name, strings.Join(args, ", "))
		}
	}
	seenStructs := map[string]bool{}
	var structOrder []semtypes.StructSig
	seenPtrs := map[string]bool{}
	var pointers []*ast.PointerType
	seenCols := map[string]bool{}
	var collections []collectionFamily
	colByName := map[string]collectionFamily{}
	seenMaps := map[string]bool{}
	var maps []mapFamily
	mapByName := map[string]mapFamily{}

	var visitType func(typ ast.Type) error
	ensureCollectionElem := func(elem ast.Type) error {
		if err := visitType(elem); err != nil {
			return err
		}
		if isBuiltinCollectionElem(elem) {
			return nil
		}
		name, err := elemRuntimeName(elem)
		if err != nil {
			return err
		}
		if seenCols[name] {
			return nil
		}
		cType, err := emitType(elem)
		if err != nil {
			return err
		}
		cloneFn, err := cloneHelper(elem)
		if err != nil {
			return err
		}
		seenCols[name] = true
		fam := collectionFamily{name: name, cType: cType, cloneFn: cloneFn}
		collections = append(collections, fam)
		colByName[name] = fam
		return nil
	}

	visitStruct := func(name string) error {
		if name == "trux_sqlite_db" || name == "trux_sqlite_stmt" || name == "trux_string_builder" || name == "trux_rand_rng" || isOpaqueRuntimeStruct(name) {
			return nil
		}
		if seenStructs[name] {
			return nil
		}
		sig, ok := program.Structs[name]
		if !ok {
			return nil
		}
		seenStructs[name] = true
		for _, f := range sig.Fields {
			if err := visitType(f.Type); err != nil {
				return err
			}
		}
		structOrder = append(structOrder, sig)
		return nil
	}

	visitType = func(typ ast.Type) error {
		if typ == nil {
			return nil
		}
		switch t := typ.(type) {
		case *ast.StructType:
			return visitStruct(t.TargetName())
		case *ast.PointerType:
			if err := visitType(t.Elem); err != nil {
				return err
			}
			name, err := elemRuntimeName(t)
			if err != nil {
				return err
			}
			if !seenPtrs[name] {
				seenPtrs[name] = true
				pointers = append(pointers, t)
			}
			return nil
		case *ast.ArrayType:
			return ensureCollectionElem(t.Elem)
		case *ast.SliceType:
			return ensureCollectionElem(t.Elem)
		case *ast.ListType:
			return ensureCollectionElem(t.Elem)
		case *ast.MapType:
			if err := ensureCollectionElem(t.Key); err != nil {
				return err
			}
			if err := ensureCollectionElem(t.Value); err != nil {
				return err
			}
			mName, err := mapRuntimeName(t)
			if err != nil {
				return err
			}
			if seenMaps[mName] {
				return nil
			}
			kName, err := elemRuntimeName(t.Key)
			if err != nil {
				return err
			}
			kCType, err := emitType(t.Key)
			if err != nil {
				return err
			}
			vName, err := elemRuntimeName(t.Value)
			if err != nil {
				return err
			}
			vCType, err := emitType(t.Value)
			if err != nil {
				return err
			}
			eqFn, hashFn, err := mapKeyHelpers(t.Key)
			if err != nil {
				return err
			}
			zeroVal, err := emitStaticZeroValue(program, t.Value)
			if err != nil {
				return err
			}
			seenMaps[mName] = true
			mf := mapFamily{
				typ:      t,
				name:     mName,
				keyName:  kName,
				keyCType: kCType,
				valName:  vName,
				valCType: vCType,
				eqFn:     eqFn,
				hashFn:   hashFn,
				zeroVal:  zeroVal,
			}
			maps = append(maps, mf)
			mapByName[mName] = mf
			return nil
		case *ast.TupleType:
			for _, elem := range t.Types {
				if err := visitType(elem); err != nil {
					return err
				}
			}
			return nil
		default:
			return nil
		}
	}

	var structNames []string
	for name := range program.Structs {
		structNames = append(structNames, name)
	}
	sort.Strings(structNames)
	for _, name := range structNames {
		if err := visitStruct(name); err != nil {
			return err
		}
	}
	for _, typ := range program.UsedTypes {
		if err := visitType(typ); err != nil {
			return err
		}
	}
	for _, fn := range program.Functions {
		if err := visitType(fn.ReturnType); err != nil {
			return err
		}
		for _, p := range fn.Params {
			if err := visitType(p.Type); err != nil {
				return err
			}
		}
	}

	if len(program.Enums) > 0 {
		enumNames := make([]string, 0, len(program.Enums))
		for name := range program.Enums {
			enumNames = append(enumNames, name)
		}
		sort.Strings(enumNames)
		for _, name := range enumNames {
			sig := program.Enums[name]
			fnName := mangleEnumNameHelper(sig.Name)
			fmt.Fprintf(out, "static RT_UNUSED rt_string %s(int64_t value) {\n", fnName)
			fmt.Fprintln(out, "    switch (value) {")
			for i, variant := range sig.Variants {
				fmt.Fprintf(out, "    case %d: return RT_LIT(rt_string, (const uint8_t*)%s, %d);\n", i, cStringLiteral(variant), len(variant))
			}
			fmt.Fprintln(out, "    default: return RT_LIT(rt_string, (const uint8_t*)\"\", 0);")
			fmt.Fprintln(out, "    }")
			fmt.Fprintln(out, "}")
		}
		fmt.Fprintln(out)
	}

	if len(structOrder) == 0 && len(pointers) == 0 && len(collections) == 0 && len(maps) == 0 {
		return nil
	}

	// Pass 1: Forward declarations for structs, custom lists, and maps.
	for _, sig := range structOrder {
		cType := mangleStruct(sig.Name)
		fmt.Fprintf(out, "typedef struct %s %s;\n", cType, cType)
	}
	for _, col := range collections {
		fmt.Fprintf(out, "typedef struct rt_list_%s rt_list_%s;\n", col.name, col.name)
	}
	for _, m := range maps {
		fmt.Fprintf(out, "typedef struct rt_map_%s rt_map_%s;\n", m.name, m.name)
	}

	// Pass 2: Clone function prototypes and RT_CLONE_VALUE_* macros.
	for _, sig := range structOrder {
		cType := mangleStruct(sig.Name)
		rtName := fmt.Sprintf("struct_%d_%s", len(sig.Name), sig.Name)
		fmt.Fprintf(out, "static RT_UNUSED %s %s_clone(rt_arena* arena, %s value);\n", cType, cType, cType)
		fmt.Fprintf(out, "#define RT_CLONE_VALUE_%s(ARENA, VALUE) %s_clone((ARENA), (VALUE))\n", rtName, cType)
	}
	for _, p := range pointers {
		cType, err := emitType(p)
		if err != nil {
			return err
		}
		rtName, err := elemRuntimeName(p)
		if err != nil {
			return err
		}
		fmt.Fprintf(out, "static RT_UNUSED %s rt_%s_clone(rt_arena* arena, %s value);\n", cType, rtName, cType)
		fmt.Fprintf(out, "#define RT_CLONE_VALUE_%s(ARENA, VALUE) rt_%s_clone((ARENA), (VALUE))\n", rtName, rtName)
	}
	for _, m := range maps {
		cType := "rt_map_" + m.name + "*"
		fmt.Fprintf(out, "static RT_UNUSED %s rt_map_%s_clone(rt_arena* arena, %s value);\n", cType, m.name, cType)
		fmt.Fprintf(out, "#define RT_CLONE_VALUE_map_%s(ARENA, VALUE) rt_map_%s_clone((ARENA), (VALUE))\n", m.name, m.name)
	}
	for _, col := range collections {
		if strings.HasPrefix(col.name, "struct_") || strings.HasPrefix(col.name, "ptr_") || strings.HasPrefix(col.name, "map_") || col.name == "error" {
			continue
		}
		fmt.Fprintf(out, "#define RT_CLONE_VALUE_%s(ARENA, VALUE) %s((ARENA), (VALUE))\n", col.name, col.cloneFn)
	}

	// Pass 3: Struct definitions, RT_DEFINE_COLLECTIONS, and RT_DEFINE_MAP in topological order.
	emittedStructs := map[string]bool{}
	emittedCols := map[string]bool{}
	emittedMaps := map[string]bool{}

	var emitStructDef func(name string) error
	var emitColDef func(name string) error
	var emitMapDef func(name string) error
	var ensureValueTypeComplete func(typ ast.Type) error

	ensureValueTypeComplete = func(typ ast.Type) error {
		switch t := typ.(type) {
		case *ast.StructType:
			return emitStructDef(t.TargetName())
		case *ast.ArrayType:
			elemName, err := elemRuntimeName(t.Elem)
			if err != nil {
				return err
			}
			return emitColDef(elemName)
		case *ast.SliceType:
			elemName, err := elemRuntimeName(t.Elem)
			if err != nil {
				return err
			}
			return emitColDef(elemName)
		case *ast.ListType:
			elemName, err := elemRuntimeName(t.Elem)
			if err != nil {
				return err
			}
			return emitColDef(elemName)
		case *ast.MapType:
			mName, err := mapRuntimeName(t)
			if err != nil {
				return err
			}
			return emitMapDef(mName)
		default:
			return nil
		}
	}

	emitStructDef = func(name string) error {
		if emittedStructs[name] {
			return nil
		}
		sig, ok := program.Structs[name]
		if !ok {
			return nil
		}
		emittedStructs[name] = true
		for _, f := range sig.Fields {
			switch ft := f.Type.(type) {
			case *ast.StructType:
				if err := emitStructDef(ft.TargetName()); err != nil {
					return err
				}
			case *ast.ArrayType:
				elemName, err := elemRuntimeName(ft.Elem)
				if err != nil {
					return err
				}
				if err := emitColDef(elemName); err != nil {
					return err
				}
			case *ast.SliceType:
				elemName, err := elemRuntimeName(ft.Elem)
				if err != nil {
					return err
				}
				if err := emitColDef(elemName); err != nil {
					return err
				}
			}
		}
		cType := mangleStruct(sig.Name)
		fmt.Fprintf(out, "struct %s {\n", cType)
		if len(sig.Fields) == 0 {
			fmt.Fprintln(out, "    uint8_t _empty;")
		} else {
			for _, f := range sig.Fields {
				fCType, err := emitType(f.Type)
				if err != nil {
					return err
				}
				fmt.Fprintf(out, "    %s %s;\n", fCType, mangleIdent(f.Name))
			}
		}
		fmt.Fprintln(out, "};")
		return nil
	}

	emitColDef = func(name string) error {
		if emittedCols[name] {
			return nil
		}
		col, ok := colByName[name]
		if !ok {
			return nil
		}
		emittedCols[name] = true
		for _, sig := range structOrder {
			rtName := fmt.Sprintf("struct_%d_%s", len(sig.Name), sig.Name)
			if rtName == name {
				if err := emitStructDef(sig.Name); err != nil {
					return err
				}
			}
		}
		fmt.Fprintf(out, "RT_DEFINE_COLLECTIONS(%s, %s)\n", col.name, col.cType)
		return nil
	}

	emitMapDef = func(name string) error {
		if emittedMaps[name] {
			return nil
		}
		m, ok := mapByName[name]
		if !ok {
			return nil
		}
		emittedMaps[name] = true
		if err := ensureValueTypeComplete(m.typ.Key); err != nil {
			return err
		}
		if err := ensureValueTypeComplete(m.typ.Value); err != nil {
			return err
		}
		fmt.Fprintf(out, "RT_DEFINE_MAP(%s, %s, %s, %s, %s, %s, %s, %s)\n",
			m.name, m.keyName, m.keyCType, m.valName, m.valCType, m.eqFn, m.hashFn, m.zeroVal)
		return nil
	}

	for _, sig := range structOrder {
		if err := emitStructDef(sig.Name); err != nil {
			return err
		}
	}
	for _, col := range collections {
		if err := emitColDef(col.name); err != nil {
			return err
		}
	}
	for _, m := range maps {
		if err := emitMapDef(m.name); err != nil {
			return err
		}
	}

	// Pass 4: RT_DEFINE_MAP_LISTS for all maps.
	for _, m := range maps {
		fmt.Fprintf(out, "RT_DEFINE_MAP_LISTS(%s, %s, %s, %s, %s)\n",
			m.name, m.keyName, m.keyCType, m.valName, m.valCType)
	}

	// Pass 5: Clone function bodies for structs and pointers.
	for _, sig := range structOrder {
		cType := mangleStruct(sig.Name)
		fmt.Fprintf(out, "static RT_UNUSED %s %s_clone(rt_arena* arena, %s value) {\n", cType, cType, cType)
		fmt.Fprintln(out, "    (void)arena;")
		fmt.Fprintln(out, "    (void)value;")
		if len(sig.Fields) == 0 {
			fmt.Fprintf(out, "    return RT_LIT(%s, 0);\n", cType)
		} else {
			fmt.Fprintln(out, "    rt_clone_guard _cg;")
			fmt.Fprintln(out, "    rt_clone_enter(&_cg, arena);")
			clonedFields := make([]string, 0, len(sig.Fields))
			for _, f := range sig.Fields {
				cf, err := emitCloneValueExpr(f.Type, "arena", "value."+mangleIdent(f.Name))
				if err != nil {
					return err
				}
				clonedFields = append(clonedFields, cf)
			}
			fmt.Fprintf(out, "    %s _cloned = RT_LIT(%s, %s);\n", cType, cType, strings.Join(clonedFields, ", "))
			fmt.Fprintln(out, "    rt_clone_leave(&_cg);")
			fmt.Fprintln(out, "    return _cloned;")
		}
		fmt.Fprintln(out, "}")
	}
	for _, p := range pointers {
		cType, err := emitType(p)
		if err != nil {
			return err
		}
		elemCType, err := emitType(p.Elem)
		if err != nil {
			return err
		}
		rtName, err := elemRuntimeName(p)
		if err != nil {
			return err
		}
		if isStringBuilderPointer(p) {
			fmt.Fprintf(out, "static RT_UNUSED %s rt_%s_clone(rt_arena* arena, %s value) {\n", cType, rtName, cType)
			fmt.Fprintln(out, "    return rt_string_builder_clone(arena, value);")
			fmt.Fprintln(out, "}")
			continue
		}
		if isRandRngPointer(p) {
			fmt.Fprintf(out, "static RT_UNUSED %s rt_%s_clone(rt_arena* arena, %s value) {\n", cType, rtName, cType)
			fmt.Fprintln(out, "    return rt_rand_rng_clone(arena, value);")
			fmt.Fprintln(out, "}")
			continue
		}
		if isOpaqueRuntimePointer(p) {
			fmt.Fprintf(out, "static RT_UNUSED %s rt_%s_clone(rt_arena* arena, %s value) {\n", cType, rtName, cType)
			fmt.Fprintln(out, "    (void)arena;")
			fmt.Fprintln(out, "    return value;")
			fmt.Fprintln(out, "}")
			continue
		}
		clonedElem, err := emitCloneValueExpr(p.Elem, "arena", "*value")
		if err != nil {
			return err
		}
		fmt.Fprintf(out, "static RT_UNUSED %s rt_%s_clone(rt_arena* arena, %s value) {\n", cType, rtName, cType)
		fmt.Fprintln(out, "    if (value == NULL) {")
		fmt.Fprintln(out, "        return NULL;")
		fmt.Fprintln(out, "    }")
		fmt.Fprintln(out, "    static const uint8_t trux_clone_tag = 0;")
		fmt.Fprintln(out, "    rt_clone_guard _cg;")
		fmt.Fprintln(out, "    rt_clone_enter(&_cg, arena);")
		fmt.Fprintf(out, "    %s existing = (%s)rt_clone_lookup(value, &trux_clone_tag);\n", cType, cType)
		fmt.Fprintln(out, "    if (existing != NULL) {")
		fmt.Fprintln(out, "        rt_clone_leave(&_cg);")
		fmt.Fprintln(out, "        return existing;")
		fmt.Fprintln(out, "    }")
		fmt.Fprintf(out, "    %s copy = (%s)rt_arena_alloc(arena, sizeof(%s));\n", cType, cType, elemCType)
		fmt.Fprintln(out, "    rt_clone_insert(value, &trux_clone_tag, copy);")
		fmt.Fprintf(out, "    *copy = %s;\n", clonedElem)
		fmt.Fprintln(out, "    rt_clone_leave(&_cg);")
		fmt.Fprintln(out, "    return copy;")
		fmt.Fprintln(out, "}")
	}
	fmt.Fprintln(out)
	return nil
}

func mangleStruct(name string) string {
	return fmt.Sprintf("trux_s_%d_%s", len(name), name)
}

func mangleEnumNameHelper(name string) string {
	return fmt.Sprintf("trux_enum_name_%d_%s", len(name), name)
}

func mangleFunc(name string) string {
	return fmt.Sprintf("trux_f_%d_%s", len(name), name)
}

func mangleKernel(name string) string {
	return fmt.Sprintf("trux_k_%d_%s", len(name), name)
}

func mangleIdent(name string) string {
	return fmt.Sprintf("trux_v_%d_%s", len(name), name)
}

func tupleTypeName(typ *ast.TupleType) (string, error) {
	parts := make([]string, len(typ.Types))
	for i, elem := range typ.Types {
		name, err := elemRuntimeName(elem)
		if err != nil {
			return "", err
		}
		parts[i] = name
	}
	return "trux_tuple_" + strings.Join(parts, "_"), nil
}

func collectTupleTypes(program *ir.Program) ([]*ast.TupleType, error) {
	seen := map[string]bool{}
	var tuples []*ast.TupleType
	note := func(typ ast.Type) error {
		if typ == nil {
			return nil
		}
		if tuple, ok := typ.(*ast.TupleType); ok {
			name, err := tupleTypeName(tuple)
			if err != nil {
				return err
			}
			if !seen[name] {
				seen[name] = true
				tuples = append(tuples, tuple)
			}
		}
		return nil
	}
	for _, typ := range program.UsedTypes {
		if err := note(typ); err != nil {
			return nil, err
		}
	}
	for _, fn := range program.Functions {
		if err := note(fn.ReturnType); err != nil {
			return nil, err
		}
		for _, p := range fn.Params {
			if err := note(p.Type); err != nil {
				return nil, err
			}
		}
	}
	return tuples, nil
}
