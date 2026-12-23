package verify

import (
	"github.com/claudioscheer/trux/internal/ast"
	"github.com/claudioscheer/trux/internal/ir"
)

// A saved length identifies the appended element until the next resize.
func (c *checker) dynamicIndex(s scope, list, index value) value {
	if prior := list.dynamic.appendedTo; prior != nil && index.lengthOf == prior.dynamic {
		return c.math(s, "-", c.dynamicLength(list), point(1))
	}
	return index
}

func (c *checker) dynamicWrite(s scope, slot int, t *ir.IndexAssignStmt) {
	if slot < len(c.fn.Params) && !c.fn.Params[slot].Mutable {
		c.stop("write to borrowed input")
	}
	list := &s[slot].v
	index := c.dynamicIndex(s, *list, c.eval(s, t.Target.Index))
	if !list.containsIndex(index) {
		c.stop("cannot prove index within collection bounds")
	}
	item := c.eval(s, t.Value)
	if t.Operator != "" {
		if t.Value.Type() != ast.IntType {
			c.stop("expected integer update")
		}
		item = c.math(s, t.Operator, c.dynamicElement(*list, index), item)
	}
	list.stores = &indexedStore{index: index, item: item, previous: list.stores}
}

func (c *checker) dynamicElement(list, index value) value {
	for list.stores != nil {
		c.charge(1)
		store := list.stores
		if index.same(store.index) {
			return store.item
		}
		// The oldest store in an append version is its new tail. All
		// earlier indices still read from the previous list.
		if prior := list.dynamic.appendedTo; prior != nil && store.previous == nil && prior.containsIndex(index) {
			list = *prior
			continue
		}
		if compare("!=", index, store.index).lo != 1 {
			// The write might overlap. Only another read of this same version
			// and index may use the resulting unknown element's identity.
			break
		}
		list.stores = store.previous
	}
	v := c.domain(list.dynamic.element, 0)
	return c.identify(v, "index", value{dynamic: list.dynamic, stores: list.stores}, index)
}

func (c *checker) dynamicLength(list value) value {
	size := value{lo: list.lo, hi: list.hi, lengthOf: list.dynamic, source: list.source}
	if size.source != 0 {
		return size
	}
	return c.identify(size, "len", value{dynamic: list.dynamic}, point(0))
}

func (c *checker) resizeDynamic(s scope, slot int, op string) {
	size := c.math(s, op, c.dynamicLength(s[slot].v), point(1))
	c.changeDynamic(s, slot)
	list := &s[slot].v
	list.lo, list.hi, list.source = max(0, size.lo), size.hi, size.source
}
