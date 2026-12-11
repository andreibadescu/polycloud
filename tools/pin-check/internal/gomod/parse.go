package gomod

import (
	"strconv"
	"strings"
)

// token is a word of a go.mod line: bare, in " quotes, or one of ( ) [ ] { } ,.
type token struct {
	text   string
	quoted bool
	punct  bool
}

// stmt is one directive: single-line, or one line of a ( ) block.
type stmt struct {
	verb    string
	args    []token
	line    int
	comment string // the text of a trailing // comment
}

// blockVerbs are the directives the Go module reference allows in a ( ) block; go and toolchain aren't.
var blockVerbs = map[string]bool{
	"module": true, "godebug": true, "require": true, "exclude": true, "replace": true, "retract": true,
	"tool": true, "ignore": true,
}

// tokenize splits a go.mod line into tokens and its trailing // comment, or says why it can't.
func tokenize(line string) ([]token, string, string) {
	var toks []token
	for i := 0; i < len(line); {
		c := line[i]
		switch {
		case c == ' ' || c == '\t':
			i++
		case strings.HasPrefix(line[i:], "//"):
			return toks, strings.TrimSpace(line[i+2:]), ""
		case strings.HasPrefix(line[i:], "/*"):
			return nil, "", "a /* */ comment"
		case c == '"':
			j := i + 1
			for j < len(line) && line[j] != '"' {
				if line[j] == '\\' {
					j++
				}
				j++
			}
			if j >= len(line) {
				return nil, "", "a quoted string that doesn't close"
			}
			s, err := strconv.Unquote(line[i : j+1])
			if err != nil {
				return nil, "", "a quoted string pin-check can't read"
			}
			toks = append(toks, token{text: s, quoted: true})
			i = j + 1
		case c == '`':
			return nil, "", "a raw string in ` quotes"
		case strings.IndexByte("()[]{},", c) >= 0:
			toks = append(toks, token{text: string(c), punct: true})
			i++
		default:
			j := i
			for j < len(line) && strings.IndexByte(" \t\"`()[]{},", line[j]) < 0 && !strings.HasPrefix(line[j:], "//") && !strings.HasPrefix(line[j:], "/*") {
				j++
			}
			toks = append(toks, token{text: line[i:j]})
			i = j
		}
	}
	return toks, "", ""
}

// parse reads the directives of the Go module reference, single-line and in ( ) blocks. Anything else fails
// unreadable, and then the go.mod is read no further.
func (r *reader) parse(lines []string) ([]stmt, bool) {
	var stmts []stmt
	ok := true
	bad := func(n int, why string) {
		r.add(r.path, n, "unreadable", "-", "a go.mod line pin-check can't read: "+why)
		ok = false
	}
	block, blockLine := "", 0
	once := map[string]bool{}
	for i, l := range lines {
		n := i + 1
		toks, comment, why := tokenize(l)
		if why != "" {
			bad(n, why)
			continue
		}
		if len(toks) == 0 {
			continue
		}
		s := stmt{line: n, comment: comment}
		if block != "" {
			if len(toks) == 1 && toks[0].punct && toks[0].text == ")" {
				block = ""
				continue
			}
			s.verb, s.args = block, toks
		} else {
			if toks[0].punct || toks[0].quoted {
				bad(n, "not a directive")
				continue
			}
			s.verb, s.args = toks[0].text, toks[1:]
			if len(s.args) == 1 && s.args[0].punct && s.args[0].text == "(" {
				if !blockVerbs[s.verb] {
					bad(n, "a ( block of "+s.verb)
					continue
				}
				block, blockLine = s.verb, n
				continue
			}
		}
		if why := shape(s); why != "" {
			bad(n, why)
			continue
		}
		if s.verb == "module" || s.verb == "go" || s.verb == "toolchain" {
			if once[s.verb] {
				bad(n, "a second "+s.verb+" directive")
				continue
			}
			once[s.verb] = true
		}
		stmts = append(stmts, s)
	}
	if block != "" {
		bad(blockLine, "a ( block that doesn't close")
	}
	return stmts, ok
}

// shape checks a directive's words, or says why pin-check can't read it.
func shape(s stmt) string {
	words := func(n int) bool {
		if len(s.args) != n {
			return false
		}
		for _, t := range s.args {
			if t.punct {
				return false
			}
		}
		return true
	}
	isPath := func(t token) bool { return pathRE.MatchString(t.text) }
	switch s.verb {
	case "module", "go", "toolchain", "tool", "ignore":
		if words(1) {
			return ""
		}
	case "godebug":
		if words(1) && strings.Contains(s.args[0].text, "=") {
			return ""
		}
	case "require", "exclude":
		if words(2) && isPath(s.args[0]) {
			return ""
		}
	case "replace":
		arrow := -1
		for i, t := range s.args {
			if t.punct {
				return "not replace <module> [<version>] => <path> | <module> <version>"
			}
			if t.text == "=>" && !t.quoted {
				arrow = i
			}
		}
		left, right := arrow, len(s.args)-arrow-1
		if (left == 1 || left == 2) && (right == 1 || right == 2) && isPath(s.args[0]) && (right == 1 || isPath(s.args[arrow+1])) {
			return ""
		}
		return "not replace <module> [<version>] => <path> | <module> <version>"
	case "retract":
		if words(1) {
			return ""
		}
		a := s.args
		if len(a) == 5 && a[0].punct && a[0].text == "[" && !a[1].punct && a[2].punct && a[2].text == "," && !a[3].punct && a[4].punct && a[4].text == "]" {
			return ""
		}
	default:
		return "the unknown directive " + s.verb
	}
	return "not the form of a " + s.verb + " directive"
}
