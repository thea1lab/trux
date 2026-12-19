package modules

import (
	"os"
	"path/filepath"
	"testing"

	semtypes "github.com/claudioscheer/trux/internal/types"
)

func TestManifestGraph(t *testing.T) {
	dir := t.TempDir()
	writeSource(t, dir, "app/trux.mod", "module app\nrequire shared ../shared\n")
	writeSource(t, dir, "app/cmd/main.tx", `package main
import "app/feature"
import "shared/rates"
func main() int { return feature.quote() + rates.tax() }`)
	writeSource(t, dir, "app/feature/a.tx", `package feature
pub func quote() int { return helper() }`)
	writeSource(t, dir, "app/feature/b.tx", `package feature
import "shared/rates"
func helper() int { return rates.tax() }`)
	writeSource(t, dir, "app/feature/ignored.test.tx", "invalid test")
	writeSource(t, dir, "shared/trux.mod", "module shared # source checkout\n")
	writeSource(t, dir, "shared/rates/tax.tx", `package rates
import "./internal"
pub func tax() int { return internal.amount() }`)
	main := filepath.Join(dir, "app/cmd/main.tx")
	target := filepath.Join(dir, "shared/rates/internal/amount.tx")
	loaded, err := LoadWithSources(main, map[string]string{target: "package internal\npub func amount() int { return 12 }"})
	if err != nil {
		t.Fatal(err)
	}
	if len(loaded.Sources) != 5 {
		t.Fatalf("sources = %v", loaded.Sources)
	}
	if _, err := semtypes.Check(loaded.Program); err != nil {
		t.Fatal(err)
	}
	writeSource(t, dir, "shared/rates/internal/amount.tx", "package internal\nimport \"shared/rates\"")
	if _, err := Load(main); err == nil {
		t.Fatal("cycle accepted")
	} else {
		assertErrorContains(t, err, "import cycle")
	}
}

func TestManifestErrors(t *testing.T) {
	for _, tc := range []struct{ mod, path, want string }{
		{"module main\nrequire missing ../missing", "missing", "requires"},
		{"module main\nrequire pkg ./dep", "pkg", "declare module pkg"},
		{"module main\nrequire pkg ./dep\nrequire pkg ./other", "pkg", "duplicate directive"},
		{"module main", "unlisted/nested", "undeclared module"},
		{"module main", "main/../out", "invalid package path"},
		{"module main", "main/dep", "nested module boundary"},
		{"module main", "./mixed", "mixed packages"},
		{"module main", "./empty", "no package sources"},
		{"module gpu", "gpu", "invalid or duplicate"},
	} {
		dir := t.TempDir()
		writeSource(t, dir, "trux.mod", tc.mod)
		writeSource(t, dir, "main.tx", "package main\nimport \""+tc.path+"\"\nfunc main() int { return 0 }")
		writeSource(t, dir, "dep/trux.mod", "module other")
		writeSource(t, dir, "mixed/a.tx", "package alpha")
		writeSource(t, dir, "mixed/b.tx", "package beta")
		if err := os.Mkdir(filepath.Join(dir, "empty"), 0755); err != nil {
			t.Fatal(err)
		}
		if _, err := Load(filepath.Join(dir, "main.tx")); err == nil {
			t.Errorf("accepted %q %q", tc.mod, tc.path)
		} else {
			assertErrorContains(t, err, tc.want)
		}
	}
}
