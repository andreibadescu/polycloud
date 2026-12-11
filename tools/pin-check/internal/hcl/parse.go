package hcl

// Expr is an attribute's expression, as its tokens: newlines inside brackets included, the one that ends it not.
type Expr struct {
	Toks []Token
	Line int
}

// Item is an attribute (name = expression) or, when Block is set, a block (type, labels and a body).
type Item struct {
	Name  string
	Line  int
	Block bool

	Expr Expr // an attribute's

	Labels []string // a block's
	Body   *Body
}

// Body is the attributes and blocks of a file or of a block, in order.
type Body struct {
	Items []Item
}

// Parse reads a file's structure. An error names the first line it can't read.
func Parse(src string) (body *Body, err *Error) {
	defer func() {
		if r := recover(); r != nil {
			f, ok := r.(failure)
			if !ok {
				panic(r)
			}
			body, err = nil, f.err
		}
	}()
	l := &lexer{src: src, line: 1}
	var toks []Token
	for {
		t := l.next()
		toks = append(toks, t)
		if t.Kind == EOF {
			break
		}
	}
	p := &parser{toks: toks}
	return p.body(false), nil
}

type parser struct {
	toks []Token
	pos  int
}

func (p *parser) peek() Token { return p.toks[p.pos] }

func (p *parser) isPunct(text string) bool {
	t := p.peek()
	return t.Kind == Punct && t.Text == text
}

func (p *parser) expect(text, what string) {
	if !p.isPunct(text) {
		fail(p.peek().Line, "%s", what)
	}
	p.pos++
}

// end requires what HCL requires after an attribute or a block: a newline, or the end of the file.
func (p *parser) end(what string) {
	switch p.peek().Kind {
	case Newline:
		p.pos++
	case EOF:
	default:
		fail(p.peek().Line, "no newline after %s", what)
	}
}

// body reads attributes and blocks up to the end of the file or, in a block, up to the } that closes it, which it
// leaves for the caller.
func (p *parser) body(inBlock bool) *Body {
	b := &Body{}
	for {
		t := p.peek()
		switch {
		case t.Kind == Newline:
			p.pos++
			continue
		case t.Kind == EOF:
			if inBlock {
				fail(t.Line, "a block that doesn't close")
			}
			return b
		case t.Kind == Punct && t.Text == "}":
			if !inBlock {
				fail(t.Line, "a } outside any block")
			}
			return b
		case t.Kind != Ident:
			fail(t.Line, "neither an attribute nor a block")
		}
		p.pos++
		it := Item{Name: t.Text, Line: t.Line}
		if p.isPunct("=") {
			p.pos++
			it.Expr = p.expr()
			p.end("an attribute")
			b.Items = append(b.Items, it)
			continue
		}
		it.Block = true
		for {
			l := p.peek()
			if l.Kind == Ident || (l.Kind == String && !l.Template) {
				it.Labels = append(it.Labels, l.Text)
				p.pos++
				continue
			}
			break
		}
		p.expect("{", "neither an attribute nor a block: a block is <type> [\"<label>\"...] {")
		if p.peek().Kind == Newline {
			it.Body = p.body(true)
		} else {
			// A block on one line holds nothing or a single attribute.
			it.Body = &Body{}
			if a := p.peek(); a.Kind == Ident {
				p.pos++
				p.expect("=", "a block on one line holds at most one attribute")
				it.Body.Items = append(it.Body.Items, Item{Name: a.Text, Line: a.Line, Expr: p.expr()})
			}
		}
		p.expect("}", "a block that doesn't close where pin-check expects")
		p.end("a block")
		b.Items = append(b.Items, it)
	}
}

// expr reads an expression: tokens up to a newline outside brackets, parentheses and braces (templates are inside
// their string or heredoc token), the end of the file, or a closing bracket it didn't open.
func (p *parser) expr() Expr {
	start := p.pos
	var open []string
	closer := map[string]string{"(": ")", "[": "]", "{": "}"}
loop:
	for {
		t := p.peek()
		switch {
		case t.Kind == EOF:
			if len(open) > 0 {
				fail(p.toks[start].Line, "a bracket that doesn't close")
			}
			break loop
		case t.Kind == Newline && len(open) == 0:
			break loop
		case t.Kind == Punct && t.Text == "," && len(open) == 0:
			fail(t.Line, "a comma outside brackets")
		case t.Kind == Punct && closer[t.Text] != "":
			open = append(open, closer[t.Text])
		case t.Kind == Punct && (t.Text == ")" || t.Text == "]" || t.Text == "}"):
			if len(open) == 0 {
				break loop
			}
			if open[len(open)-1] != t.Text {
				fail(t.Line, "brackets that don't match")
			}
			open = open[:len(open)-1]
		}
		p.pos++
	}
	if p.pos == start {
		fail(p.peek().Line, "an attribute without a value")
	}
	return Expr{Toks: p.toks[start:p.pos], Line: p.toks[start].Line}
}

// Literal returns the value of one quoted string with no template, and whether the expression is one.
func (e Expr) Literal() (string, bool) {
	if len(e.Toks) == 1 && e.Toks[0].Kind == String && !e.Toks[0].Template {
		return e.Toks[0].Text, true
	}
	return "", false
}

// List returns the values of a list of literals, [ "a", "b" ] with an optional trailing comma, and whether the
// expression is one.
func (e Expr) List() ([]string, bool) {
	t := e.Toks
	if len(t) < 2 || !punct(t[0], "[") || !punct(t[len(t)-1], "]") {
		return nil, false
	}
	var out []string
	i, last := 1, len(t)-1
	skip := func() {
		for i < last && t[i].Kind == Newline {
			i++
		}
	}
	for skip(); i < last; skip() {
		if t[i].Kind != String || t[i].Template {
			return nil, false
		}
		out = append(out, t[i].Text)
		i++
		skip()
		if i < last {
			if !punct(t[i], ",") {
				return nil, false
			}
			i++
		}
	}
	return out, true
}

// ObjectItem is one item of an object: its key and value.
type ObjectItem struct {
	Key   string
	Line  int
	Value Expr
}

// Object returns the items of an object, { key = value, ... } with = or : and items separated by commas or
// newlines, each key a name or a quoted string with no template, and whether the expression is one. The values may
// be any expression.
func (e Expr) Object() ([]ObjectItem, bool) {
	t := e.Toks
	if len(t) < 2 || !punct(t[0], "{") || !punct(t[len(t)-1], "}") {
		return nil, false
	}
	var out []ObjectItem
	i, last := 1, len(t)-1
	for {
		for i < last && t[i].Kind == Newline {
			i++
		}
		if i == last {
			break
		}
		k := t[i]
		if k.Kind != Ident && (k.Kind != String || k.Template) {
			return nil, false
		}
		i++
		if i >= last || !(punct(t[i], "=") || punct(t[i], ":")) {
			return nil, false
		}
		i++
		start, depth := i, 0
		for i < last {
			if depth == 0 && (t[i].Kind == Newline || punct(t[i], ",")) {
				break
			}
			switch {
			case punct(t[i], "(") || punct(t[i], "[") || punct(t[i], "{"):
				depth++
			case punct(t[i], ")") || punct(t[i], "]") || punct(t[i], "}"):
				depth--
			}
			i++
		}
		if i == start {
			return nil, false
		}
		out = append(out, ObjectItem{Key: k.Text, Line: k.Line, Value: Expr{Toks: t[start:i], Line: t[start].Line}})
		if i < last && punct(t[i], ",") {
			i++
		}
	}
	return out, true
}

func punct(t Token, text string) bool { return t.Kind == Punct && t.Text == text }
