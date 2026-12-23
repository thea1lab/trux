package verify

import (
	"github.com/claudioscheer/trux/internal/ast"
	"github.com/claudioscheer/trux/internal/ir"
	"github.com/claudioscheer/trux/internal/types"
)

func (c *checker) checkNetHandle(s scope, arg ir.Expr, want string) {
	if d, ok := arg.(*ir.DeferArgExpr); ok {
		if d.Index < 0 || d.Index >= len(c.deferVals) || c.deferVals[d.Index].netKind != want {
			c.stop("expected a live net." + want + " handle")
		}
		return
	}
	id, ok := arg.(*ir.IdentExpr)
	if !ok {
		c.stop("expected a live net." + want + " handle")
	}
	slot := s.find(id.Name)
	if slot < 0 || s[slot].v.netKind != want {
		c.stop("expected a live net." + want + " handle")
	}
}

func (c *checker) netMutate(s scope, x *ir.NetCallExpr) bool {
	switch x.Kind {
	case types.NetCallClose:
		c.checkNetHandle(s, x.Args[0], "conn")
		return true
	case types.NetCallCloseListener:
		c.checkNetHandle(s, x.Args[0], "listener")
		return true
	case types.NetCallCloseUDP:
		c.checkNetHandle(s, x.Args[0], "udp")
		return true
	default:
		return false
	}
}

// The TCP runtime loops until the payload is complete or an error
// occurs. Link a count and its error by this particular call, so later
// assignments and unrelated writes cannot inherit its success guarantee.
type netOutcome struct {
	slot         int
	minimum      int64
	emptyOnError bool
}

func tcpResult(s scope, minimum, maximum int64) (value, value, bool) {
	event := &netOutcome{slot: len(s), minimum: minimum}
	return value{hi: maximum, netValue: event}, value{hi: 1, netError: event}, true
}

// Failed TCP and UDP reads return empty data. UDP send errors
// report zero bytes. A failed TCP write may have sent a prefix.
func emptyOnFailure(s scope, v value) (value, value, bool) {
	event := &netOutcome{slot: len(s), emptyOnError: true}
	v.netValue = event
	return v, value{hi: 1, netError: event}, true
}

func (c *checker) netRead(s scope, x *ir.NetCallExpr) (value, value, bool) {
	switch x.Kind {
	case types.NetCallListenTCP:
		c.eval(s, x.Args[0])
		port := c.eval(s, x.Args[1])
		if port.lo < 0 || port.hi > 65535 {
			c.stop("TCP listen port must be in [0, 65535]")
		}
		return value{netKind: "listener"}, value{hi: 1}, true
	case types.NetCallAccept:
		c.checkNetHandle(s, x.Args[0], "listener")
		return value{netKind: "conn"}, value{hi: 1}, true
	case types.NetCallDialTCP:
		c.eval(s, x.Args[0])
		port := c.eval(s, x.Args[1])
		if port.lo < 1 || port.hi > 65535 {
			c.stop("TCP dial port must be in [1, 65535]")
		}
		return value{netKind: "conn"}, value{hi: 1}, true
	case types.NetCallWrite:
		c.checkNetHandle(s, x.Args[0], "conn")
		_, minimum, limit, _ := c.inspectBytesArg(s, x.Args[1])
		return tcpResult(s, minimum, limit)
	case types.NetCallWriteString:
		c.checkNetHandle(s, x.Args[0], "conn")
		// Even a failed write may have sent a prefix of the payload.
		payload := c.eval(s, x.Args[1])
		return tcpResult(s, payload.lo, payload.hi)
	case types.NetCallRead:
		c.checkNetHandle(s, x.Args[0], "conn")
		maxBytes := c.eval(s, x.Args[1])
		if maxBytes.lo < 0 {
			c.stop("net.read maxBytes must be non-negative")
		}
		return emptyOnFailure(s, value{dynamic: &dynamicList{element: ast.Uint8Type}, lo: 0, hi: maxBytes.hi})
	case types.NetCallReadString:
		c.checkNetHandle(s, x.Args[0], "conn")
		maxBytes := c.eval(s, x.Args[1])
		if maxBytes.lo < 0 {
			c.stop("net.readString maxBytes must be non-negative")
		}
		return emptyOnFailure(s, value{lo: 0, hi: maxBytes.hi})
	case types.NetCallBindUDP:
		c.eval(s, x.Args[0])
		port := c.eval(s, x.Args[1])
		if port.lo < 0 || port.hi > 65535 {
			c.stop("UDP bind port must be in [0, 65535]")
		}
		return value{netKind: "udp"}, value{hi: 1}, true
	case types.NetCallUDPSendTo:
		c.checkNetHandle(s, x.Args[0], "udp")
		c.eval(s, x.Args[1])
		port := c.eval(s, x.Args[2])
		if port.lo < 1 || port.hi > 65535 {
			c.stop("UDP destination port must be in [1, 65535]")
		}
		_, _, limit, _ := c.inspectBytesArg(s, x.Args[3])
		return emptyOnFailure(s, value{hi: limit})
	case types.NetCallUDPRecv:
		c.checkNetHandle(s, x.Args[0], "udp")
		maxBytes := c.eval(s, x.Args[1])
		if maxBytes.lo < 0 {
			c.stop("net.udpRecv maxBytes must be non-negative")
		}
		return emptyOnFailure(s, value{dynamic: &dynamicList{element: ast.Uint8Type}, lo: 0, hi: maxBytes.hi})
	case types.NetCallHTTPGet:
		c.eval(s, x.Args[0])
		return value{netKind: "response"}, value{hi: 1}, true
	case types.NetCallHTTPPost:
		c.eval(s, x.Args[0])
		c.eval(s, x.Args[1])
		c.eval(s, x.Args[2])
		return value{netKind: "response"}, value{hi: 1}, true
	case types.NetCallHTTPRequest:
		c.eval(s, x.Args[0])
		c.eval(s, x.Args[1])
		c.dictionary(s, x.Args[2])
		c.eval(s, x.Args[3])
		return value{netKind: "response"}, value{hi: 1}, true
	default:
		return value{}, value{}, false
	}
}

func (c *checker) netExpr(s scope, x *ir.NetCallExpr) value {
	switch x.Kind {
	case types.NetCallListenerPort:
		c.checkNetHandle(s, x.Args[0], "listener")
		return value{lo: 1, hi: 65535}
	case types.NetCallUDPPort:
		c.checkNetHandle(s, x.Args[0], "udp")
		return value{lo: 1, hi: 65535}
	case types.NetCallSetTimeoutMillis:
		c.checkNetHandle(s, x.Args[0], "conn")
		ms := c.eval(s, x.Args[1])
		if ms.lo < 0 {
			c.stop("timeout must be non-negative")
		}
		return value{hi: 1}
	case types.NetCallUDPSetTimeout:
		c.checkNetHandle(s, x.Args[0], "udp")
		ms := c.eval(s, x.Args[1])
		if ms.lo < 0 {
			c.stop("timeout must be non-negative")
		}
		return value{hi: 1}
	case types.NetCallResponseStatus:
		c.checkNetHandle(s, x.Args[0], "response")
		return value{lo: 0, hi: 999}
	case types.NetCallResponseBody:
		c.checkNetHandle(s, x.Args[0], "response")
		return c.domain(ast.StringType, 0)
	case types.NetCallResponseHeader:
		c.checkNetHandle(s, x.Args[0], "response")
		c.eval(s, x.Args[1])
		return c.domain(ast.StringType, 0)
	default:
		c.stop("unsupported net call")
		return value{}
	}
}
