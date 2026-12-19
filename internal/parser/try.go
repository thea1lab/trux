package parser

import (
	"fmt"

	"github.com/claudioscheer/trux/internal/ast"
	"github.com/claudioscheer/trux/internal/token"
)

// Keep try contextual so existing variables and calls named try still parse.
func (p *Parser) isTry() bool {
	return p.check(token.Ident) && p.current().Lexeme == "try" && p.peek(1).Type == token.Ident && p.peek(1).Pos.Line == p.current().Pos.Line
}

// Lower propagation before name resolution. The ordinary tuple assignment,
// return and defer machinery then applies on both paths.
func (p *Parser) parseStatements() ([]ast.Statement, error) {
	var keyword token.Token
	var bind *ast.LetStmt
	switch {
	case p.isTry():
		keyword = p.advance()
		expr, err := p.parseExpression(0)
		if err != nil {
			return nil, err
		}
		bind = &ast.LetStmt{Start: keyword.Pos, Value: expr}
	case p.check(token.Let):
		stmt, err := p.parseLetStmt(&keyword)
		if err != nil {
			return nil, err
		}
		if keyword.Lexeme == "" {
			return []ast.Statement{stmt}, nil
		}
		bind = stmt.(*ast.LetStmt)
		if len(bind.Bindings) != 1 {
			return nil, p.errorf(keyword, "try binds one success value")
		}
	default:
		stmt, err := p.parseStatement()
		if err != nil {
			return nil, err
		}
		return []ast.Statement{stmt}, nil
	}
	if _, ok := bind.Value.(*ast.CallExpr); !ok {
		return nil, p.errorf(keyword, "try requires a call")
	}
	pos := keyword.Pos
	if p.tryNames == nil {
		p.tryNames = make(map[string]bool)
		for _, tok := range p.tokens {
			if tok.Type == token.Ident {
				p.tryNames[tok.Lexeme] = true
			}
		}
	}
	name := fmt.Sprintf("__trux_try_%d", p.pos)
	for p.tryNames[name] {
		name += "_"
	}
	p.tryNames[name] = true
	if len(bind.Bindings) == 0 {
		bind.Name, bind.NamePos, bind.Type = name, pos, ast.ErrorType
	}
	bind.Bindings = append(bind.Bindings, ast.LetBinding{Pos: pos, Name: name, Type: ast.ErrorType, Synthetic: true})
	condition := &ast.BinaryExpr{Start: pos, Left: &ast.IdentExpr{Start: pos, Name: name}, Operator: "!=", Right: &ast.NilLiteral{Start: pos}}
	var values []ast.Expression
	if p.returnType != ast.ErrorType {
		pair, ok := p.returnType.(*ast.TupleType)
		if !ok || len(pair.Types) != 2 || pair.Types[1] != ast.ErrorType {
			return nil, p.errorf(keyword, "try requires a function returning error or (value, error)")
		}
		t := pair.Types[0]
		var zero ast.Expression
		switch t {
		case ast.BoolType:
			zero = &ast.BoolLiteral{Start: pos}
		case ast.StringType:
			zero = &ast.StringLiteral{Start: pos}
		case ast.IntType:
			zero = &ast.IntLiteral{Start: pos, Value: "0"}
		case ast.FloatType:
			zero = &ast.FloatLiteral{Start: pos, Value: "0.0"}
		default:
			if !ast.IsNumericType(t) {
				return nil, p.errorf(keyword, "try needs a numeric, boolean or string result before error")
			}
			zero = &ast.ConvertExpr{Start: pos, TargetType: t, Value: &ast.IntLiteral{Start: pos, Value: "0"}}
		}
		values = append(values, zero)
	}
	values = append(values, &ast.IdentExpr{Start: pos, Name: name})
	ret := &ast.ReturnStmt{Start: pos, Value: values[0], Values: values}
	guard := &ast.IfStmt{Start: pos, Condition: condition, Then: ast.Block{Start: pos, End: pos, Statements: []ast.Statement{ret}}}
	return []ast.Statement{bind, guard}, nil
}
