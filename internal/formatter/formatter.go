package formatter

import (
	"fmt"
	"strings"

	"github.com/claudioscheer/trux/internal/ast"
	"github.com/claudioscheer/trux/internal/lexer"
	"github.com/claudioscheer/trux/internal/parser"
	"github.com/claudioscheer/trux/internal/token"
)

const indent = "  "

func Format(path string, src string) (string, error) {
	program, err := parser.ParseFile(path, src)
	if err != nil {
		return "", err
	}

	formatted, err := FormatParsed(path, src, program)
	if err != nil {
		return "", err
	}

	if _, err := parser.ParseFile(path, formatted); err != nil {
		return "", fmt.Errorf("formatted source is invalid: %w", err)
	}

	return formatted, nil
}

// FormatParsed reuses the loader's syntax tree for read-only checks.
func FormatParsed(path string, src string, program *ast.Program) (string, error) {
	src, clauses := splitContracts(path, src, program)
	src = strings.ReplaceAll(src, "\r\n", "\n")
	src = strings.ReplaceAll(src, "\r", "\n")

	lines := strings.Split(src, "\n")
	if len(lines) > 0 && lines[len(lines)-1] == "" {
		lines = lines[:len(lines)-1]
	}

	indentLevel := 0
	out := make([]string, 0, len(lines))
	for index, line := range lines {
		code, comment := splitLineComment(line)
		code = strings.TrimSpace(code)
		comment = strings.TrimSpace(comment)

		if code == "" && comment == "" {
			out = append(out, "")
			continue
		}

		leadingClosers := countLeading(code, '}')
		if leadingClosers > indentLevel {
			indentLevel = 0
		} else {
			indentLevel -= leadingClosers
		}

		formattedCode := ""
		if code != "" {
			var err error
			if clauses[index] {
				keyword, rest, _ := strings.Cut(code, " ")
				formattedCode, err = formatCodeLine(path, rest)
				formattedCode = indent + keyword + " " + formattedCode
			} else {
				formattedCode, err = formatCodeLine(path, code)
			}
			if err != nil {
				return "", err
			}
		}

		lineIndent := indentLevel
		if isSwitchClauseLine(formattedCode) && lineIndent > 0 {
			lineIndent--
		}

		var builder strings.Builder
		builder.WriteString(strings.Repeat(indent, lineIndent))
		builder.WriteString(formattedCode)
		if formattedCode != "" && comment != "" {
			builder.WriteByte(' ')
		}
		builder.WriteString(comment)
		out = append(out, builder.String())

		indentLevel += braceDelta(code, leadingClosers)
		if indentLevel < 0 {
			indentLevel = 0
		}
	}

	out = normalizePackageImportSpacing(out)
	return strings.Join(out, "\n") + "\n", nil
}

func normalizePackageImportSpacing(lines []string) []string {
	out := make([]string, 0, len(lines))
	for i := 0; i < len(lines); i++ {
		line := lines[i]
		out = append(out, line)

		switch {
		case isPackageLine(line):
			next := nextNonBlankLine(lines, i+1)
			if next < 0 {
				i = len(lines)
				continue
			}
			out = append(out, "")
			i = next - 1
		case isImportLine(line):
			next := nextNonBlankLine(lines, i+1)
			if next < 0 {
				i = len(lines)
				continue
			}
			if isImportLine(lines[next]) {
				i = next - 1
				continue
			}
			out = append(out, "")
			i = next - 1
		}
	}
	return out
}

func nextNonBlankLine(lines []string, start int) int {
	for i := start; i < len(lines); i++ {
		if strings.TrimSpace(lines[i]) != "" {
			return i
		}
	}
	return -1
}

func isPackageLine(line string) bool {
	return strings.HasPrefix(strings.TrimSpace(line), "package ")
}

func isImportLine(line string) bool {
	return strings.HasPrefix(strings.TrimSpace(line), "import ")
}

func isSwitchClauseLine(code string) bool {
	return strings.HasPrefix(code, "case ") || code == "default:" || strings.HasPrefix(code, "default: ")
}

func splitLineComment(line string) (string, string) {
	inString := false
	escaped := false

	for i := 0; i < len(line)-1; i++ {
		ch := line[i]
		if inString {
			if escaped {
				escaped = false
				continue
			}
			switch ch {
			case '\\':
				escaped = true
			case '"':
				inString = false
			}
			continue
		}

		if ch == '"' {
			inString = true
			continue
		}
		if ch == '/' && line[i+1] == '/' {
			return line[:i], line[i:]
		}
	}

	return line, ""
}

func formatCodeLine(path string, line string) (string, error) {
	tokens := lexer.LexFile(path, line)
	var builder strings.Builder
	var prevprev token.Token
	var prev token.Token
	hasPrev := false

	for i, tok := range tokens {
		if tok.Type == token.EOF {
			break
		}
		if tok.Type == token.Illegal {
			return "", fmt.Errorf("%d:%d: illegal token %q", tok.Pos.Line, tok.Pos.Column, tok.Lexeme)
		}

		if hasPrev && needsSpace(tokens, i, prevprev, prev, tok) {
			builder.WriteByte(' ')
		}
		builder.WriteString(formatLexeme(tok))

		prevprev = prev
		prev = tok
		hasPrev = true
	}

	return builder.String(), nil
}

func needsSpace(tokens []token.Token, index int, prevprev token.Token, prev token.Token, curr token.Token) bool {
	if noSpaceBefore(curr.Type) || noSpaceAfter(prev.Type) {
		return false
	}

	if curr.Type == token.LParen && prev.Type == token.Func && prevprev.Type == token.Ident {
		return false
	}

	if curr.Type == token.LParen && (prev.Type == token.Ident || prev.Type == token.RBracket || isTypeToken(prev.Type)) {
		return false
	}

	if curr.Type == token.RBrace && prev.Type == token.LBrace {
		return false
	}

	if curr.Type == token.RBrace && isCollectionLiteralCloseBrace(tokens, index) {
		return false
	}

	if prev.Type == token.LBrace && isCollectionLiteralOpenBrace(tokens, index-1) {
		return false
	}

	if curr.Type == token.LBracket {
		switch prev.Type {
		case token.List, token.Map, token.RBracket:
			return false
		case token.Ident:
			return prevprev.Type == token.Let || (prevprev.Type != token.Dot && isFunctionParamType(tokens, index))
		case token.String:
			return false
		case token.RParen:
			return isFunctionReturnType(tokens, index)
		default:
			return true
		}
	}

	if prev.Type == token.Colon {
		return !isInsideBrackets(tokens, index-1)
	}

	if prev.Type == token.RBracket && isTypeCloseBracket(tokens, index-1) {
		if isTypeToken(curr.Type) || curr.Type == token.Ident || curr.Type == token.Asterisk || curr.Type == token.Map || curr.Type == token.List || curr.Type == token.LBracket {
			return false
		}
	}

	if isTypeToken(curr.Type) && prev.Type == token.RBracket {
		return false
	}

	if curr.Type == token.LBrace {
		if isFunctionBodyBrace(tokens, index) || prev.Type == token.Struct {
			return true
		}
		if isCollectionLiteralOpenBrace(tokens, index) {
			return false
		}
		return true
	}

	if isPrefixAsterisk(tokens, index-1, prevprev, prev, curr) {
		return false
	}

	if isPrefixOperand(prevprev, prev, curr) {
		return false
	}

	if isOperator(curr.Type) || isOperator(prev.Type) {
		return true
	}

	if prev.Type == token.Comma {
		return true
	}

	return true
}

func isCollectionLiteralCloseBrace(tokens []token.Token, index int) bool {
	lbrace := innermostOpenBrace(tokens, index)
	if lbrace < 0 {
		return false
	}
	return isCollectionLiteralOpenBrace(tokens, lbrace)
}

func isFunctionParamType(tokens []token.Token, index int) bool {
	lparen := innermostOpenParen(tokens, index)
	return isFunctionParamsOpenParen(tokens, lparen)
}

func isFunctionReturnType(tokens []token.Token, index int) bool {
	lparen := matchingOpenParen(tokens, index-1)
	return isFunctionParamsOpenParen(tokens, lparen)
}

func isFunctionBodyBrace(tokens []token.Token, index int) bool {
	for i := 0; i+2 < index; i++ {
		if tokens[i].Type != token.Func || tokens[i+1].Type != token.Ident || tokens[i+2].Type != token.LParen {
			continue
		}

		rparen := matchingCloseParen(tokens, i+2, index)
		if rparen < 0 {
			return false
		}
		for j := rparen + 1; j < index; j++ {
			if tokens[j].Type == token.LBrace {
				return false
			}
		}
		return true
	}
	return false
}

func innermostOpenParen(tokens []token.Token, before int) int {
	depth := 0
	for i := before - 1; i >= 0; i-- {
		switch tokens[i].Type {
		case token.RParen:
			depth++
		case token.LParen:
			if depth == 0 {
				return i
			}
			depth--
		}
	}
	return -1
}

func innermostOpenBrace(tokens []token.Token, before int) int {
	depth := 0
	for i := before - 1; i >= 0; i-- {
		switch tokens[i].Type {
		case token.RBrace:
			depth++
		case token.LBrace:
			if depth == 0 {
				return i
			}
			depth--
		}
	}
	return -1
}

func isInsideBrackets(tokens []token.Token, before int) bool {
	bracketDepth := 0
	braceDepth := 0
	for i := before; i >= 0; i-- {
		switch tokens[i].Type {
		case token.RBracket:
			bracketDepth++
		case token.LBracket:
			if bracketDepth == 0 {
				return braceDepth == 0
			}
			bracketDepth--
		case token.RBrace:
			braceDepth++
		case token.LBrace:
			if braceDepth == 0 {
				return false
			}
			braceDepth--
		}
	}
	return false
}

func matchingOpenBracket(tokens []token.Token, rbracket int) int {
	if rbracket < 0 || rbracket >= len(tokens) || tokens[rbracket].Type != token.RBracket {
		return -1
	}
	depth := 0
	for i := rbracket; i >= 0; i-- {
		switch tokens[i].Type {
		case token.RBracket:
			depth++
		case token.LBracket:
			depth--
			if depth == 0 {
				return i
			}
		}
	}
	return -1
}

func isTypeCloseBracket(tokens []token.Token, rbracket int) bool {
	lbracket := matchingOpenBracket(tokens, rbracket)
	if lbracket < 0 {
		return false
	}
	if lbracket == 0 || lbracket+1 == rbracket {
		return true
	}
	switch tokens[lbracket-1].Type {
	case token.RBracket:
		return isTypeCloseBracket(tokens, lbracket-1)
	case token.Map, token.List, token.Asterisk:
		return true
	case token.Ident:
		// A fixed array type has one integer literal between its brackets.
		if rbracket != lbracket+2 || tokens[lbracket+1].Type != token.Int {
			return false
		}
		if paren := innermostOpenParen(tokens, lbracket); paren >= 0 {
			return isFunctionParamsOpenParen(tokens, paren)
		}
		if lbracket >= 2 {
			switch tokens[lbracket-2].Type {
			case token.Let, token.Comma, token.LParen, token.Mut:
				return true
			}
		}
		return !lineHasAssignToken(tokens) && tokens[0].Type == token.Ident
	case token.RParen:
		return isFunctionReturnType(tokens, lbracket)
	default:
		return false
	}
}

func lineHasToken(tokens []token.Token, typ token.Type) bool {
	for _, tok := range tokens {
		if tok.Type == typ {
			return true
		}
	}
	return false
}

func lineHasAssignToken(tokens []token.Token) bool {
	for _, tok := range tokens {
		if token.IsAssignment(tok.Type) {
			return true
		}
	}
	return false
}

func isCollectionLiteralOpenBrace(tokens []token.Token, lbrace int) bool {
	if lbrace < 1 {
		return false
	}
	if isFunctionBodyBrace(tokens, lbrace) || tokens[lbrace-1].Type == token.Struct || tokens[lbrace-1].Type == token.Enum {
		return false
	}
	if lbrace+2 < len(tokens) && tokens[lbrace+1].Type == token.Ident && tokens[lbrace+2].Type == token.Colon {
		return true
	}
	switch prev := tokens[lbrace-1]; prev.Type {
	case token.RBracket:
		return true
	case token.IntType, token.Int64Type, token.Int32Type, token.Uint8Type, token.Uint32Type,
		token.FloatType, token.Float64Type, token.Float32Type, token.StringType, token.BoolType, token.ErrorType:
		return lbrace >= 2 && (tokens[lbrace-2].Type == token.RBracket || tokens[lbrace-2].Type == token.Asterisk)
	case token.Ident:
		if lbrace >= 2 && (tokens[lbrace-2].Type == token.RBracket || tokens[lbrace-2].Type == token.Asterisk || tokens[lbrace-2].Type == token.Dot) {
			return true
		}
		if tokens[0].Type != token.If && tokens[0].Type != token.For && tokens[0].Type != token.Else && tokens[0].Type != token.Switch {
			return true
		}
		if lbrace+1 < len(tokens) && tokens[lbrace+1].Type == token.RBrace && lbrace+2 < len(tokens) && tokens[lbrace+2].Type != token.EOF {
			return true
		}
		return false
	default:
		return false
	}
}

func matchingOpenParen(tokens []token.Token, rparen int) int {
	if rparen < 0 || rparen >= len(tokens) || tokens[rparen].Type != token.RParen {
		return -1
	}

	depth := 0
	for i := rparen; i >= 0; i-- {
		switch tokens[i].Type {
		case token.RParen:
			depth++
		case token.LParen:
			depth--
			if depth == 0 {
				return i
			}
		}
	}
	return -1
}

func matchingCloseParen(tokens []token.Token, lparen int, before int) int {
	if lparen < 0 || lparen >= len(tokens) || tokens[lparen].Type != token.LParen {
		return -1
	}

	depth := 0
	for i := lparen; i < before; i++ {
		switch tokens[i].Type {
		case token.LParen:
			depth++
		case token.RParen:
			depth--
			if depth == 0 {
				return i
			}
		}
	}
	return -1
}

func isFunctionParamsOpenParen(tokens []token.Token, lparen int) bool {
	if lparen >= 1 && tokens[lparen-1].Type == token.RBracket {
		lparen = matchingOpenBracket(tokens, lparen-1)
	}
	if lparen>=2 && tokens[lparen-1].Type==token.Ident && tokens[lparen-2].Type==token.RParen {
		receiver:=matchingOpenParen(tokens,lparen-2)
		return receiver>0 && tokens[receiver-1].Type==token.Func
	}
	return lparen >= 2 && tokens[lparen-1].Type == token.Ident && tokens[lparen-2].Type == token.Func
}

func noSpaceBefore(typ token.Type) bool {
	switch typ {
	case token.RParen, token.RBracket, token.Comma, token.Colon, token.Dot, token.Semicolon:
		return true
	default:
		return false
	}
}

func noSpaceAfter(typ token.Type) bool {
	switch typ {
	case token.LParen, token.LBracket, token.Dot:
		return true
	default:
		return false
	}
}

func isPrefixAsterisk(tokens []token.Token, asteriskIdx int, prevprev token.Token, prev token.Token, curr token.Token) bool {
	if prev.Type != token.Asterisk {
		return false
	}
	if token.IsAssignment(prevprev.Type) {
		return true
	}
	switch prevprev.Type {
	case token.RBracket:
		return isTypeCloseBracket(tokens, asteriskIdx-1)
	case "", token.LParen, token.LBrace, token.LBracket, token.Comma, token.Colon, token.Semicolon,
		token.Return, token.If, token.For, token.Else, token.Switch, token.Case,
		token.Equal, token.NotEqual, token.Less, token.LessEqual, token.Greater, token.GreaterEqual,
		token.Plus, token.Minus, token.Asterisk, token.Slash, token.Percent, token.And, token.Or, token.Not,
		token.Ampersand, token.Pipe, token.Caret, token.Tilde, token.Shl, token.Shr, token.In:
		return true
	case token.RParen:
		return isFunctionReturnType(tokens, asteriskIdx)
	case token.Ident:
		if asteriskIdx >= 2 {
			switch tokens[asteriskIdx-2].Type {
			case token.Let, token.Comma, token.LParen, token.Mut, token.LBrace, token.Semicolon:
				return true
			}
		}
		return !lineHasAssignToken(tokens) && tokens[0].Type == token.Ident
	default:
		return false
	}
}

func isPrefixOperand(prevprev token.Token, prev token.Token, curr token.Token) bool {
	if prev.Type != token.Minus && prev.Type != token.Not && prev.Type != token.Ampersand && prev.Type != token.Tilde {
		return false
	}
	if !isTypeToken(curr.Type) {
		switch curr.Type {
		case token.Ident, token.Int, token.Float, token.True, token.False, token.LParen, token.Minus, token.Not, token.Tilde, token.Asterisk, token.Ampersand:
		default:
			return false
		}
	}
	if token.IsAssignment(prevprev.Type) {
		return true
	}
	switch prevprev.Type {
	case "", token.LParen, token.LBrace, token.Comma, token.Colon, token.Semicolon, token.Return,
		token.Equal, token.NotEqual, token.Less, token.LessEqual, token.Greater, token.GreaterEqual,
		token.Plus, token.Minus, token.Asterisk, token.Slash, token.Percent, token.And, token.Or, token.Not,
		token.Ampersand, token.Pipe, token.Caret, token.Tilde, token.Shl, token.Shr,
		token.In, token.LBracket, token.If, token.For, token.Else, token.Switch, token.Case:
		return true
	default:
		return false
	}
}

func isOperator(typ token.Type) bool {
	if token.IsAssignment(typ) {
		return true
	}
	switch typ {
	case token.Equal, token.NotEqual, token.Not, token.Less, token.LessEqual, token.Greater, token.GreaterEqual,
		token.Plus, token.Minus, token.Asterisk, token.Slash, token.Percent, token.And, token.Or,
		token.Ampersand, token.Pipe, token.Caret, token.Shl, token.Shr, token.In:
		return true
	default:
		return false
	}
}

func isTypeToken(typ token.Type) bool {
	switch typ {
	case token.IntType, token.Int64Type, token.Int32Type, token.Uint8Type, token.Uint32Type,
		token.FloatType, token.Float64Type, token.Float32Type, token.StringType, token.BoolType, token.ErrorType:
		return true
	default:
		return false
	}
}

func formatLexeme(tok token.Token) string {
	if tok.Type == token.String {
		return quoteString(tok.Lexeme)
	}
	return tok.Lexeme
}

func quoteString(value string) string {
	var builder strings.Builder
	builder.WriteByte('"')
	// Preserve raw bytes. Only emit escapes that the Trux lexer accepts.
	for i := 0; i < len(value); i++ {
		switch value[i] {
		case '"':
			builder.WriteString(`\"`)
		case '\\':
			builder.WriteString(`\\`)
		case '\n':
			builder.WriteString(`\n`)
		case '\t':
			builder.WriteString(`\t`)
		default:
			builder.WriteByte(value[i])
		}
	}
	builder.WriteByte('"')
	return builder.String()
}

func countLeading(text string, ch rune) int {
	count := 0
	for _, r := range text {
		if r != ch {
			return count
		}
		count++
	}
	return count
}

func braceDelta(code string, leadingClosers int) int {
	open := 0
	close := 0
	inString := false
	escaped := false

	for _, r := range code {
		if inString {
			if escaped {
				escaped = false
				continue
			}
			switch r {
			case '\\':
				escaped = true
			case '"':
				inString = false
			}
			continue
		}

		switch r {
		case '"':
			inString = true
		case '{':
			open++
		case '}':
			close++
		}
	}

	close -= leadingClosers
	if close < 0 {
		close = 0
	}

	return open - close
}

// Split only at parsed clause and body boundaries. Preserve intervening
// comments and avoid treating contextual keywords in the body as clauses.
func splitContracts(path, src string, program *ast.Program) (string, map[int]bool) {
	var out strings.Builder
	var clauses map[int]bool
	offset, line := 0, 0
	boundary := func(end int) {
		part := src[offset:end]
		out.WriteString(part)
		line += strings.Count(part, "\n")
		if strings.TrimSpace(part[strings.LastIndexByte(part, '\n')+1:]) != "" {
			out.WriteByte('\n')
			line++
		}
		offset = end
	}
	var block func(ast.Block, []ast.Contract)
	block = func(body ast.Block, contracts []ast.Contract) {
		if len(contracts) > 0 && !contracts[0].Synthetic {
			if clauses == nil {
				clauses = make(map[int]bool)
			}
			for _, clause := range contracts {
				boundary(clause.Pos.Offset)
				clauses[line] = true
				out.WriteString(clause.Kind + " ")
				offset += len(clause.Kind)
			}
			boundary(body.Start.Offset)
			out.WriteByte('{')
			offset++
			rest, _, _ := strings.Cut(src[offset:], "\n")
			if code, _ := splitLineComment(rest); strings.TrimSpace(code) != "" {
				out.WriteByte('\n')
				line++
			}
		}
		for _, stmt := range body.Statements {
			switch t := stmt.(type) {
			case *ast.ForStmt:
				block(t.Body, t.Contracts)
			case *ast.ForRangeStmt:
				block(t.Body, nil)
			case *ast.IfStmt:
				block(t.Then, nil)
				if t.Else != nil {
					block(*t.Else, nil)
				}
			case *ast.SwitchStmt:
				for _, sc := range t.Cases {
					block(sc.Body, nil)
				}
			}
		}
		if len(contracts) > 0 && !contracts[0].Synthetic {
			boundary(body.End.Offset)
		}
	}
	for _, fn := range program.Functions {
		if fn.Pos.File == path {
			block(fn.Body, fn.Contracts)
		}
	}
	if clauses == nil {
		return src, nil
	}
	out.WriteString(src[offset:])
	return out.String(), clauses
}
