package main

import (
	"bytes"
	"crypto/sha256"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	codegenc "github.com/claudioscheer/trux/internal/codegen/c"
)

func writePackages(dir, stem string, parts *codegenc.Partitions) ([]string, error) {
	files := []string{filepath.Join(dir, "trux_packages.h")}
	if err := os.WriteFile(files[0], []byte(parts.Header), 0644); err != nil {
		return nil, err
	}
	for i, src := range parts.Sources {
		path := filepath.Join(dir, fmt.Sprintf("%s_pkg_%d.c", stem, i))
		if err := os.WriteFile(path, []byte(src), 0644); err != nil {
			return nil, err
		}
		files = append(files, path)
	}
	return files, nil
}

// Native object reuse happens only after verification. Preprocess every unit
// so even system headers, compiler builtins and generated ABI changes count.
func compilePackages(cc, dir, output string, parts *codegenc.Partitions, debug bool) error {
	if strings.ContainsRune(cc, filepath.Separator) && !filepath.IsAbs(cc) {
		full, err := filepath.Abs(cc)
		if err != nil {
			return err
		}
		cc = full
	}
	files, err := writePackages(dir, "trux", parts)
	if err != nil {
		return err
	}
	flags := []string{"-std=c11", "-ffp-contract=off"}
	if debug {
		flags = append(flags, "-O0")
	} else {
		flags = append(flags, "-O2", "-march=native", "-mtune=native")
	}
	cache, identity := packageCache(cc, flags)
	var objects []string
	for _, path := range files[1:] {
		object := path + ".o"
		objects = append(objects, object)
		var diagnostics bytes.Buffer
		cmd := exec.Command(cc, append(flags, "-E", filepath.Base(path))...)
		cmd.Dir = dir
		cmd.Stderr = &diagnostics
		source, err := cmd.Output()
		if err != nil {
			return fmt.Errorf("preprocess %s: %w\n%s", path, err, diagnostics.String())
		}
		var key string
		if cache != "" {
			h := sha256.New()
			h.Write(identity)
			h.Write(source)
			key = filepath.Join(cache, fmt.Sprintf("%x.obj", h.Sum(nil)))
			if reusePackage(key, object) {
				continue
			}
		}
		cmd = exec.Command(cc, append(flags, "-x", "cpp-output", "-c", "-", "-o", object)...)
		cmd.Stdin = bytes.NewReader(source)
		if out, err := cmd.CombinedOutput(); err != nil {
			return fmt.Errorf("compile %s: %w\n%s", path, err, out)
		}
		if cache != "" {
			storePackage(key, object)
		}
	}
	if out, err := exec.Command(cc, append(objects, "-o", output, "-lm")...).CombinedOutput(); err != nil {
		return fmt.Errorf("link packages: %w\n%s", err, out)
	}
	return nil
}

func packageCache(cc string, flags []string) (string, []byte) {
	root, err := os.UserCacheDir()
	if err != nil {
		return "", nil
	}
	root = filepath.Join(root, "trux", "packages-v1")
	if os.MkdirAll(root, 0700) != nil {
		return "", nil
	}
	version, err := exec.Command(cc, "--version").Output()
	if err != nil {
		return "", nil
	}
	macros, err := exec.Command(cc, append(flags, "-dM", "-E", "-x", "c", "-")...).Output()
	if err != nil {
		return "", nil
	}
	id := sha256.New()
	fmt.Fprintf(id, "%s\x00%s\x00%s\x00%s", cc, strings.Join(flags, "\x00"), version, macros)
	return root, id.Sum(nil)
}

func reusePackage(key, object string) bool {
	data, err := os.ReadFile(key)
	if err != nil || len(data) <= sha256.Size {
		return false
	}
	body := data[sha256.Size:]
	sum := sha256.Sum256(body)
	return bytes.Equal(data[:sha256.Size], sum[:]) && os.WriteFile(object, body, 0600) == nil
}

// A failed cache write never invalidates a successful compile. Publish a
// complete checksummed record atomically, even for concurrent builds.
func storePackage(key, object string) {
	body, err := os.ReadFile(object)
	if err != nil {
		return
	}
	tmp, err := os.CreateTemp(filepath.Dir(key), ".pending-*")
	if err != nil {
		return
	}
	defer os.Remove(tmp.Name())
	sum := sha256.Sum256(body)
	_, err = tmp.Write(sum[:])
	if err == nil {
		_, err = tmp.Write(body)
	}
	if tmp.Close() == nil && err == nil {
		_ = os.Rename(tmp.Name(), key)
	}
}
