// Package hcl reads Terraform's native HCL syntax without a library (plan 3.10): tokens, then blocks and attributes,
// with every expression kept as its tokens. Anything it can't read with certainty is an error, so pin-check fails
// closed. The readers then ask an expression whether it is a literal: one quoted string with no template, a list of
// them, or an object of them.
package hcl

import (
	"fmt"
	"strconv"
	"strings"
)

// Kind is a token kind.
type Kind int

// The token kinds.
const (
	EOF Kind = iota
	Newline
	Ident
	Number
	String  // a quoted string
	Heredoc // a heredoc, <<ID or <<-ID
	Punct
)

// Token is one token. For a String, Text is the decoded value; for a Heredoc it is empty.
type Token struct {
	Kind Kind
	Text string
	Line int
	// Template is set for a String or Heredoc holding a ${ } interpolation or a %{ } directive.
	Template bool
}

// Error is why a file can't be read, at its line.
type Error struct {
	Line int
	Why  string
}

func (e *Error) Error() string { return fmt.Sprintf("line %d: %s", e.Line, e.Why) }

// failure carries an *Error from deep in the lexer or parser up to Parse, which recovers it.
type failure struct{ err *Error }

func fail(line int, format string, args ...any) {
	panic(failure{&Error{Line: line, Why: fmt.Sprintf(format, args...)}})
}

type lexer struct {
	src  string
	pos  int
	line int
}

func (l *lexer) has(prefix string) bool { return strings.HasPrefix(l.src[l.pos:], prefix) }

func isLetter(c byte) bool { return c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c == '_' }
func isDigit(c byte) bool  { return c >= '0' && c <= '9' }

// The operators of more than one character, then those of one.
var (
	punct3 = []string{"..."}
	punct2 = []string{"==", "!=", "<=", ">=", "&&", "||", "=>"}
	punct1 = "{}[]()=,.:?!+-*/%<>~"
)

// next returns the next token. A # or // comment runs to the end of its line, whose newline is still a token, so
// the comment ends an attribute as HCL's does; a /* */ comment is no token at all, newlines inside it included.
func (l *lexer) next() Token {
	for l.pos < len(l.src) {
		c := l.src[l.pos]
		switch {
		case c == ' ' || c == '\t':
			l.pos++
		case c == '\n':
			l.pos++
			l.line++
			return Token{Kind: Newline, Line: l.line - 1}
		case c == '#' || l.has("//"):
			for l.pos < len(l.src) && l.src[l.pos] != '\n' {
				l.pos++
			}
		case l.has("/*"):
			end := strings.Index(l.src[l.pos+2:], "*/")
			if end < 0 {
				fail(l.line, "a /* comment that doesn't close")
			}
			body := l.src[l.pos : l.pos+2+end+2]
			l.line += strings.Count(body, "\n")
			l.pos += len(body)
		case c == '"':
			return l.quoted()
		case l.has("<<"):
			return l.heredoc()
		case isLetter(c):
			start := l.pos
			for l.pos < len(l.src) && (isLetter(l.src[l.pos]) || isDigit(l.src[l.pos]) || l.src[l.pos] == '-') {
				l.pos++
			}
			return Token{Kind: Ident, Text: l.src[start:l.pos], Line: l.line}
		case isDigit(c):
			return l.number()
		default:
			for _, set := range [][]string{punct3, punct2} {
				for _, p := range set {
					if l.has(p) {
						l.pos += len(p)
						return Token{Kind: Punct, Text: p, Line: l.line}
					}
				}
			}
			if strings.IndexByte(punct1, c) < 0 {
				fail(l.line, "the character %q", rune(c))
			}
			l.pos++
			return Token{Kind: Punct, Text: string(c), Line: l.line}
		}
	}
	return Token{Kind: EOF, Line: l.line}
}

// number reads digits, an optional fraction and an optional exponent.
func (l *lexer) number() Token {
	start := l.pos
	digits := func() {
		for l.pos < len(l.src) && isDigit(l.src[l.pos]) {
			l.pos++
		}
	}
	digits()
	if l.pos+1 < len(l.src) && l.src[l.pos] == '.' && isDigit(l.src[l.pos+1]) {
		l.pos++
		digits()
	}
	if l.pos < len(l.src) && (l.src[l.pos] == 'e' || l.src[l.pos] == 'E') {
		l.pos++
		if l.pos < len(l.src) && (l.src[l.pos] == '+' || l.src[l.pos] == '-') {
			l.pos++
		}
		if l.pos >= len(l.src) || !isDigit(l.src[l.pos]) {
			fail(l.line, "a number without exponent digits")
		}
		digits()
	}
	return Token{Kind: Number, Text: l.src[start:l.pos], Line: l.line}
}

// quoted reads a quoted string: \ escapes, $${ and %%{ for a literal ${ and %{, and ${ } and %{ } templates, which
// may hold any expression, nested strings included. A newline outside a template ends nothing: it is an error, as
// in HCL.
func (l *lexer) quoted() Token {
	t := Token{Kind: String, Line: l.line}
	l.pos++
	var b strings.Builder
	for {
		if l.pos >= len(l.src) {
			fail(t.Line, "a quoted string that doesn't close")
		}
		c := l.src[l.pos]
		switch {
		case c == '"':
			l.pos++
			t.Text = b.String()
			return t
		case c == '\n':
			fail(l.line, "a quoted string that doesn't close on its line")
		case c == '\\':
			b.WriteString(l.escape())
		case l.has("$${") || l.has("%%{"):
			b.WriteString(l.src[l.pos+1 : l.pos+3])
			l.pos += 3
		case l.has("${") || l.has("%{"):
			t.Template = true
			l.pos += 2
			l.template()
		default:
			b.WriteByte(c)
			l.pos++
		}
	}
}

// escape decodes one of HCL's escapes: \n, \r, \t, \", \\, \uNNNN and \UNNNNNNNN.
func (l *lexer) escape() string {
	if l.pos+1 >= len(l.src) {
		fail(l.line, "a quoted string that doesn't close")
	}
	c := l.src[l.pos+1]
	l.pos += 2
	switch c {
	case 'n':
		return "\n"
	case 'r':
		return "\r"
	case 't':
		return "\t"
	case '"':
		return `"`
	case '\\':
		return `\`
	case 'u', 'U':
		n := 4
		if c == 'U' {
			n = 8
		}
		if l.pos+n > len(l.src) {
			fail(l.line, "a \\%c escape without %d hex digits", c, n)
		}
		v, err := strconv.ParseUint(l.src[l.pos:l.pos+n], 16, 32)
		if err != nil || v > 0x10FFFF {
			fail(l.line, "a \\%c escape without %d hex digits", c, n)
		}
		l.pos += n
		return string(rune(v))
	}
	fail(l.line, "the escape \\%c, which HCL doesn't define", c)
	return ""
}

// template reads the inside of a ${ } or %{ }, after its opening, up to and including the } that closes it.
func (l *lexer) template() {
	start, depth := l.line, 0
	for {
		t := l.next()
		switch {
		case t.Kind == EOF:
			fail(start, "a template that doesn't close")
		case t.Kind == Punct && t.Text == "{":
			depth++
		case t.Kind == Punct && t.Text == "}":
			if depth == 0 {
				return
			}
			depth--
		}
	}
}

// heredoc reads <<ID or <<-ID, a newline, and the lines up to one that, without its surrounding white space, is ID,
// as HCL ends a heredoc. A template inside may span lines, and a line that starts inside one can't end it. The
// newline after the closing ID is left as its own token.
func (l *lexer) heredoc() Token {
	t := Token{Kind: Heredoc, Line: l.line}
	l.pos += 2
	if l.has("-") {
		l.pos++
	}
	start := l.pos
	if l.pos < len(l.src) && isLetter(l.src[l.pos]) {
		for l.pos < len(l.src) && (isLetter(l.src[l.pos]) || isDigit(l.src[l.pos]) || l.src[l.pos] == '-') {
			l.pos++
		}
	}
	marker := l.src[start:l.pos]
	if marker == "" || l.pos >= len(l.src) || l.src[l.pos] != '\n' {
		fail(t.Line, "<< that doesn't start a heredoc: <<ID or <<-ID and a newline")
	}
	l.pos++
	l.line++
	lineStart := true
	for {
		if l.pos >= len(l.src) {
			fail(t.Line, "a heredoc without its closing %s line", marker)
		}
		if lineStart {
			end := strings.IndexByte(l.src[l.pos:], '\n')
			if end >= 0 && strings.TrimSpace(l.src[l.pos:l.pos+end]) == marker {
				l.pos += end
				return t
			}
		}
		lineStart = false
		switch {
		case l.src[l.pos] == '\n':
			l.pos++
			l.line++
			lineStart = true
		case l.has("$${") || l.has("%%{"):
			l.pos += 3
		case l.has("${") || l.has("%{"):
			t.Template = true
			l.pos += 2
			l.template()
		default:
			l.pos++
		}
	}
}
