package verify

import (
	"slices"
	"strconv"

	"github.com/claudioscheer/trux/internal/ast"
	"github.com/claudioscheer/trux/internal/ir"
	"github.com/claudioscheer/trux/internal/types"
)

func (c *checker) local(s scope, t *ir.LetStmt) binding {
	if len(t.Bindings) > 1 {
		c.stop("unsupported tuple binding")
	}
	if x, ok := t.Value.(*ir.SQLiteCallExpr); ok {
		if x.Type() != ast.ErrorType && x.Kind != types.SQLiteCallColumnText {
			c.stop("expected SQLite result and error")
		}
		return binding{t.Name, c.sql(s, x)}
	}
	if x, ok := t.Value.(*ir.JSONCallExpr); ok {
		return binding{t.Name, c.json(s, x)}
	}
	if v, ok := c.gridLocal(s, t); ok {
		return binding{t.Name, v}
	}
	switch t.Value.Type().(type) {
	case *ast.MapType:
		if _, field := t.Value.(*ir.FieldExpr); field {
			c.stop("map field alias")
		}
		if _, alias := t.Value.(*ir.IdentExpr); alias {
			c.stop("map aliases unsupported")
		}
		return binding{t.Name, c.dictionary(s, t.Value)}
	case *ast.PointerType:
		if ref := c.nodeValue(s, t.Value); ref != nil {
			return binding{t.Name, value{ref: ref}}
		}
		if id, ok := t.Value.(*ir.IdentExpr); ok {
			slot := c.live(s, id, "JSON value")
			return binding{t.Name, s[slot].v}
		}
		if _, nilPtr := t.Value.(*ir.NilLiteral); nilPtr {
			return binding{t.Name, value{}}
		}
		if x, ok := t.Value.(*ir.CloneExpr); ok {
			v := c.copyGraph(c.eval(s, x.Value))
			if v.ref == nil {
				c.stop("expected a live graph root")
			}
			return binding{t.Name, v}
		}
		if x, ok := t.Value.(*ir.NewExpr); ok {
			if _, recordType := x.ElemType.(*ast.StructType); !recordType {
				c.stop("expected new record")
			}
			return binding{t.Name, value{heap: true, fields: &record{}}}
		}
		if x, ok := t.Value.(*ir.CallExpr); ok {
			v := c.call(s, x)
			if v.ref == nil && (!v.heap || v.fields == nil) {
				c.stop("expected fresh record result")
			}
			return binding{t.Name, v}
		}
		if x, ok := t.Value.(*ir.StringsCallExpr); ok && x.Kind == types.StringsCallBuilder {
			size := point(0)
			return binding{t.Name, value{builder: &size}}
		}
		if x, ok := t.Value.(*ir.RandCallExpr); ok && x.Kind == types.RandCallNew {
			c.eval(s, x.Args[0])
			return binding{t.Name, value{rng: true}}
		}
		address, ok := t.Value.(*ir.UnaryExpr)
		if !ok || address.Operator != "&" {
			c.stop("cannot prove non-nil local pointer")
		}
		if lit, ok := address.Operand.(*ir.StructLiteral); ok {
			return binding{t.Name, value{ref: &node{c.eval(s, lit)}}}
		}
		id, ok := address.Operand.(*ir.IdentExpr)
		if !ok {
			c.stop("unsupported address target")
		}
		_, record := id.Type().(*ast.StructType)
		_, list := id.Type().(*ast.ListType)
		if !list && !record && id.Type() != ast.IntType && id.Type() != ast.BoolType {
			c.stop("unsupported address target")
		}
		i := s.find(id.Name)
		if i < 0 || s[i].v.box != nil || i < len(c.fn.Params) && !(list && c.fn.Params[i].Mutable) {
			c.stop("pointer must reference a local")
		}
		return binding{t.Name, value{pointer: i + 1}}
	case *ast.ArrayType, *ast.SliceType, *ast.ListType:
		if _, field := t.Value.(*ir.FieldExpr); field {
			c.stop("alias of list field")
		}
		if list, ok := t.Value.Type().(*ast.ListType); ok {
			if _, nested := list.Elem.(*ast.ListType); nested {
				return c.rows(s, t)
			}
			if sc, isStrCall := t.Value.(*ir.StringsCallExpr); isStrCall && sc.Kind == types.StringsCallSplit {
				return binding{t.Name, c.builderResult(s, sc)}
			}
			if oc, isOSCall := t.Value.(*ir.OSCallExpr); isOSCall && oc.Kind == types.OSCallArgs {
				return binding{t.Name, c.unknownList(ast.StringType)}
			}
			if bc, isBytesCall := t.Value.(*ir.BytesCallExpr); isBytesCall && bc.Kind == types.BytesCallFromString {
				return binding{t.Name, c.bytesExpr(s, bc)}
			}
		}
		if nested(t.Value.Type()) {
			if _, alias := t.Value.(*ir.IdentExpr); alias {
				c.stop("aliased rows")
			}
			if _, field := t.Value.(*ir.FieldExpr); field {
				c.stop("aliased matrix field")
			}
			return binding{t.Name, c.nestedValue(s, t.Value)}
		}
		m := c.collection(s, t.Value)
		_, handle := t.Value.Type().(*ast.ListType)
		return binding{t.Name, value{mem: &m, listHandle: handle}}
	}
	return binding{t.Name, c.statementValue(s, t.Value)}
}

func (c *checker) assign(s scope, t *ir.AssignStmt) {
	i := s.find(t.Name)
	if i >= len(c.fn.Params) && s[i].v.native != nil && s[i].v.native.kind == "JSON value" {
		if x, ok := t.Value.(*ir.JSONCallExpr); ok && x.Kind == types.JSONCallGet && len(t.Targets) <= 1 {
			c.json(s, x)
			return
		}
		c.stop("unsupported JSON value assignment")
	}
	if _, ptr := t.Value.Type().(*ast.PointerType); ptr {
		if a, ok := t.Value.(*ir.UnaryExpr); !ok || a.Operator != "&" || a.Operand.Type() != ast.IntType {
			c.stop("unsupported pointer reassignment")
		}
	}
	if i >= len(c.fn.Params) && len(t.Targets) <= 1 && t.Operator == "" {
		if v := s[i].v; v.box != nil {
			if c.split {
				c.stop("conditional write through exported address")
			}
			v.box.content = c.eval(s, t.Value)
			return
		} else if v.listHandle {
			if _, ok := t.Value.Type().(*ast.ListType); !ok {
				c.stop("invalid list assignment")
			}
			m := c.collection(s, t.Value)
			s[i].v = value{listHandle: true, mem: &m}
			return
		}
	}
	if t.Value.Type() == ast.ErrorType || i < len(c.fn.Params) || s[i].v.ref != nil || len(t.Targets) > 1 || s[i].v.grid != nil || s[i].v.dynamic != nil || s[i].v.rows != nil || s[i].v.dict != nil || s[i].v.mem != nil || s[i].v.pointer != 0 || s[i].v.fields != nil {
		c.stop("assignment requires a single scalar local, including in a loop")
	}
	v := c.eval(s, t.Value)
	if t.Operator != "" && t.Value.Type() == ast.FloatType {
		s[i].v = c.floatOp(t.Operator, s[i].v, v)
		return
	}
	if t.Operator != "" && t.Value.Type() == ast.StringType {
		c.stop("unsupported string update")
	}
	if t.Operator != "" {
		v = c.math(s, t.Operator, s[i].v, v)
	}
	v.netValue = nil
	s[i].v = v
}

// For finite loops the exact state after each iteration is an invariant.
// Keep a single state for exits and a separate state for the backedge.
// Stop at the work limit if termination cannot be established.
func (c *checker) loop(outer scope, t *ir.ForStmt) bool {
	if c.scan(outer, t) || c.floatSegment(outer, t) || c.gridLoop(outer, t) || c.statistics(outer, t) {
		return true
	}
	s := slices.Clone(outer)
	c.charge(len(s))
	switch init := t.Init.(type) {
	case nil:
	case *ir.LetStmt:
		s = append(s, c.local(s, init))
	case *ir.AssignStmt:
		c.assign(s, init)
	default:
		c.stop("unsupported loop initializer")
	}
	if c.appendLoop(s, t) || c.fold(s, t) {
		copy(outer, s)
		return true
	}
	if len(t.Contracts) == 0 {
		t = c.inferCounter(s, t)
	}
	if len(t.Contracts) > 0 {
		if !c.induction(s, t) {
			return false
		}
	} else {
		var exits scope
		for {
			c.Pos = t.Pos
			c.charge(1 + len(s))
			if t.Condition != nil {
				done := slices.Clone(s)
				if c.assume(done, t.Condition, false) {
					if exits == nil {
						exits = done
					} else {
						c.merge(exits, exits, done)
					}
				}
				if !c.assume(s, t.Condition, true) {
					break
				}
			}
			if !c.block(s, t.Body) {
				break
			}
			if t.Post != nil && !c.block(s, []ir.Stmt{t.Post}) {
				break
			}
		}
		if exits == nil {
			return false
		}
		s = exits
	}
	copy(outer, s)
	return true
}

// An inductive loop admits one unconditional counter update at the end.
// Forget all modified scalar locals before assuming the invariants at an
// arbitrary loop head. Only the last statement may update the counter.
func (c *checker) induction(s scope, t *ir.ForStmt) bool {
	if t.Condition == nil {
		c.stop("induction requires a loop condition")
	}
	var measures []*ir.IdentExpr
	for _, cl := range t.Contracts {
		if cl.Kind == "decreases" {
			id, _ := cl.Condition.(*ir.IdentExpr)
			measures = append(measures, id)
		}
	}
	if len(measures) > 1 || len(measures) == 1 && t.Post == nil && len(t.Body) > 0 && isBranch(t.Body[len(t.Body)-1]) {
		return c.rankedLoop(s, t, measures)
	}
	body, step := t.Body, t.Post
	if step == nil && len(body) > 0 {
		step = body[len(body)-1]
		body = body[:len(body)-1]
	}
	update, ok := step.(*ir.AssignStmt)
	if !ok || len(update.Targets) > 1 || update.Value.Type() != ast.IntType {
		c.stop("expected unconditional loop counter update")
	}
	idx := s.find(update.Name)
	if idx < len(c.fn.Params) || s[idx].v.mem != nil || s[idx].v.box != nil {
		c.stop("loop counter must be a local integer")
	}
	c.split = true
	changed := map[int]ast.Type{idx: ast.IntType}
	c.checkInductiveBody(s, body, update.Name, changed, make(map[*ir.BlockLocal]bool))
	var measure ir.Expr
	for _, cl := range t.Contracts {
		c.Pos = cl.Pos
		if cl.Kind == "decreases" {
			measure = cl.Condition
			continue
		}
		if cl.Kind != "invariant" || c.eval(s, cl.Condition).lo != 1 {
			c.stop("loop invariant not established")
		}
	}
	if measure == nil || len(t.Contracts) < 2 {
		c.stop("loop requires invariant and decreases clauses")
	}
	for i := range s {
		if typ, ok := changed[i]; ok {
			c.fieldID++
			s[i].v = c.domain(typ, len(c.fn.Params)+c.fieldID)
		}
	}
	for _, cl := range t.Contracts {
		if cl.Kind == "invariant" && !c.assume(s, cl.Condition, true) {
			c.stop("inconsistent loop invariant")
		}
	}
	taken := slices.Clone(s)
	c.Pos = t.Pos
	if c.assume(taken, t.Condition, true) {
		if c.eval(taken, measure).lo < 0 {
			c.stop("loop measure may be negative")
		}
		if c.block(taken, body) {
			c.nativeBackedge(s, taken)
			// A temporary insertion is safe when the map starts and ends
			// empty. No facts about changed elements may cross the backedge.
			for i, b := range s {
				if b.v.dict != taken[i].v.dict && (b.v.dict == nil || taken[i].v.dict == nil || b.v.dict.size.hi != 0 || taken[i].v.dict.size.hi != 0) {
					c.stop("map state not restored at loop backedge")
				}
			}
			c.Pos = update.Pos
			// The final statement must use the same binding as the header.
			c.assign(taken, update)
			if !progress(update, measure) {
				c.stop("cannot prove strict decrease")
			}
			for _, cl := range t.Contracts {
				c.Pos = cl.Pos
				if cl.Kind == "invariant" && c.eval(taken, cl.Condition).lo != 1 {
					c.stop("loop invariant not preserved")
				}
			}
		}
	}
	return c.assume(s, t.Condition, false)
}

func (c *checker) checkInductiveBody(s scope, body []ir.Stmt, counter string, changed map[int]ast.Type, locals map[*ir.BlockLocal]bool) {
	for _, stmt := range body {
		c.charge(1)
		switch t := stmt.(type) {
		case *ir.IfStmt:
			c.checkInductiveBody(s, t.Then, counter, changed, locals)
			c.checkInductiveBody(s, t.Else, counter, changed, locals)
		case *ir.SwitchStmt:
			for _, sc := range t.Cases {
				c.checkInductiveBody(s, sc.Body, counter, changed, locals)
			}
		case *ir.AssignStmt:
			if locals[t.Local] && len(t.Targets) <= 1 {
				continue
			}
			i := s.find(t.Name)
			typ := t.Value.Type()
			if i < len(c.fn.Params) || t.Name == counter || len(t.Targets) > 1 || s[i].v.box != nil ||
				(typ != ast.IntType && typ != ast.BoolType && typ != ast.FloatType && typ != ast.StringType) {
				c.stop("unsupported inductive assignment")
			}
			changed[i] = typ
		case *ir.DeleteStmt:
		case *ir.IndexAssignStmt:
			if _, ok := t.Target.Collection.Type().(*ast.MapType); !ok {
				c.stop("unsupported inductive memory write")
			}
		case *ir.LetStmt:
			if len(t.Bindings) > 1 {
				c.stop("unsupported tuple binding in inductive loop")
			}
			if t.Name == counter {
				c.stop("shadowed loop counter")
			}
			if t.Local != nil {
				locals[t.Local] = true
			}
		case *ir.AssertStmt, *ir.PrintStmt, *ir.ReturnStmt, *ir.ExprStmt:
		default:
			c.stop("unsupported effect in inductive loop")
		}
	}
}

func progress(step *ir.AssignStmt, measure ir.Expr) bool {
	direction := "-"
	if diff, ok := measure.(*ir.BinaryExpr); ok && diff.Operator == "-" {
		if _, constant := diff.Left.(*ir.IntLiteral); !constant {
			return false
		}
		direction = "+"
		measure = diff.Right
	}
	counter, ok := measure.(*ir.IdentExpr)
	if !ok || counter.Name != step.Name {
		return false
	}
	// The assignment proof has already ruled out arithmetic overflow.
	n, err := strconv.ParseInt(stepAmount(step, direction), 10, 64)
	return err == nil && n > 0
}

func unitStep(step *ir.AssignStmt, direction string) bool {
	return stepAmount(step, direction) == "1"
}

func stepAmount(step *ir.AssignStmt, direction string) string {
	op, amount := step.Operator, step.Value
	if op == "" {
		binary, ok := amount.(*ir.BinaryExpr)
		if !ok {
			return ""
		}
		id, ok := binary.Left.(*ir.IdentExpr)
		if !ok || id.Name != step.Name {
			return ""
		}
		op, amount = binary.Operator, binary.Right
	}
	n, ok := amount.(*ir.IntLiteral)
	if !ok || op != direction {
		return ""
	}
	return n.Value
}

func (c *checker) rangeLoop(s scope, t *ir.ForRangeStmt) bool {
	if slot := dynamicSlot(s, t.Iterable); slot >= 0 {
		return c.dynamicRange(s, slot, t)
	}
	var n int64
	var m view
	if t.Iterable.Type() == ast.IntType {
		bound := c.eval(s, t.Iterable)
		if bound.lo != bound.hi {
			c.stop("unknown range length")
		}
		n = bound.lo
	} else {
		m = c.collection(s, t.Iterable)
		n = int64(m.end - m.start)
	}
	if n > int64(c.limit-c.Work) {
		c.stop("range exceeds work limit")
	}
	// Retain the original collection as a hidden alias so writes to
	// later elements are visible when those elements are visited.
	inner := slices.Clone(s)
	if m.storage != nil {
		inner = append(inner, binding{"", value{mem: &m}})
	}
	for i := int64(0); i < n; i++ {
		c.charge(1)
		iteration := inner
		for j, b := range t.Bindings {
			v := point(i)
			if m.storage != nil && j == len(t.Bindings)-1 {
				v = inner[len(s)].v.mem.cells[m.start+int(i)]
			}
			iteration = append(iteration, binding{b.Name, v})
		}
		if !c.block(iteration, t.Body) {
			return false
		}
		copy(inner, iteration)
	}
	copy(s, inner)
	return true
}

// Loops already explore their own iterations. Enumerating the outer
// function domain as well would multiply the work unnecessarily.
func hasLoop(stmts []ir.Stmt) bool {
	for _, stmt := range stmts {
		switch x := stmt.(type) {
		case *ir.ForStmt, *ir.ForRangeStmt:
			return true
		case *ir.IfStmt:
			if hasLoop(x.Then) || hasLoop(x.Else) {
				return true
			}
		case *ir.SwitchStmt:
			for _, sc := range x.Cases {
				if hasLoop(sc.Body) {
					return true
				}
			}
		}
	}
	return false
}
