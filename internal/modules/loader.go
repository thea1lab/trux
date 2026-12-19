package modules

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/claudioscheer/trux/internal/ast"
	"github.com/claudioscheer/trux/internal/lexer"
	"github.com/claudioscheer/trux/internal/parser"
	"github.com/claudioscheer/trux/internal/stdlib"
	"github.com/claudioscheer/trux/internal/token"
)

const internalPrefix = "__trux_"

type Result struct {
	EntryPath string
	Program   *ast.Program
	Sources   map[string]string
}

type Error struct {
	File   string
	Source string
	Pos    token.Position
	Msg    string
}

func (e *Error) Error() string {
	if e.Pos.Line == 0 {
		return e.Msg
	}
	return fmt.Sprintf("%s:%d:%d: %s", e.File, e.Pos.Line, e.Pos.Column, e.Msg)
}

type fileUnit struct {
	path    string
	source  string
	program *ast.Program
	index   int
	imports []importRef
}

type importRef struct {
	decl    *ast.ImportDecl
	unit    *fileUnit
	stdName string
}

type functionInfo struct {
	unit         *fileUnit
	decl         *ast.FuncDecl
	internalName string
	public       bool
}

type structInfo struct {
	unit         *fileUnit
	decl         *ast.StructDecl
	internalName string
	public       bool
}

type enumInfo struct {
	unit         *fileUnit
	decl         *ast.EnumDecl
	internalName string
	public       bool
}

type constInfo struct {
	unit         *fileUnit
	decl         *ast.ConstDecl
	internalName string
	public       bool
}

type packageKey struct {
	dir  string
	name string
}

type resolutionContext struct {
	methods        map[string][]*functionInfo
	funcs          map[*fileUnit]map[string]*functionInfo
	packageFuncs   map[packageKey]map[string]*functionInfo
	structs        map[*fileUnit]map[string]*structInfo
	packageStructs map[packageKey]map[string]*structInfo
	enums          map[*fileUnit]map[string]*enumInfo
	packageEnums   map[packageKey]map[string]*enumInfo
	consts         map[*fileUnit]map[string]*constInfo
	packageConsts  map[packageKey]map[string]*constInfo
	directImports  map[*fileUnit]map[string]importSet
	privateDecls   map[string][]*functionInfo
	publicDecls    map[string][]*functionInfo
	privateStructs map[string][]*structInfo
	publicStructs  map[string][]*structInfo
	privateEnums   map[string][]*enumInfo
	publicEnums    map[string][]*enumInfo
	privateConsts  map[string][]*constInfo
	publicConsts   map[string][]*constInfo
}

type importSet struct {
	refs []importRef
}

type loader struct {
	loaded             map[string]*fileUnit
	sources            map[string]string
	overlays           map[string]string
	order              []*fileUnit
	includeTestEntries bool
}

func Load(entryPath string) (*Result, error) {
	return load(entryPath, nil, false)
}

func LoadWithSources(entryPath string, sources map[string]string) (*Result, error) {
	return load(entryPath, normalizeSources(sources), false)
}

func LoadTest(entryPath string) (*Result, error) {
	return load(entryPath, nil, true)
}

func load(entryPath string, sources map[string]string, includeTestEntries bool) (*Result, error) {
	path, err := canonicalEntryPath(entryPath, sources)
	if err != nil {
		return nil, err
	}
	if isTestFile(path) && !includeTestEntries {
		return nil, fmt.Errorf("read %s: .test.tx files must be run with trux test", entryPath)
	}

	l := &loader{
		loaded:             map[string]*fileUnit{},
		sources:            map[string]string{},
		overlays:           sources,
		includeTestEntries: includeTestEntries,
	}
	entry, err := l.loadFile(path, token.Position{}, nil, false)
	if err != nil {
		return nil, err
	}

	if err := l.validateAndMerge(entry); err != nil {
		return nil, err
	}

	program := &ast.Program{PackageName: entry.program.PackageName}
	for _, unit := range l.order {
		program.Imports = append(program.Imports, unit.program.Imports...)
		program.Consts = append(program.Consts, unit.program.Consts...)
		program.Structs = append(program.Structs, unit.program.Structs...)
		program.Enums = append(program.Enums, unit.program.Enums...)
		program.Functions = append(program.Functions, unit.program.Functions...)
	}

	return &Result{
		EntryPath: entry.path,
		Program:   program,
		Sources:   l.sources,
	}, nil
}

func normalizeSources(sources map[string]string) map[string]string {
	if len(sources) == 0 {
		return nil
	}

	normalized := map[string]string{}
	for path, source := range sources {
		abs, err := filepath.Abs(path)
		if err == nil {
			path = abs
		}
		path = filepath.Clean(path)
		if real, err := filepath.EvalSymlinks(path); err == nil {
			path = filepath.Clean(real)
		}
		normalized[path] = source
	}
	return normalized
}

func canonicalEntryPath(path string, sources map[string]string) (string, error) {
	abs, err := filepath.Abs(path)
	if err != nil {
		return "", fmt.Errorf("resolve %s: %w", path, err)
	}
	abs = filepath.Clean(abs)

	if _, ok := sources[abs]; ok {
		return abs, nil
	}

	info, err := os.Stat(abs)
	if err != nil {
		return "", fmt.Errorf("read %s: %w", path, err)
	}
	if info.IsDir() {
		return "", fmt.Errorf("read %s: is a directory", path)
	}

	real, err := filepath.EvalSymlinks(abs)
	if err != nil {
		return "", fmt.Errorf("resolve %s: %w", path, err)
	}

	if _, ok := sources[filepath.Clean(real)]; ok {
		return filepath.Clean(real), nil
	}

	return filepath.Clean(real), nil
}

func (l *loader) loadFile(path string, importPos token.Position, stack []string, includeSiblings bool) (*fileUnit, error) {
	if cycleStart := indexPath(stack, path); cycleStart >= 0 {
		return nil, l.errorAt(importPos, "import cycle detected: %s", strings.Join(append(stack[cycleStart:], path), " -> "))
	}
	if isTestFile(path) && !l.includeTestEntries {
		return nil, l.errorAt(importPos, ".test.tx files must be run with trux test")
	}
	if unit, ok := l.loaded[path]; ok {
		return unit, nil
	}

	source, err := l.readSource(path)
	if err != nil {
		return nil, err
	}
	l.sources[path] = source

	program, err := parser.ParseFile(path, source)
	if err != nil {
		if parseErr, ok := err.(*parser.ParseError); ok {
			return nil, l.errorWithSource(path, source, parseErr.Pos, parseErr.Msg)
		}
		return nil, err
	}

	unit := &fileUnit{
		path:    path,
		source:  source,
		program: program,
		index:   len(l.order),
	}
	l.loaded[path] = unit
	l.order = append(l.order, unit)

	stack = append(stack, path)
	for _, importDecl := range program.Imports {
		if stdlib.IsPackage(importDecl.Path) {
			unit.imports = append(unit.imports, importRef{decl: importDecl, stdName: importDecl.Path})
			continue
		}

		importPath, err := l.resolveImport(unit, importDecl)
		if err != nil {
			return nil, err
		}
		imported, err := l.loadFile(importPath, importDecl.Pos, stack, true)
		if err != nil {
			return nil, err
		}
		unit.imports = append(unit.imports, importRef{decl: importDecl, unit: imported})
	}

	if includeSiblings {
		if err := l.loadSamePackageSiblings(unit, stack); err != nil {
			return nil, err
		}
	}

	return unit, nil
}

func (l *loader) readSource(path string) (string, error) {
	if source, ok := l.overlays[path]; ok {
		return source, nil
	}

	sourceBytes, err := os.ReadFile(path)
	if err != nil {
		return "", fmt.Errorf("read %s: %w", path, err)
	}
	return string(sourceBytes), nil
}

func (l *loader) loadSamePackageSiblings(unit *fileUnit, stack []string) error {
	for _, path := range l.samePackageSiblingPaths(unit) {
		if _, err := l.loadFile(path, token.Position{}, stack, true); err != nil {
			return err
		}
	}
	return nil
}

func (l *loader) samePackageSiblingPaths(unit *fileUnit) []string {
	dir := filepath.Dir(unit.path)
	candidates := map[string]struct{}{}

	entries, err := os.ReadDir(dir)
	if err == nil {
		for _, entry := range entries {
			if entry.IsDir() || filepath.Ext(entry.Name()) != ".tx" {
				continue
			}
			if isTestFile(entry.Name()) {
				continue
			}
			path := filepath.Clean(filepath.Join(dir, entry.Name()))
			if real, err := filepath.EvalSymlinks(path); err == nil {
				path = filepath.Clean(real)
			}
			candidates[path] = struct{}{}
		}
	}

	for path := range l.overlays {
		if filepath.Dir(path) == dir && filepath.Ext(path) == ".tx" && !isTestFile(path) {
			candidates[path] = struct{}{}
		}
	}

	delete(candidates, unit.path)

	paths := make([]string, 0, len(candidates))
	for path := range candidates {
		if _, loaded := l.loaded[path]; loaded {
			continue
		}
		source, err := l.readSource(path)
		if err != nil {
			continue
		}
		if packageNameFromSource(path, source) != unit.program.PackageName {
			continue
		}
		paths = append(paths, path)
	}
	sort.Strings(paths)
	return paths
}

func packageNameFromSource(path string, source string) string {
	tokens := lexer.LexFile(path, source)
	if len(tokens) < 2 || tokens[0].Type != token.Package || tokens[1].Type != token.Ident {
		return ""
	}
	return tokens[1].Lexeme
}

func (l *loader) resolveImport(unit *fileUnit, importDecl *ast.ImportDecl) (string, error) {
	if filepath.IsAbs(importDecl.Path) {
		return "", l.errorInUnit(unit, importDecl.Pos, "import path %q must be relative", importDecl.Path)
	}
	if filepath.Ext(importDecl.Path) != ".tx" {
		if isBareImport(importDecl.Path) {
			return "", l.errorInUnit(unit, importDecl.Pos, "unknown standard package %q", importDecl.Path)
		}
		return "", l.errorInUnit(unit, importDecl.Pos, "import path %q must end in .tx", importDecl.Path)
	}

	candidate := filepath.Clean(filepath.Join(filepath.Dir(unit.path), importDecl.Path))
	if _, ok := l.overlays[candidate]; ok {
		return candidate, nil
	}

	info, err := os.Stat(candidate)
	if err != nil {
		if os.IsNotExist(err) {
			return "", l.errorInUnit(unit, importDecl.Pos, "cannot find module %q resolved to %s", importDecl.Path, candidate)
		}
		return "", l.errorInUnit(unit, importDecl.Pos, "cannot read module %q resolved to %s: %v", importDecl.Path, candidate, err)
	}
	if info.IsDir() {
		return "", l.errorInUnit(unit, importDecl.Pos, "module import %q resolved to directory %s; expected .tx file", importDecl.Path, candidate)
	}

	real, err := filepath.EvalSymlinks(candidate)
	if err != nil {
		return "", l.errorInUnit(unit, importDecl.Pos, "cannot resolve module %q resolved to %s: %v", importDecl.Path, candidate, err)
	}

	return filepath.Clean(real), nil
}

func (l *loader) validateAndMerge(entry *fileUnit) error {
	needsHygiene := len(l.order) > 1
	ctx := resolutionContext{
		methods:        map[string][]*functionInfo{},
		funcs:          map[*fileUnit]map[string]*functionInfo{},
		packageFuncs:   map[packageKey]map[string]*functionInfo{},
		structs:        map[*fileUnit]map[string]*structInfo{},
		packageStructs: map[packageKey]map[string]*structInfo{},
		enums:          map[*fileUnit]map[string]*enumInfo{},
		packageEnums:   map[packageKey]map[string]*enumInfo{},
		consts:         map[*fileUnit]map[string]*constInfo{},
		packageConsts:  map[packageKey]map[string]*constInfo{},
		directImports:  map[*fileUnit]map[string]importSet{},
		privateDecls:   map[string][]*functionInfo{},
		publicDecls:    map[string][]*functionInfo{},
		privateStructs: map[string][]*structInfo{},
		publicStructs:  map[string][]*structInfo{},
		privateEnums:   map[string][]*enumInfo{},
		publicEnums:    map[string][]*enumInfo{},
		privateConsts:  map[string][]*constInfo{},
		publicConsts:   map[string][]*constInfo{},
	}

	for _, unit := range l.order {
		seenInFile := map[string]*ast.FuncDecl{}
		seenStructsInFile := map[string]*ast.StructDecl{}
		seenEnumsInFile := map[string]*ast.EnumDecl{}
		seenConstsInFile := map[string]*ast.ConstDecl{}
		ctx.funcs[unit] = map[string]*functionInfo{}
		ctx.structs[unit] = map[string]*structInfo{}
		ctx.enums[unit] = map[string]*enumInfo{}
		ctx.consts[unit] = map[string]*constInfo{}
		key := unit.packageKey()
		if ctx.packageFuncs[key] == nil {
			ctx.packageFuncs[key] = map[string]*functionInfo{}
		}
		if ctx.packageStructs[key] == nil {
			ctx.packageStructs[key] = map[string]*structInfo{}
		}
		if ctx.packageEnums[key] == nil {
			ctx.packageEnums[key] = map[string]*enumInfo{}
		}
		if ctx.packageConsts[key] == nil {
			ctx.packageConsts[key] = map[string]*constInfo{}
		}

		for _, cDecl := range unit.program.Consts {
			if strings.HasPrefix(cDecl.Name, internalPrefix) {
				return l.errorInUnit(unit, cDecl.Pos, "constant name %q uses reserved compiler prefix %q", cDecl.Name, internalPrefix)
			}
			if previous := seenConstsInFile[cDecl.Name]; previous != nil {
				return l.errorInUnit(unit, cDecl.Pos, "duplicate constant %q in %s", cDecl.Name, unit.path)
			}
			seenConstsInFile[cDecl.Name] = cDecl

			internalName := cDecl.Name
			if needsHygiene {
				internalName = fmt.Sprintf("%smod_%d_%s", internalPrefix, unit.index, cDecl.Name)
			}
			info := &constInfo{
				unit:         unit,
				decl:         cDecl,
				internalName: internalName,
				public:       cDecl.Public,
			}
			ctx.consts[unit][cDecl.Name] = info
			if previous := ctx.packageConsts[key][cDecl.Name]; previous != nil {
				return l.errorInUnit(unit, cDecl.Pos, "package %q defines constant %q in both %s and %s", key.name, cDecl.Name, previous.decl.Pos.File, info.decl.Pos.File)
			}
			ctx.packageConsts[key][cDecl.Name] = info
			if cDecl.Public {
				ctx.publicConsts[cDecl.Name] = append(ctx.publicConsts[cDecl.Name], info)
			} else {
				ctx.privateConsts[cDecl.Name] = append(ctx.privateConsts[cDecl.Name], info)
			}
		}

		for _, st := range unit.program.Structs {
			if strings.HasPrefix(st.Name, internalPrefix) {
				return l.errorInUnit(unit, st.Pos, "struct name %q uses reserved compiler prefix %q", st.Name, internalPrefix)
			}
			if previous := seenStructsInFile[st.Name]; previous != nil {
				return l.errorInUnit(unit, st.Pos, "duplicate struct %q in %s", st.Name, unit.path)
			}
			seenStructsInFile[st.Name] = st

			internalName := st.Name
			if needsHygiene {
				internalName = fmt.Sprintf("%smod_%d_%s", internalPrefix, unit.index, st.Name)
			}
			info := &structInfo{
				unit:         unit,
				decl:         st,
				internalName: internalName,
				public:       st.Public,
			}
			ctx.structs[unit][st.Name] = info
			if previous := ctx.packageStructs[key][st.Name]; previous != nil {
				return l.errorInUnit(unit, st.Pos, "package %q defines struct %q in both %s and %s", key.name, st.Name, previous.decl.Pos.File, info.decl.Pos.File)
			}
			ctx.packageStructs[key][st.Name] = info
			if st.Public {
				ctx.publicStructs[st.Name] = append(ctx.publicStructs[st.Name], info)
			} else {
				ctx.privateStructs[st.Name] = append(ctx.privateStructs[st.Name], info)
			}
		}

		for _, en := range unit.program.Enums {
			if strings.HasPrefix(en.Name, internalPrefix) {
				return l.errorInUnit(unit, en.Pos, "enum name %q uses reserved compiler prefix %q", en.Name, internalPrefix)
			}
			if previous := seenEnumsInFile[en.Name]; previous != nil {
				return l.errorInUnit(unit, en.Pos, "duplicate enum %q in %s", en.Name, unit.path)
			}
			if previous := seenStructsInFile[en.Name]; previous != nil {
				return l.errorInUnit(unit, en.Pos, "type %q declared as both struct and enum in %s", en.Name, unit.path)
			}
			seenEnumsInFile[en.Name] = en

			internalName := en.Name
			if needsHygiene {
				internalName = fmt.Sprintf("%smod_%d_%s", internalPrefix, unit.index, en.Name)
			}
			info := &enumInfo{
				unit:         unit,
				decl:         en,
				internalName: internalName,
				public:       en.Public,
			}
			ctx.enums[unit][en.Name] = info
			if previous := ctx.packageEnums[key][en.Name]; previous != nil {
				return l.errorInUnit(unit, en.Pos, "package %q defines enum %q in both %s and %s", key.name, en.Name, previous.decl.Pos.File, info.decl.Pos.File)
			}
			if previous := ctx.packageStructs[key][en.Name]; previous != nil {
				return l.errorInUnit(unit, en.Pos, "package %q defines type %q as both struct and enum", key.name, en.Name)
			}
			ctx.packageEnums[key][en.Name] = info
			if en.Public {
				ctx.publicEnums[en.Name] = append(ctx.publicEnums[en.Name], info)
			} else {
				ctx.privateEnums[en.Name] = append(ctx.privateEnums[en.Name], info)
			}
		}

		for _, fn := range unit.program.Functions {
			if fn.Method == "" && strings.HasPrefix(fn.Name, internalPrefix) {
				return l.errorInUnit(unit, fn.Pos, "function name %q uses reserved compiler prefix %q", fn.Name, internalPrefix)
			}
			if previous := seenInFile[fn.Name]; previous != nil {
				return l.errorInUnit(unit, fn.Pos, "duplicate function %q in %s", fn.Name, unit.path)
			}
			seenInFile[fn.Name] = fn

			if fn.Name == "main" {
				if unit.path != entry.path {
					return l.errorInUnit(unit, fn.Pos, "imported module %s must not define main", unit.path)
				}
				if fn.Public {
					return l.errorInUnit(unit, fn.Pos, "main cannot be public")
				}
			}

			internalName := fn.Name
			if needsHygiene && fn.Name != "main" {
				internalName = fmt.Sprintf("%smod_%d_%s", internalPrefix, unit.index, fn.Name)
			}
			info := &functionInfo{
				unit:         unit,
				decl:         fn,
				internalName: internalName,
				public:       fn.Public,
			}
			if fn.Method != "" {
				ctx.methods[fn.Method] = append(ctx.methods[fn.Method], info)
			}
			ctx.funcs[unit][fn.Name] = info
			if previous := ctx.packageFuncs[key][fn.Name]; previous != nil {
				return l.errorInUnit(unit, fn.Pos, "package %q defines function %q in both %s and %s", key.name, fn.Name, previous.decl.Pos.File, info.decl.Pos.File)
			}
			ctx.packageFuncs[key][fn.Name] = info

			if fn.Name == "main" {
				continue
			}
			if fn.Public {
				ctx.publicDecls[fn.Name] = append(ctx.publicDecls[fn.Name], info)
				continue
			}

			ctx.privateDecls[fn.Name] = append(ctx.privateDecls[fn.Name], info)
		}
	}

	for _, unit := range l.order {
		direct := map[string]importSet{}
		for _, ref := range unit.imports {
			packageName := ref.packageName()
			set := direct[packageName]
			if len(set.refs) > 0 {
				if set.hasTarget(ref) {
					continue
				}
				if set.isStdlib() || ref.isStdlib() {
					return l.errorInUnit(unit, ref.decl.Pos, "package %q imported from both %s and %s", packageName, set.describe(), ref.describe())
				}
			}
			set.refs = append(set.refs, ref)
			direct[packageName] = set
		}
		for packageName, set := range direct {
			if err := l.validateDirectImportSet(unit, packageName, set, ctx); err != nil {
				return err
			}
		}
		ctx.directImports[unit] = direct
	}

	for _, unit := range l.order {
		for _, cDecl := range unit.program.Consts {
			if cDecl.Type != nil {
				if err := l.rewriteType(unit, cDecl.Pos, cDecl.Type, ctx); err != nil {
					return err
				}
			}
			if err := l.rewriteExprCalls(unit, cDecl.Value, ctx); err != nil {
				return err
			}
			if info := ctx.consts[unit][cDecl.Name]; info != nil && info.internalName != cDecl.Name {
				cDecl.InternalName = info.internalName
			}
		}
		for _, st := range unit.program.Structs {
			for i := range st.Fields {
				if err := l.rewriteType(unit, st.Fields[i].Pos, st.Fields[i].Type, ctx); err != nil {
					return err
				}
			}
			if info := ctx.structs[unit][st.Name]; info != nil && info.internalName != st.Name {
				st.InternalName = info.internalName
			}
		}
		for _, en := range unit.program.Enums {
			if info := ctx.enums[unit][en.Name]; info != nil && info.internalName != en.Name {
				en.InternalName = info.internalName
			}
		}
		for _, fn := range unit.program.Functions {
			if fn.Method != "" {
				typ := fn.Params[0].Type
				if ptr, ok := typ.(*ast.PointerType); ok {
					typ = ptr.Elem
				}
				st := typ.(*ast.StructType)
				if ctx.packageStructs[unit.packageKey()][st.Name] == nil {
					return l.errorInUnit(unit, fn.Pos, "method %q requires a struct in this package", fn.Method)
				}
			}
			for i := range fn.Contracts {
				if err := l.rewriteContractExpr(unit, fn.Contracts[i].Condition, ctx); err != nil {
					return err
				}
			}
			for i := range fn.Params {
				if err := l.rewriteType(unit, fn.Params[i].Pos, fn.Params[i].Type, ctx); err != nil {
					return err
				}
			}
			if fn.ReturnType != nil {
				if err := l.rewriteType(unit, fn.Pos, fn.ReturnType, ctx); err != nil {
					return err
				}
			}
			if err := l.rewriteCalls(unit, fn.Body.Statements, ctx); err != nil {
				return err
			}
			if info := ctx.funcs[unit][fn.Name]; info != nil && info.internalName != fn.Name {
				fn.Name = info.internalName
			}
		}
	}

	return nil
}

func (l *loader) validateDirectImportSet(unit *fileUnit, packageName string, set importSet, ctx resolutionContext) error {
	if set.isStdlib() {
		return nil
	}

	seen := map[string]*functionInfo{}
	seenStructs := map[string]*structInfo{}
	seenEnums := map[string]*enumInfo{}
	seenConsts := map[string]*constInfo{}
	seenPackages := map[packageKey]struct{}{}
	for _, ref := range set.refs {
		key := ref.unit.packageKey()
		if _, seenPackage := seenPackages[key]; seenPackage {
			continue
		}
		seenPackages[key] = struct{}{}
		for name, info := range ctx.packageFuncs[key] {
			if !info.public {
				continue
			}
			if previous := seen[name]; previous != nil {
				return l.errorInUnit(unit, ref.decl.Pos, "package %q exports function %q from both %s and %s", packageName, name, previous.decl.Pos.File, info.decl.Pos.File)
			}
			seen[name] = info
		}
		for name, info := range ctx.packageStructs[key] {
			if !info.public {
				continue
			}
			if previous := seenStructs[name]; previous != nil {
				return l.errorInUnit(unit, ref.decl.Pos, "package %q exports struct %q from both %s and %s", packageName, name, previous.decl.Pos.File, info.decl.Pos.File)
			}
			seenStructs[name] = info
		}
		for name, info := range ctx.packageEnums[key] {
			if !info.public {
				continue
			}
			if previous := seenEnums[name]; previous != nil {
				return l.errorInUnit(unit, ref.decl.Pos, "package %q exports enum %q from both %s and %s", packageName, name, previous.decl.Pos.File, info.decl.Pos.File)
			}
			seenEnums[name] = info
		}
		for name, info := range ctx.packageConsts[key] {
			if !info.public {
				continue
			}
			if previous := seenConsts[name]; previous != nil {
				return l.errorInUnit(unit, ref.decl.Pos, "package %q exports constant %q from both %s and %s", packageName, name, previous.decl.Pos.File, info.decl.Pos.File)
			}
			seenConsts[name] = info
		}
	}

	return nil
}

func (l *loader) rewriteType(unit *fileUnit, pos token.Position, typ ast.Type, ctx resolutionContext) error {
	switch typ := typ.(type) {
	case nil, ast.ScalarType, ast.TypeParam, *ast.FunctionType:
		return nil
	case *ast.ArrayType:
		return l.rewriteType(unit, pos, typ.Elem, ctx)
	case *ast.SliceType:
		return l.rewriteType(unit, pos, typ.Elem, ctx)
	case *ast.ListType:
		return l.rewriteType(unit, pos, typ.Elem, ctx)
	case *ast.GPUBufferType:
		return l.rewriteType(unit, pos, typ.Elem, ctx)
	case *ast.PointerType:
		return l.rewriteType(unit, pos, typ.Elem, ctx)
	case *ast.MapType:
		if err := l.rewriteType(unit, pos, typ.Key, ctx); err != nil {
			return err
		}
		return l.rewriteType(unit, pos, typ.Value, ctx)
	case *ast.TupleType:
		for _, elem := range typ.Types {
			if err := l.rewriteType(unit, pos, elem, ctx); err != nil {
				return err
			}
		}
		return nil
	case *ast.StructType:
		if typ.Package != "" {
			set, ok := ctx.directImports[unit][typ.Package]
			if !ok {
				return l.errorInUnit(unit, pos, "package %q is not imported by %s", typ.Package, unit.path)
			}
			if set.isStdlib() {
				if typ.Package == "sqlite" && (typ.Name == "DB" || typ.Name == "Stmt") {
					typ.ResolvedName = "trux_sqlite_" + strings.ToLower(typ.Name)
					return nil
				}
				if typ.Package == "json" && (typ.Name == "Doc" || typ.Name == "Val" || typ.Name == "MutDoc" || typ.Name == "MutVal") {
					switch typ.Name {
					case "Doc":
						typ.ResolvedName = "trux_json_doc"
					case "Val":
						typ.ResolvedName = "trux_json_val"
					case "MutDoc":
						typ.ResolvedName = "trux_json_mut_doc"
					case "MutVal":
						typ.ResolvedName = "trux_json_mut_val"
					}
					return nil
				}
				if typ.Package == "jwt" && typ.Name == "Claims" {
					typ.ResolvedName = "trux_jwt_claims"
					return nil
				}
				if typ.Package == "strings" && typ.Name == "Builder" {
					typ.ResolvedName = "trux_string_builder"
					return nil
				}
				if typ.Package == "rand" && typ.Name == "Rng" {
					typ.ResolvedName = "trux_rand_rng"
					return nil
				}
				if typ.Package == "net" {
					switch typ.Name {
					case "Conn":
						typ.ResolvedName = "trux_net_conn"
						return nil
					case "Listener":
						typ.ResolvedName = "trux_net_listener"
						return nil
					case "UdpConn":
						typ.ResolvedName = "trux_net_udp"
						return nil
					case "Response":
						typ.ResolvedName = "trux_net_response"
						return nil
					}
				}
				return l.errorInUnit(unit, pos, "package %q has no struct %q", typ.Package, typ.Name)
			}
			var private *structInfo
			var privateEnum *enumInfo
			seenPackages := map[packageKey]struct{}{}
			for _, ref := range set.refs {
				key := ref.unit.packageKey()
				if _, seenPackage := seenPackages[key]; seenPackage {
					continue
				}
				seenPackages[key] = struct{}{}
				if info := ctx.packageStructs[key][typ.Name]; info != nil {
					if !info.public {
						if private == nil {
							private = info
						}
						continue
					}
					typ.ResolvedName = info.internalName
					return nil
				}
				if info := ctx.packageEnums[key][typ.Name]; info != nil {
					if !info.public {
						if privateEnum == nil {
							privateEnum = info
						}
						continue
					}
					typ.ResolvedName = info.internalName
					return nil
				}
			}
			if private != nil {
				return l.errorInUnit(unit, pos, "cannot use private struct %q from %s; it is declared in %s", typ.String(), unit.path, private.decl.Pos.File)
			}
			if privateEnum != nil {
				return l.errorInUnit(unit, pos, "cannot use private enum %q from %s; it is declared in %s", typ.String(), unit.path, privateEnum.decl.Pos.File)
			}
			return l.errorInUnit(unit, pos, "package %q has no type %q", typ.Package, typ.Name)
		}

		if info := ctx.structs[unit][typ.Name]; info != nil {
			typ.ResolvedName = info.internalName
			return nil
		}
		if info := ctx.packageStructs[unit.packageKey()][typ.Name]; info != nil {
			typ.ResolvedName = info.internalName
			return nil
		}
		if info := ctx.enums[unit][typ.Name]; info != nil {
			typ.ResolvedName = info.internalName
			return nil
		}
		if info := ctx.packageEnums[unit.packageKey()][typ.Name]; info != nil {
			typ.ResolvedName = info.internalName
			return nil
		}
		if packageName, ok := l.directExportingStructPackage(unit, typ.Name, ctx); ok {
			return l.errorInUnit(unit, pos, "imported type %q must be referenced as %q", typ.Name, packageName+"."+typ.Name)
		}
		if private := ctx.privateStructs[typ.Name]; len(private) > 0 {
			return l.errorInUnit(unit, pos, "cannot use private struct %q from %s; it is declared in %s", typ.Name, unit.path, private[0].decl.Pos.File)
		}
		if private := ctx.privateEnums[typ.Name]; len(private) > 0 {
			return l.errorInUnit(unit, pos, "cannot use private enum %q from %s; it is declared in %s", typ.Name, unit.path, private[0].decl.Pos.File)
		}
		if public := ctx.publicStructs[typ.Name]; len(public) > 0 {
			packageName := public[0].unit.program.PackageName
			return l.errorInUnit(unit, pos, "cannot use imported struct %q without a direct package import; import package %q and use %s.%s", typ.Name, packageName, packageName, typ.Name)
		}
		if public := ctx.publicEnums[typ.Name]; len(public) > 0 {
			packageName := public[0].unit.program.PackageName
			return l.errorInUnit(unit, pos, "cannot use imported enum %q without a direct package import; import package %q and use %s.%s", typ.Name, packageName, packageName, typ.Name)
		}
	}
	return nil
}

func (l *loader) directExportingStructPackage(unit *fileUnit, name string, ctx resolutionContext) (string, bool) {
	packages := make([]string, 0, len(ctx.directImports[unit]))
	for packageName := range ctx.directImports[unit] {
		packages = append(packages, packageName)
	}
	sort.Strings(packages)

	for _, packageName := range packages {
		set := ctx.directImports[unit][packageName]
		if set.isStdlib() {
			if packageName == "sqlite" && (name == "DB" || name == "Stmt") {
				return "sqlite", true
			}
			if packageName == "jwt" && name == "Claims" {
				return "jwt", true
			}
			if packageName == "strings" && name == "Builder" {
				return "strings", true
			}
			continue
		}
		seenPackages := map[packageKey]struct{}{}
		for _, ref := range set.refs {
			key := ref.unit.packageKey()
			if _, seenPackage := seenPackages[key]; seenPackage {
				continue
			}
			seenPackages[key] = struct{}{}
			info := ctx.packageStructs[key][name]
			if info != nil && info.public {
				return packageName, true
			}
			if enumInf := ctx.packageEnums[key][name]; enumInf != nil && enumInf.public {
				return packageName, true
			}
		}
	}
	return "", false
}

func (l *loader) rewriteCalls(unit *fileUnit, statements []ast.Statement, ctx resolutionContext) error {
	for _, stmt := range statements {
		if err := l.rewriteStmtCalls(unit, stmt, ctx); err != nil {
			return err
		}
	}
	return nil
}

func (l *loader) rewriteStmtCalls(unit *fileUnit, stmt ast.Statement, ctx resolutionContext) error {
	switch stmt := stmt.(type) {
	case *ast.LetStmt:
		if stmt.Type != nil {
			if err := l.rewriteType(unit, stmt.Start, stmt.Type, ctx); err != nil {
				return err
			}
		}
		for i := range stmt.Bindings {
			if stmt.Bindings[i].Type != nil {
				if err := l.rewriteType(unit, stmt.Bindings[i].Pos, stmt.Bindings[i].Type, ctx); err != nil {
					return err
				}
			}
		}
		return l.rewriteExprCalls(unit, stmt.Value, ctx)
	case *ast.ConstStmt:
		if stmt.Type != nil {
			if err := l.rewriteType(unit, stmt.Start, stmt.Type, ctx); err != nil {
				return err
			}
		}
		return l.rewriteExprCalls(unit, stmt.Value, ctx)
	case *ast.ReturnStmt:
		values := stmt.Values
		if len(values) == 0 && stmt.Value != nil {
			values = []ast.Expression{stmt.Value}
		}
		for _, val := range values {
			if err := l.rewriteExprCalls(unit, val, ctx); err != nil {
				return err
			}
		}
		return nil
	case *ast.AssignStmt:
		return l.rewriteExprCalls(unit, stmt.Value, ctx)
	case *ast.IndexAssignStmt:
		if err := l.rewriteExprCalls(unit, stmt.Target, ctx); err != nil {
			return err
		}
		return l.rewriteExprCalls(unit, stmt.Value, ctx)
	case *ast.FieldAssignStmt:
		if err := l.rewriteExprCalls(unit, stmt.Target, ctx); err != nil {
			return err
		}
		return l.rewriteExprCalls(unit, stmt.Value, ctx)
	case *ast.DerefAssignStmt:
		if err := l.rewriteExprCalls(unit, stmt.Target, ctx); err != nil {
			return err
		}
		return l.rewriteExprCalls(unit, stmt.Value, ctx)
	case *ast.IfStmt:
		if err := l.rewriteExprCalls(unit, stmt.Condition, ctx); err != nil {
			return err
		}
		if err := l.rewriteCalls(unit, stmt.Then.Statements, ctx); err != nil {
			return err
		}
		if stmt.Else != nil {
			return l.rewriteCalls(unit, stmt.Else.Statements, ctx)
		}
	case *ast.SwitchStmt:
		if err := l.rewriteExprCalls(unit, stmt.Value, ctx); err != nil {
			return err
		}
		for _, sc := range stmt.Cases {
			for _, v := range sc.Values {
				if err := l.rewriteExprCalls(unit, v, ctx); err != nil {
					return err
				}
			}
			if err := l.rewriteCalls(unit, sc.Body.Statements, ctx); err != nil {
				return err
			}
		}
		return nil
	case *ast.DeferStmt:
		return l.rewriteExprCalls(unit, stmt.Call, ctx)
	case *ast.ForStmt:
		if stmt.Init != nil {
			if err := l.rewriteStmtCalls(unit, stmt.Init, ctx); err != nil {
				return err
			}
		}
		if stmt.Condition != nil {
			if err := l.rewriteExprCalls(unit, stmt.Condition, ctx); err != nil {
				return err
			}
		}
		if err := l.rewriteCalls(unit, stmt.Body.Statements, ctx); err != nil {
			return err
		}
		if stmt.Post != nil {
			return l.rewriteStmtCalls(unit, stmt.Post, ctx)
		}
	case *ast.ForRangeStmt:
		for i := range stmt.Bindings {
			if stmt.Bindings[i].Type != nil {
				if err := l.rewriteType(unit, stmt.Bindings[i].Pos, stmt.Bindings[i].Type, ctx); err != nil {
					return err
				}
			}
		}
		if err := l.rewriteExprCalls(unit, stmt.Iterable, ctx); err != nil {
			return err
		}
		return l.rewriteCalls(unit, stmt.Body.Statements, ctx)
	case *ast.ExprStmt:
		return l.rewriteExprCalls(unit, stmt.Expr, ctx)
	}

	return nil
}

func (l *loader) rewriteExprCalls(unit *fileUnit, expr ast.Expression, ctx resolutionContext) error {
	switch expr := expr.(type) {
	case *ast.ArrayLiteral:
		if err := l.rewriteType(unit, expr.Start, expr.Type, ctx); err != nil {
			return err
		}
		return l.rewriteExprList(unit, expr.Elements, ctx)
	case *ast.ListLiteral:
		if err := l.rewriteType(unit, expr.Start, expr.Type, ctx); err != nil {
			return err
		}
		return l.rewriteExprList(unit, expr.Elements, ctx)
	case *ast.MapLiteral:
		if err := l.rewriteType(unit, expr.Start, expr.Type, ctx); err != nil {
			return err
		}
		for _, entry := range expr.Entries {
			if err := l.rewriteExprCalls(unit, entry.Key, ctx); err != nil {
				return err
			}
			if err := l.rewriteExprCalls(unit, entry.Value, ctx); err != nil {
				return err
			}
		}
		return nil
	case *ast.StructLiteral:
		if err := l.rewriteType(unit, expr.Start, expr.Type, ctx); err != nil {
			return err
		}
		for _, field := range expr.Fields {
			if err := l.rewriteExprCalls(unit, field.Value, ctx); err != nil {
				return err
			}
		}
		return nil
	case *ast.MakeExpr:
		if err := l.rewriteType(unit, expr.Start, expr.Type, ctx); err != nil {
			return err
		}
		if expr.Len != nil {
			return l.rewriteExprCalls(unit, expr.Len, ctx)
		}
		return nil
	case *ast.NewExpr:
		return l.rewriteType(unit, expr.Start, expr.ElemType, ctx)
	case *ast.FieldExpr:
		if inner, ok := expr.Object.(*ast.FieldExpr); ok {
			if pkgIdent, ok := inner.Object.(*ast.IdentExpr); ok && pkgIdent.Package == "" {
				if set, imported := ctx.directImports[unit][pkgIdent.Name]; imported && !set.isStdlib() {
					var privateEnum *enumInfo
					for _, ref := range set.refs {
						info := ctx.packageEnums[ref.unit.packageKey()][inner.Field]
						if info == nil {
							continue
						}
						if !info.public {
							if privateEnum == nil {
								privateEnum = info
							}
							continue
						}
						expr.ResolvedEnum = info.internalName
						return nil
					}
					if privateEnum != nil {
						return l.errorInUnit(unit, expr.Start, "cannot use private enum %q from %s; it is declared in %s", pkgIdent.Name+"."+inner.Field, unit.path, privateEnum.decl.Pos.File)
					}
				}
			}
		}
		if ident, ok := expr.Object.(*ast.IdentExpr); ok && ident.Package == "" {
			if set, imported := ctx.directImports[unit][ident.Name]; imported && !set.isStdlib() {
				for _, ref := range set.refs {
					info := ctx.packageFuncs[ref.unit.packageKey()][expr.Field]
					if info != nil && info.public {
						expr.ResolvedIdent = info.internalName
						return nil
					}
				}
				var privateConst *constInfo
				for _, ref := range set.refs {
					info := ctx.packageConsts[ref.unit.packageKey()][expr.Field]
					if info == nil {
						continue
					}
					if !info.public {
						if privateConst == nil {
							privateConst = info
						}
						continue
					}
					expr.ResolvedConst = info.internalName
					return nil
				}
				if privateConst != nil {
					return l.errorInUnit(unit, expr.Start, "cannot use private constant %q from %s; it is declared in %s", ident.Name+"."+expr.Field, unit.path, privateConst.decl.Pos.File)
				}
				return l.errorInUnit(unit, expr.Start, "undefined or unexported member %q in package %q", expr.Field, ident.Name)
			}
			if info := ctx.enums[unit][ident.Name]; info != nil {
				expr.ResolvedEnum = info.internalName
				return nil
			}
			if info := ctx.packageEnums[unit.packageKey()][ident.Name]; info != nil {
				expr.ResolvedEnum = info.internalName
				return nil
			}
		}
		return l.rewriteExprCalls(unit, expr.Object, ctx)
	case *ast.CallExpr:
		for _, t := range expr.TypeArgs {
			if err := l.rewriteType(unit, expr.Start, t, ctx); err != nil {
				return err
			}
		}
		for _, arg := range expr.Args {
			if err := l.rewriteExprCalls(unit, arg, ctx); err != nil {
				return err
			}
		}
		if expr.Package != "" {
			return l.resolveQualifiedCall(unit, expr, ctx)
		}
		if isBuiltin(expr.Callee) {
			return nil
		}
		if info := ctx.funcs[unit][expr.Callee]; info != nil {
			expr.ResolvedCallee = info.internalName
			return nil
		}
		if info := ctx.packageFuncs[unit.packageKey()][expr.Callee]; info != nil {
			expr.ResolvedCallee = info.internalName
			return nil
		}
		if packageName, ok := l.directExportingPackage(unit, expr.Callee, ctx); ok {
			return l.errorInUnit(unit, expr.Start, "imported function %q must be called as %q", expr.Callee, packageName+"."+expr.Callee)
		}
		if private := ctx.privateDecls[expr.Callee]; len(private) > 0 {
			return l.errorInUnit(unit, expr.Start, "cannot call private function %q from %s; it is declared in %s", expr.Callee, unit.path, private[0].decl.Pos.File)
		}
		if public := ctx.publicDecls[expr.Callee]; len(public) > 0 {
			packageName := public[0].unit.program.PackageName
			return l.errorInUnit(unit, expr.Start, "cannot call imported function %q without a direct package import; import package %q and call %s.%s", expr.Callee, packageName, packageName, expr.Callee)
		}
	case *ast.ConvertExpr:
		return l.rewriteExprCalls(unit, expr.Value, ctx)
	case *ast.UnaryExpr:
		return l.rewriteExprCalls(unit, expr.Operand, ctx)
	case *ast.BinaryExpr:
		if err := l.rewriteExprCalls(unit, expr.Left, ctx); err != nil {
			return err
		}
		return l.rewriteExprCalls(unit, expr.Right, ctx)
	case *ast.IndexExpr:
		if err := l.rewriteExprCalls(unit, expr.Collection, ctx); err != nil {
			return err
		}
		return l.rewriteExprCalls(unit, expr.Index, ctx)
	case *ast.SliceExpr:
		if err := l.rewriteExprCalls(unit, expr.Collection, ctx); err != nil {
			return err
		}
		if expr.StartIndex != nil {
			if err := l.rewriteExprCalls(unit, expr.StartIndex, ctx); err != nil {
				return err
			}
		}
		if expr.EndIndex != nil {
			return l.rewriteExprCalls(unit, expr.EndIndex, ctx)
		}
	case *ast.IdentExpr:
		if expr.Package != "" {
			set, ok := ctx.directImports[unit][expr.Package]
			if !ok {
				return l.errorInUnit(unit, expr.Start, "package %q is not imported by %s", expr.Package, unit.path)
			}
			for _, ref := range set.refs {
				info := ctx.packageFuncs[ref.unit.packageKey()][expr.Name]
				if info != nil && info.public {
					expr.Package = ""
					expr.Name = info.internalName
					return nil
				}
			}
			return l.errorInUnit(unit, expr.Start, "undefined or unexported member %q in package %q", expr.Name, expr.Package)
		}
		if info := ctx.consts[unit][expr.Name]; info != nil {
			expr.ResolvedConst = info.internalName
			return nil
		}
		if info := ctx.packageConsts[unit.packageKey()][expr.Name]; info != nil {
			expr.ResolvedConst = info.internalName
			return nil
		}
		if info := ctx.funcs[unit][expr.Name]; info != nil {
			expr.Name = info.internalName
			return nil
		}
		if info := ctx.packageFuncs[unit.packageKey()][expr.Name]; info != nil {
			expr.Name = info.internalName
			return nil
		}
	}

	return nil
}

func (l *loader) rewriteExprList(unit *fileUnit, exprs []ast.Expression, ctx resolutionContext) error {
	for _, expr := range exprs {
		if err := l.rewriteExprCalls(unit, expr, ctx); err != nil {
			return err
		}
	}
	return nil
}

func (l *loader) resolveQualifiedCall(unit *fileUnit, expr *ast.CallExpr, ctx resolutionContext) error {
	set, ok := ctx.directImports[unit][expr.Package]
	if !ok && (expr.Package == "$method" || len(ctx.methods[expr.Callee]) > 0) {
		for _, method := range ctx.methods[expr.Callee] {
			visible := method.unit.packageKey() == unit.packageKey()
			if !visible && method.public {
				for _, ref := range ctx.directImports[unit][method.unit.program.PackageName].refs {
					if ref.unit != nil && ref.unit.packageKey() == method.unit.packageKey() {
						visible = true
						break
					}
				}
			}
			if visible {
				expr.MethodTargets = append(expr.MethodTargets, method.internalName)
			}
		}
		if len(expr.MethodTargets) == 0 {
			return l.errorInUnit(unit, expr.Start, "no visible method %q", expr.Callee)
		}
		if expr.Package != "$method" {
			expr.Args = append([]ast.Expression{&ast.IdentExpr{Start: expr.Start, Name: expr.Package}}, expr.Args...)
			expr.Package = "$method"
		}
		return nil
	}
	if !ok {
		return l.errorInUnit(unit, expr.Start, "package %q is not imported by %s", expr.Package, unit.path)
	}

	if set.isStdlib() {
		if _, ok := stdlib.LookupMember(expr.Package, expr.Callee); !ok {
			return l.errorInUnit(unit, expr.Start, "package %q has no function %q", expr.Package, expr.Callee)
		}
		expr.Stdlib = true
		return nil
	}

	var private *functionInfo
	seenPackages := map[packageKey]struct{}{}
	for _, ref := range set.refs {
		key := ref.unit.packageKey()
		if _, seenPackage := seenPackages[key]; seenPackage {
			continue
		}
		seenPackages[key] = struct{}{}
		info := ctx.packageFuncs[key][expr.Callee]
		if info == nil {
			continue
		}
		if !info.public {
			if private == nil {
				private = info
			}
			continue
		}
		expr.ResolvedCallee = info.internalName
		return nil
	}
	if private != nil {
		return l.errorInUnit(unit, expr.Start, "cannot call private function %q from %s; it is declared in %s", expr.SourceName(), unit.path, private.decl.Pos.File)
	}
	return l.errorInUnit(unit, expr.Start, "package %q has no function %q", expr.Package, expr.Callee)
}

func (l *loader) directExportingPackage(unit *fileUnit, name string, ctx resolutionContext) (string, bool) {
	packages := make([]string, 0, len(ctx.directImports[unit]))
	for packageName := range ctx.directImports[unit] {
		packages = append(packages, packageName)
	}
	sort.Strings(packages)

	for _, packageName := range packages {
		set := ctx.directImports[unit][packageName]
		if set.isStdlib() {
			if _, ok := stdlib.LookupMember(packageName, name); ok {
				return packageName, true
			}
			continue
		}
		seenPackages := map[packageKey]struct{}{}
		for _, ref := range set.refs {
			key := ref.unit.packageKey()
			if _, seenPackage := seenPackages[key]; seenPackage {
				continue
			}
			seenPackages[key] = struct{}{}
			info := ctx.packageFuncs[key][name]
			if info != nil && info.public {
				return packageName, true
			}
		}
	}

	return "", false
}

func isBuiltin(name string) bool {
	switch name {
	case "print", "assert", "len", "cap", "reserve", "remove", "pop", "clone", "append", "new", "delete", "keys", "values":
		return true
	default:
		return false
	}
}

func (set importSet) isStdlib() bool {
	return len(set.refs) > 0 && set.refs[0].isStdlib()
}

func (set importSet) hasTarget(other importRef) bool {
	for _, ref := range set.refs {
		if ref.sameTarget(other) {
			return true
		}
	}
	return false
}

func (set importSet) describe() string {
	descriptions := make([]string, 0, len(set.refs))
	for _, ref := range set.refs {
		descriptions = append(descriptions, ref.describe())
	}
	return strings.Join(descriptions, ", ")
}

func (ref importRef) isStdlib() bool {
	return ref.stdName != ""
}

func (ref importRef) packageName() string {
	if ref.isStdlib() {
		return ref.stdName
	}
	return ref.unit.program.PackageName
}

func (ref importRef) sameTarget(other importRef) bool {
	if ref.isStdlib() || other.isStdlib() {
		return ref.stdName == other.stdName
	}
	return ref.unit.path == other.unit.path
}

func (ref importRef) describe() string {
	if ref.isStdlib() {
		return fmt.Sprintf("standard package %q", ref.stdName)
	}
	return ref.unit.path
}

func (unit *fileUnit) packageKey() packageKey {
	return packageKey{
		dir:  filepath.Dir(unit.path),
		name: unit.program.PackageName,
	}
}

func isBareImport(path string) bool {
	return filepath.Clean(path) == path && !strings.ContainsAny(path, `/\`) && filepath.Ext(path) == ""
}

func isTestFile(path string) bool {
	return strings.HasSuffix(filepath.Base(path), ".test.tx")
}

func indexPath(paths []string, path string) int {
	for i, existing := range paths {
		if existing == path {
			return i
		}
	}
	return -1
}

func (l *loader) rewriteContractExpr(unit *fileUnit, expr ast.Expression, ctx resolutionContext) error {
	switch expr := expr.(type) {
	case nil:
		return nil
	case *ast.BinaryExpr:
		if err := l.rewriteContractExpr(unit, expr.Left, ctx); err != nil {
			return err
		}
		return l.rewriteContractExpr(unit, expr.Right, ctx)
	case *ast.UnaryExpr:
		return l.rewriteContractExpr(unit, expr.Operand, ctx)
	case *ast.IndexExpr:
		if err := l.rewriteContractExpr(unit, expr.Collection, ctx); err != nil {
			return err
		}
		return l.rewriteContractExpr(unit, expr.Index, ctx)
	case *ast.CallExpr:
		for _, arg := range expr.Args {
			if err := l.rewriteContractExpr(unit, arg, ctx); err != nil {
				return err
			}
		}
		return nil
	case *ast.FieldExpr:
		if inner, ok := expr.Object.(*ast.FieldExpr); ok {
			if pkgIdent, ok := inner.Object.(*ast.IdentExpr); ok && pkgIdent.Package == "" {
				if set, imported := ctx.directImports[unit][pkgIdent.Name]; imported && !set.isStdlib() {
					var privateEnum *enumInfo
					for _, ref := range set.refs {
						info := ctx.packageEnums[ref.unit.packageKey()][inner.Field]
						if info == nil {
							continue
						}
						if !info.public {
							if privateEnum == nil {
								privateEnum = info
							}
							continue
						}
						expr.ResolvedEnum = info.internalName
						return nil
					}
					if privateEnum != nil {
						return l.errorInUnit(unit, expr.Start, "cannot use private enum %q from %s; it is declared in %s", pkgIdent.Name+"."+inner.Field, unit.path, privateEnum.decl.Pos.File)
					}
				}
			}
		}
		if ident, ok := expr.Object.(*ast.IdentExpr); ok && ident.Package == "" {
			if set, imported := ctx.directImports[unit][ident.Name]; imported && !set.isStdlib() {
				for _, ref := range set.refs {
					if info := ctx.packageConsts[ref.unit.packageKey()][expr.Field]; info != nil && info.public {
						expr.ResolvedConst = info.internalName
						return nil
					}
				}
			}
			if info := ctx.enums[unit][ident.Name]; info != nil {
				expr.ResolvedEnum = info.internalName
				return nil
			}
			if info := ctx.packageEnums[unit.packageKey()][ident.Name]; info != nil {
				expr.ResolvedEnum = info.internalName
				return nil
			}
		}
		return l.rewriteContractExpr(unit, expr.Object, ctx)
	case *ast.IdentExpr:
		if expr.Package == "" {
			if info := ctx.consts[unit][expr.Name]; info != nil {
				expr.ResolvedConst = info.internalName
			} else if info := ctx.packageConsts[unit.packageKey()][expr.Name]; info != nil {
				expr.ResolvedConst = info.internalName
			}
		}
		return nil
	default:
		return nil
	}
}

func (l *loader) errorAt(pos token.Position, format string, args ...any) error {
	file := pos.File
	source := l.sources[file]
	return l.errorWithSource(file, source, pos, fmt.Sprintf(format, args...))
}

func (l *loader) errorInUnit(unit *fileUnit, pos token.Position, format string, args ...any) error {
	return l.errorWithSource(unit.path, unit.source, pos, fmt.Sprintf(format, args...))
}

func (l *loader) errorWithSource(file string, source string, pos token.Position, msg string) error {
	if pos.File == "" {
		pos.File = file
	}
	return &Error{
		File:   file,
		Source: source,
		Pos:    pos,
		Msg:    msg,
	}
}
