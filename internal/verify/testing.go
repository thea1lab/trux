package verify

import (
	"github.com/claudioscheer/trux/internal/ir"
	"github.com/claudioscheer/trux/internal/types"
)

func (c *checker) testingAssert(s scope, x *ir.TestingCallExpr) {
	for _, arg := range x.Args {
		c.eval(s, arg)
	}
	if x.Kind == types.TestingCallAssertApprox {
		tol := c.eval(s, x.Args[2])
		if unrank(tol.lo) < 0 {
			c.stop("testing.assertApprox requires non-negative tolerance")
		}
	}
}
