package verify

import (
	"github.com/claudioscheer/trux/internal/ir"
	"github.com/claudioscheer/trux/internal/types"
)

type gpuEvent struct {
	stream string
	pc     int
}

func (c *checker) streamStep(t *ir.GPUStreamStmt, pc int) {
	switch t.Kind {
	case types.GPUCallUseStream:
		c.stream = t.Name
	case types.GPUCallRecord:
		if c.events == nil {
			c.events = make(map[string]gpuEvent)
		}
		c.events[t.Name] = gpuEvent{c.stream, pc}
	case types.GPUCallWait:
		if _, ok := c.events[t.Name]; !ok {
			c.stop("wait requires a previously recorded event")
		}
	default:
		c.stop("unknown GPU stream operation")
	}
}
