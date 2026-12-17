package main

import (
	"fmt"
	"strings"
	"unicode"
	"unicode/utf8"
)

// Compact the runtime and bootstrap, keeping literals and ASI-sensitive newlines.
// The Brotli decoder is already minified and does not pass through this lexer.
func minifyJS(source string) (string, error) {
	var out strings.Builder
	// Keep the Go runtime's copyright and license notice in a compact banner.
	if strings.HasPrefix(source, "// Copyright") {
		var notice []string
		for strings.HasPrefix(source, "//") {
			line, rest, _ := strings.Cut(source, "\n")
			notice = append(notice, strings.TrimSpace(line[2:]))
			source = rest
		}
		out.WriteString("/*! " + strings.Join(notice, " ") + " */")
	}
	s := jsLexer{source: source, regex: true}
	previous := ""
	previousEnd := 0
	for {
		token, newline, err := s.next()
		if err != nil {
			return "", err
		}
		if token == "" {
			return out.String(), nil
		}
		if previous != "" && s.pos-len(token) > previousEnd {
			if newline && jsNeedsNewline(previous, token) {
				// A semicolon also works after blocks and between class methods.
				if previous == "}" && jsWord(token[0]) && token != "while" && token != "in" && token != "of" && token != "instanceof" {
					out.WriteByte(';')
				} else {
					out.WriteByte('\n')
				}
			} else if jsNeedsSpace(previous, token) {
				out.WriteByte(' ')
			}
		}
		out.WriteString(token)
		previous = token
		previousEnd = s.pos
	}
}

func jsNeedsNewline(a, b string) bool {
	if a == "}" && (b == "else" || b == "catch" || b == "finally") {
		return false
	}
	// These keywords and postfix operators have line terminator restrictions.
	switch a {
	case "return", "break", "continue", "yield", "async", "++", "--":
		return true
	}
	x, y := a[len(a)-1], b[0]
	canEnd := jsWord(x) || strings.ContainsRune("})]'\"`", rune(x))
	canStart := jsWord(y) || strings.ContainsRune("{[('\"`+-/#", rune(y))
	return canEnd && canStart
}

func jsNeedsSpace(a, b string) bool {
	x, y := a[len(a)-1], b[0]
	if jsWord(x) && jsWord(y) || x >= '0' && x <= '9' && y == '.' {
		return true
	}
	// Do not join separate operators or introduce a comment.
	pair := string([]byte{x, y})
	return strings.Contains(" ++ -- // /* == != <= >= << >> && || ** ?? ?. += -= *= /= %= &= |= ^= => ", " "+pair+" ") ||
		x == '<' && b == "!" || x == '!' && b == "--" || a == "--" && y == '>'
}

func jsWord(c byte) bool {
	return c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' ||
		c >= '0' && c <= '9' || c == '_' || c == '$' || c == '\\' || c >= utf8.RuneSelf
}

type jsLexer struct {
	source   string
	pos      int
	previous string
	regex    bool
	parens   []bool
}

func (s *jsLexer) next() (string, bool, error) {
	newline := false
	for s.pos < len(s.source) {
		r, n := utf8.DecodeRuneInString(s.source[s.pos:])
		if unicode.IsSpace(r) || r == '\uFEFF' {
			newline = newline || r == '\n' || r == '\r' || r == '\u2028' || r == '\u2029'
			s.pos += n
			continue
		}
		if strings.HasPrefix(s.source[s.pos:], "//") {
			s.pos += 2
			for s.pos < len(s.source) {
				r, n = utf8.DecodeRuneInString(s.source[s.pos:])
				if r == '\n' || r == '\r' || r == '\u2028' || r == '\u2029' {
					break
				}
				s.pos += n
			}
			continue
		}
		if strings.HasPrefix(s.source[s.pos:], "/*") {
			end := strings.Index(s.source[s.pos+2:], "*/")
			if end < 0 {
				return "", false, fmt.Errorf("unterminated JavaScript comment at byte %d", s.pos)
			}
			end += s.pos + 4
			newline = newline || strings.ContainsAny(s.source[s.pos:end], "\r\n\u2028\u2029")
			s.pos = end
			continue
		}
		break
	}
	if s.pos == len(s.source) {
		return "", newline, nil
	}
	start := s.pos
	c := s.source[s.pos]
	literal := false
	s.pos++
	switch {
	case c == '\'' || c == '"' || c == '`':
		literal = true
		if err := s.quoted(c); err != nil {
			return "", false, err
		}
	case c == '/' && s.regex:
		literal = true
		if err := s.regexp(); err != nil {
			return "", false, err
		}
	case jsWord(c):
		s.pos = start
		for s.pos < len(s.source) && jsWord(s.source[s.pos]) {
			r, n := utf8.DecodeRuneInString(s.source[s.pos:])
			if unicode.IsSpace(r) || r == '\uFEFF' {
				break
			}
			s.pos += n
		}
	default:
		for _, op := range []string{">>>=", "===", "!==", ">>>", "**=", "<<=", ">>=", "&&=", "||=", "??=", "=>", "==", "!=", "<=", ">=", "++", "--", "&&", "||", "??", "?.", "**", "<<", ">>", "+=", "-=", "*=", "/=", "%=", "&=", "|=", "^=", "..."} {
			if strings.HasPrefix(s.source[start:], op) {
				s.pos = start + len(op)
				break
			}
		}
	}
	token := s.source[start:s.pos]
	switch token {
	case "(":
		control := s.previous == "if" || s.previous == "while" || s.previous == "for" ||
			s.previous == "with" || s.previous == "switch" || s.previous == "catch"
		s.parens = append(s.parens, control)
		s.regex = true
	case ")":
		s.regex = false
		if n := len(s.parens); n > 0 {
			s.regex = s.parens[n-1]
			s.parens = s.parens[:n-1]
		}
	case "]", "}", "++", "--":
		s.regex = false
	default:
		s.regex = !literal && !jsWord(c)
		switch token {
		case "return", "throw", "case", "delete", "void", "typeof", "yield", "await", "in", "instanceof", "else", "do":
			s.regex = true
		}
	}
	s.previous = token
	return token, newline, nil
}

func (s *jsLexer) quoted(quote byte) error {
	for s.pos < len(s.source) {
		c := s.source[s.pos]
		s.pos++
		if c == '\\' {
			if s.pos < len(s.source) {
				s.pos++
			}
		} else if c == quote {
			return nil
		} else if c == '$' && quote == '`' && s.pos < len(s.source) && s.source[s.pos] == '{' {
			// Copy interpolation expressions verbatim, including nested templates.
			inner := jsLexer{source: s.source, pos: s.pos + 1, regex: true}
			for depth := 1; depth > 0; {
				token, _, err := inner.next()
				if err != nil {
					return err
				}
				switch token {
				case "":
					return fmt.Errorf("unterminated JavaScript interpolation at byte %d", s.pos)
				case "{":
					depth++
				case "}":
					depth--
				}
			}
			s.pos = inner.pos
		}
	}
	return fmt.Errorf("unterminated JavaScript string at byte %d", s.pos)
}

func (s *jsLexer) regexp() error {
	class := false
	for s.pos < len(s.source) {
		c := s.source[s.pos]
		s.pos++
		switch c {
		case '\\':
			if s.pos < len(s.source) {
				s.pos++
			}
		case '[':
			class = true
		case ']':
			class = false
		case '/':
			if !class {
				for s.pos < len(s.source) && jsWord(s.source[s.pos]) {
					s.pos++
				}
				return nil
			}
		case '\r', '\n':
			return fmt.Errorf("unterminated JavaScript regexp at byte %d", s.pos)
		}
	}
	return fmt.Errorf("unterminated JavaScript regexp at byte %d", s.pos)
}
