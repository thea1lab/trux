// Command verify measures cold proof checks after constructing typed IR.
package main

import (
	"fmt"
	"os"
	"slices"
	"strings"
	"time"

	"github.com/claudioscheer/trux/internal/ir"
	"github.com/claudioscheer/trux/internal/modules"
	"github.com/claudioscheer/trux/internal/types"
	"github.com/claudioscheer/trux/internal/verify"
)

func main() {
	const entry = "examples/projects/scorebook/main.tx"
	loaded, err := modules.Load(entry)
	check(err)
	measure("scorebook", loaded, 11)

	data, err := os.ReadFile("examples/projects/scorebook/scores.tx")
	check(err)
	_, body, ok := strings.Cut(string(data), "func capScore(")
	if !ok {
		panic("missing capScore")
	}
	body, _, ok = strings.Cut(body, "\n}\n")
	if !ok {
		panic("missing end of capScore")
	}
	var source strings.Builder
	source.WriteString("package main\n\n")
	for i := range 1000 {
		fmt.Fprintf(&source, "func cap%d(%s\n}\n\n", i, body)
	}
	source.WriteString("func main() int ensures result == 0 { return 0 }\n")
	loaded, err = modules.LoadWithSources("clamps.tx", map[string]string{"clamps.tx": source.String()})
	check(err)
	measure("1000 clamps", loaded, 1001)
}

func check(err error) {
	if err != nil {
		panic(err)
	}
}

func measure(label string, loaded *modules.Result, expected int) {
	info, err := types.Check(loaded.Program)
	check(err)
	p, err := ir.Build(loaded.Program, info)
	check(err)
	var samples []time.Duration
	for i := range 220 {
		start := time.Now()
		report := verify.Check(p, verify.DefaultLimit)
		elapsed := time.Since(start)
		if !report.Passed() || report.Checked != expected {
			panic("incomplete verification")
		}
		if i >= 20 {
			samples = append(samples, elapsed)
		}
	}
	slices.Sort(samples)
	fmt.Printf("%s, 200 cold runs, median %s, p95 %s\n", label, samples[99], samples[189])
}
