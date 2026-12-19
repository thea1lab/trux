package main

import (
	"github.com/claudioscheer/trux/internal/parser"
	"github.com/claudioscheer/trux/internal/token"
	"testing"
)

func TestRangeBindingScope(t *testing.T) {
	program, err := parser.Parse(`package main
func main() int {
 let xs = list[int]{1}
 for let _, x in xs {
  print(x)
 }
 return 0
}`)
	if err != nil {
		t.Fatal(err)
	}
	body := program.Functions[0].Body
	inside := token.Position{Line: 5, Column: 9}
	def, ok := findLocalDefinitionInBlock("main.tx", body, nil, "x", inside)
	if !ok || def.Pos.Line != 4 {
		t.Fatalf("range definition = %+v", def)
	}
	if _, ok := visibleLocalsInBlock(body, nil, inside)["_"]; ok {
		t.Fatal("blank binding in completions")
	}
	if _, ok := visibleLocalsInBlock(body, nil, token.Position{Line: 7, Column: 3})["x"]; ok {
		t.Fatal("range binding outside loop")
	}
	var refs []Location
	collectLocalReferencesInBlock("main.tx", body, "x", &refs)
	if len(refs) != 1 {
		t.Fatalf("range references = %+v", refs)
	}
}
