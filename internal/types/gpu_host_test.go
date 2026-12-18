package types

import (
	"strings"
	"testing"
)

func TestGPUHostRestrictions(t *testing.T) {
	for _, tc := range []struct{ kernel, body, want string }{
		{"", "gpu.sync()", "require a kernel func"},
		{"", "let buf gpu.Buffer[int] = gpu.alloc(1)", "require a kernel func"},
		{"", "print(gpu.globalX())", "only be used inside a kernel func"},
		{"kernel func fill(i int, buf gpu.Buffer[int]) { buf[i] = i }", "print(gpu.blockDimZ())", "only be used inside a kernel func"},
	} {
		t.Run(tc.body, func(t *testing.T) {
			program := mustParse(t, "package main\nimport \"gpu\"\n"+tc.kernel+"\nfunc main() int {\n"+tc.body+"\nreturn 0\n}")
			if _, err := Check(program); err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("got %v, want %q", err, tc.want)
			}
		})
	}
}
