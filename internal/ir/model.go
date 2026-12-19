package ir

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
)

// TensorSpec describes the checks required before publishing a TXM model.
// A vector of exact integer counts is useful for partitioned tables.
type TensorSpec struct {
	Name   string
	Kind   string
	Dims   []int64
	Values []int64
	Count  int64
}

// FloatBounds is shared by the proof and the emitted pre-upload guard.
// Integer tensors use integral type and count checks instead.
func (t TensorSpec) FloatBounds() (float64, float64) {
	switch t.Kind {
	case "float":
		return -1e6, 1e6
	case "nonnegative":
		return 0, 1e6
	case "weight":
		return -16, 16
	case "scale":
		return 1e-6, 1
	default:
		return 0, 0
	}
}

var tensorName = regexp.MustCompile(`^[A-Za-z_][A-Za-z_0-9]{0,62}$`)

func parseLayouts(layout string) ([][]TensorSpec, error) {
	parts := strings.Split(layout, "|")
	if len(parts) > 4 {
		return nil, fmt.Errorf("at most four model layouts are supported")
	}
	var result [][]TensorSpec
	for _, part := range parts {
		specs, err := parseModel(part)
		if err != nil {
			return nil, err
		}
		result = append(result, specs)
	}
	return result, nil
}
func parseModel(layout string) ([]TensorSpec, error) {
	var tensors []TensorSpec
	seen := map[string]bool{}
	for _, decl := range strings.Split(layout, ",") {
		words := strings.Fields(decl)
		if len(words) < 3 || !tensorName.MatchString(words[0]) || seen[words[0]] || len(tensors) >= 128 {
			return nil, fmt.Errorf("expected unique tensor name, kind and dimensions")
		}
		t := TensorSpec{Name: words[0], Kind: words[1], Count: 1}
		seen[t.Name] = true
		switch t.Kind {
		case "float", "weight", "scale", "nonnegative", "int":
			if len(words) > 6 {
				return nil, fmt.Errorf("tensor rank exceeds four")
			}
			for _, s := range words[2:] {
				n, err := strconv.ParseInt(s, 10, 32)
				if err != nil || n <= 0 || n*t.Count > 1<<30 {
					return nil, fmt.Errorf("invalid tensor dimensions")
				}
				t.Dims = append(t.Dims, n)
				t.Count *= n
			}
		case "counts":
			if len(words) > 258 {
				return nil, fmt.Errorf("too many partition counts")
			}
			for _, s := range words[2:] {
				n, err := strconv.ParseInt(s, 10, 32)
				if err != nil || n < 0 {
					return nil, fmt.Errorf("expected nonnegative partition count")
				}
				t.Values = append(t.Values, n)
			}
			t.Count = int64(len(t.Values))
			t.Dims = []int64{t.Count}
		default:
			return nil, fmt.Errorf("unsupported tensor kind %q", t.Kind)
		}
		tensors = append(tensors, t)
	}
	return tensors, nil
}
