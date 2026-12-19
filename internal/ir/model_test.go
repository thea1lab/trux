package ir

import "testing"

func TestModelLayouts(t *testing.T) {
	for _, layout := range []string{"", "a float 0", "a float -1", "a unknown 2", "a int 2,a int 2", "a counts -1", "a int 1 2 3 4 5", "a float 65536 65536", "a scale 1|", "a int 1|a int 2|a int 3|a int 4|a int 5", "a\x00 int 2"} {
		if _, err := parseLayouts(layout); err == nil {
			t.Errorf("accepted invalid layout %q", layout)
		}
	}
	layouts, err := parseLayouts("x counts 1 0, y float 2 3 | x counts 2 2, y weight 4 3")
	if err != nil || len(layouts) != 2 || len(layouts[0]) != 2 || layouts[0][1].Count != 6 || layouts[1][1].Count != 12 || layouts[0][0].Values[1] != 0 {
		t.Fatalf("bad alternatives %v %v", layouts, err)
	}
}
