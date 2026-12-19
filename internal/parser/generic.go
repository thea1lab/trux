package parser

import (
	"github.com/claudioscheer/trux/internal/ast"
	"github.com/claudioscheer/trux/internal/token"
)

// A bracketed postfix remains an index or slice unless the matching
// closing bracket is immediately followed by a call.
func (p *Parser) typeArgumentList() bool {
	depth := 0
	for i := p.pos; i < len(p.tokens); i++ {
		switch p.tokens[i].Type {
		case token.LBracket:
			depth++
		case token.RBracket:
			depth--
			if depth == 0 {
				return i+1 < len(p.tokens) && p.tokens[i+1].Type == token.LParen
			}
		}
	}
	return false
}

func (p *Parser) genericCall(name token.Token, pkg string) (ast.Expression, error) {
	p.advance()
	var types []ast.Type
	for {
		typ, err := p.parseType()
		if err != nil {
			return nil, err
		}
		types = append(types, typ)
		if !p.match(token.Comma) {
			break
		}
	}
	if _, err := p.expect(token.RBracket); err != nil {
		return nil, err
	}
	if _, err := p.expect(token.LParen); err != nil {
		return nil, err
	}
	args, err := p.parseArguments()
	if err != nil {
		return nil, err
	}
	if _, err := p.expect(token.RParen); err != nil {
		return nil, err
	}
	return &ast.CallExpr{Start: name.Pos, Package: pkg, Callee: name.Lexeme, TypeArgs: types, Args: args}, nil
}
