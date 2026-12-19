package verify

import (
	"github.com/claudioscheer/trux/internal/types"
	"strings"

	"github.com/claudioscheer/trux/internal/ast"
	"github.com/claudioscheer/trux/internal/ir"
)

type callback uint8

const (
	route        callback = 1
	middleware   callback = 2
	continuation callback = 4
)

// The router is static. Only main can register callbacks. A handler is
// called by the dispatcher with a live request, never with an arbitrary
// integer constructed by a Trux caller.
func callbacks(main *ir.Func) map[string]callback {
	roles := map[string]callback{}
	if main != nil {
		for _, stmt := range main.Body {
			switch x := stmt.(type) {
			case *ir.HTTPRouteStmt:
				roles[x.HandlerName] |= route
			case *ir.HTTPNotFoundStmt:
				roles[x.HandlerName] |= route
			case *ir.HTTPUseStmt:
				roles[x.HandlerName] |= middleware
			}
		}
	}
	return roles
}

func (c *checker) checkService(port ir.Expr) {
	if c.fn.Name != "main" || len(c.fn.Contracts) != 1 {
		c.stop("serving requires a single main postcondition")
	}
	expected := c.eval(nil, port)
	if expected.lo < 1 || expected.hi > 65535 || expected.lo != expected.hi {
		c.stop("invalid listen port")
	}
	routes, uses := 0, 0
	listened := false
	for i, stmt := range c.fn.Body {
		c.charge(1)
		var handler string
		switch x := stmt.(type) {
		case *ir.LetStmt:
			call, ok := x.Value.(*ir.CallExpr)
			if i != 0 || !ok || x.Name != "_" || len(call.Args) != 0 || call.Type() != ast.IntType {
				c.stop("expected verified server initializer")
			}
			c.call(nil, call)
			continue
		case *ir.IfStmt:
			if i != 0 || mountGuard(c.fn) == nil {
				c.stop("expected model guard")
			}
			c.outputPath(nil, mountGuard(c.fn).Name)
			continue
		case *ir.GPUWorkspaceStmt:
			if routes != 0 || uses != 0 || i != 0 && mountGuard(c.fn) == nil {
				c.stop("workspace must be first")
			}
			if i > 1 {
				if _, ok := c.fn.Body[i-1].(*ir.GPUWorkspaceStmt); !ok {
					c.stop("group all workspaces before routes")
				}
			}
			c.workspaceSize(x.Name, x.Kind == types.GPUCallWorkspaceInt)
			continue
		case *ir.HTTPUseStmt:
			if x.Prefix != nil {
				c.routeText(x.Prefix)
			}
			uses++
			handler = x.HandlerName
		case *ir.HTTPRouteStmt:
			c.routeText(x.Method)
			c.routeText(x.Path)
			routes++
			handler = x.HandlerName
		case *ir.HTTPNotFoundStmt:
			handler = x.HandlerName
		case *ir.HTTPServeStmt:
			if i != len(c.fn.Body)-2 || !expected.same(c.eval(nil, x.Port)) || !integer("0")(x.Workers) && !integer("2")(x.Workers) {
				c.stop("invalid HTTP server setup")
			}
			c.routeText(x.Host)
			listened = true
			continue
		case *ir.HTTPListenStmt:
			if i != len(c.fn.Body)-2 || !expected.same(c.eval(nil, x.Port)) {
				c.stop("listener does not match serving contract")
			}
			listened = true
			continue
		case *ir.ReturnStmt:
			if !listened || i != len(c.fn.Body)-1 || !c.eval(nil, x.Value).same(point(0)) {
				c.stop("expected zero status on listener shutdown")
			}
			continue
		default:
			c.stop("unsupported server setup")
		}
		if c.functions[handler] == nil || c.check(handler).Status != "proven" {
			c.stop("unproven HTTP callback " + handler)
		}
	}
	if !listened || routes == 0 || routes > 128 || uses > 64 {
		c.stop("invalid listener or route count")
	}
}

func (c *checker) routeText(e ir.Expr) {
	lit, ok := e.(*ir.StringLiteral)
	if !ok || lit.Value == "" || strings.ContainsAny(lit.Value, "\r\n\x00") {
		c.stop("expected a static route")
	}
}

const requestLimit = 65536 + 10485760

func (c *checker) request(s scope, e ir.Expr) {
	id, ok := e.(*ir.IdentExpr)
	if !ok || c.roles[c.fn.Name] == 0 || s.find(id.Name) != 0 || len(s) < 2 || s[1].name != "$responded" {
		c.stop("expected the live request parameter")
	}
	if s[1].v.hi != 0 {
		c.stop("request already answered")
	}
}

func (c *checker) response(s scope, request, status, body ir.Expr) {
	c.request(s, request)
	code := c.eval(s, status)
	if code.lo < 100 || code.hi > 599 {
		c.stop("invalid HTTP status")
	}
	if body != nil && c.eval(s, body).hi > 1<<30 {
		c.stop("unbounded response size")
	}
	s[1].v = truth(true)
}

func (c *checker) callbackReturn(s scope, v value) {
	switch c.roles[c.fn.Name] {
	case route, continuation:
		if !s[1].v.same(truth(true)) {
			c.stop("route must answer exactly once")
		}
	case middleware:
		if !v.same(s[1].v) {
			c.stop("middleware must return 0 to continue or 1 after responding")
		}
	}
}

func (c *checker) checkCallback(env scope) scope {
	role := c.roles[c.fn.Name]
	if role == 0 {
		return env
	}
	if (role != route && role != middleware && role != continuation) || len(env) != 1 || c.fn.Params[0].Type != ast.IntType || c.fn.ReturnType != ast.IntType {
		c.stop("invalid HTTP callback")
	}
	return append(env, binding{"$responded", truth(false)})
}
