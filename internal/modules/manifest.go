package modules

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/claudioscheer/trux/internal/stdlib"
)

// A manifest gives one directory tree a name and maps each direct dependency
// to a local checkout. Only imports trigger loading a dependency.
type manifest struct {
	root     string
	name     string
	requires map[string]string
}

func validName(s string) bool {
	if s == "" || stdlib.IsPackage(s) {
		return false
	}
	for i, r := range s {
		if r == '_' || r >= 'A' && r <= 'Z' || r >= 'a' && r <= 'z' || i > 0 && r >= '0' && r <= '9' {
			continue
		}
		return false
	}
	return true
}

func (l *loader) manifestAt(dir string) (*manifest, error) {
	path := filepath.Join(dir, "trux.mod")
	src, ok := l.overlays[path]
	if !ok {
		data, err := os.ReadFile(path)
		if os.IsNotExist(err) {
			return nil, nil
		}
		if err != nil {
			return nil, err
		}
		src = string(data)
	}
	m := &manifest{root: dir, requires: map[string]string{}}
	for i, line := range strings.Split(src, "\n") {
		line, _, _ = strings.Cut(line, "#")
		fields := strings.Fields(line)
		if len(fields) == 0 {
			continue
		}
		switch {
		case len(fields) == 2 && fields[0] == "module" && m.name == "" && validName(fields[1]):
			m.name = fields[1]
		case len(fields) == 3 && fields[0] == "require" && m.name != "" && validName(fields[1]) && fields[1] != m.name && m.requires[fields[1]] == "" && !filepath.IsAbs(fields[2]):
			m.requires[fields[1]] = filepath.Join(dir, fields[2])
		default:
			return nil, fmt.Errorf("%s:%d: invalid or duplicate directive %q (expected module NAME or require NAME RELATIVE_PATH)", path, i+1, strings.TrimSpace(line))
		}
	}
	if m.name == "" {
		return nil, fmt.Errorf("%s: missing module name", path)
	}
	return m, nil
}

func (l *loader) nearestManifest(dir string) (*manifest, error) {
	if l.manifests == nil {
		l.manifests = map[string]*manifest{}
	}
	if m, ok := l.manifests[dir]; ok {
		return m, nil
	}
	m, err := l.manifestAt(dir)
	if err != nil {
		return nil, err
	}
	if parent := filepath.Dir(dir); m == nil && parent != dir {
		m, err = l.nearestManifest(parent)
		if err != nil {
			return nil, err
		}
	}
	l.manifests[dir] = m
	return m, nil
}

// ResolveSourceImport returns the canonical source file used to enter an
// imported package. Editors can supply unsaved buffers by absolute path.
func ResolveSourceImport(from, path string, sources map[string]string) (string, error) {
	l := loader{overlays: sources}
	return l.sourceImport(from, path)
}

func (l *loader) sourceImport(from, path string) (string, error) {
	if filepath.IsAbs(path) {
		return "", fmt.Errorf("import path %q must be relative", path)
	}
	dir := filepath.Dir(from)
	if filepath.Ext(path) == ".tx" {
		candidate := filepath.Join(dir, path)
		if _, ok := l.overlays[candidate]; ok {
			return candidate, nil
		}
		info, err := os.Stat(candidate)
		if os.IsNotExist(err) {
			return "", fmt.Errorf("cannot find module %q resolved to %s", path, candidate)
		}
		if err != nil {
			return "", fmt.Errorf("cannot read module %q resolved to %s: %v", path, candidate, err)
		}
		if info.IsDir() {
			return "", fmt.Errorf("module import %q resolved to directory %s; expected .tx file", path, candidate)
		}
		return filepath.EvalSymlinks(candidate)
	}
	if filepath.Ext(path) != "" {
		return "", fmt.Errorf("import path %q must end in .tx or name a package directory", path)
	}
	if strings.HasPrefix(path, "./") || strings.HasPrefix(path, "../") {
		return l.directoryPackage(filepath.Join(dir, path))
	}
	m, err := l.nearestManifest(dir)
	if err != nil {
		return "", err
	}
	name, rest, _ := strings.Cut(path, "/")
	if m == nil || name != m.name && m.requires[name] == "" {
		if isBareImport(path) {
			return "", fmt.Errorf("unknown standard package %q or undeclared module", path)
		}
		return "", fmt.Errorf("undeclared module %q in import %q (use ./ for a relative directory)", name, path)
	}
	if rest != "" && (!filepath.IsLocal(rest) || filepath.ToSlash(filepath.Clean(rest)) != rest || rest == ".") {
		return "", fmt.Errorf("invalid package path %q", path)
	}
	root := m.root
	if name != m.name {
		root = m.requires[name]
		dep, err := l.manifestAt(root)
		if err != nil {
			return "", err
		}
		if dep == nil || dep.name != name {
			return "", fmt.Errorf("dependency %q requires %s to declare module %s", name, filepath.Join(root, "trux.mod"), name)
		}
	}
	target := filepath.Join(root, rest)
	owner, err := l.nearestManifest(target)
	if err != nil {
		return "", err
	}
	if owner == nil || owner.root != root {
		return "", fmt.Errorf("import %q crosses a nested module boundary", path)
	}
	return l.directoryPackage(target)
}

func (l *loader) directoryPackage(dir string) (string, error) {
	entries, err := os.ReadDir(dir)
	if err != nil && !os.IsNotExist(err) {
		return "", err
	}
	paths := map[string]bool{}
	for _, e := range entries {
		if !e.IsDir() {
			paths[filepath.Join(dir, e.Name())] = true
		}
	}
	for path := range l.overlays {
		if filepath.Dir(path) == dir {
			paths[path] = true
		}
	}
	var files []string
	for path := range paths {
		if filepath.Ext(path) == ".tx" && !isTestFile(path) {
			files = append(files, path)
		}
	}
	sort.Strings(files)
	if len(files) == 0 {
		return "", fmt.Errorf("no package sources in %s", dir)
	}
	var name string
	for _, path := range files {
		src, err := l.readSource(path)
		if err != nil {
			return "", err
		}
		pkg := packageNameFromSource(path, src)
		if pkg == "" {
			return "", fmt.Errorf("missing package declaration in %s", path)
		}
		if name != "" && name != pkg {
			return "", fmt.Errorf("mixed packages %q and %q in %s", name, pkg, dir)
		}
		name = pkg
	}
	return canonicalEntryPath(files[0], l.overlays)
}
