package project

import (
	"encoding/json"
	"fmt"
	"path/filepath"
	"strings"
)

// The js_vm binding evaluates scripts only (qjs_eval flags are fixed at 0), so
// ESM export syntax is rewritten into a script that builds a namespace object.
// Supported subset: single-file modules with default/named/const/list exports
// and CommonJS module.exports/exports.x. Static imports, re-exports and
// destructuring export bindings are rejected: the engine has no module loader.

type exportBinding struct {
	exported string
	local    string
}

type moduleTransformer struct {
	src      string
	path     string
	out      strings.Builder
	pos      int
	bindings []exportBinding
	defaults int
	esm      bool
	lastByte byte
	lastWord string
}

func transformExtensionModule(source, path string) (string, error) {
	t := &moduleTransformer{src: source, path: path}
	if err := t.run(); err != nil {
		return "", err
	}
	return t.wrap(), nil
}

func (t *moduleTransformer) run() error {
	for t.pos < len(t.src) {
		ch := t.src[t.pos]
		switch {
		case ch == ' ' || ch == '\t' || ch == '\n' || ch == '\r':
			t.out.WriteByte(ch)
			t.pos++
		case ch == '\'' || ch == '"':
			start := t.pos
			t.pos = skipString(t.src, t.pos, ch)
			t.out.WriteString(t.src[start:t.pos])
			t.lastByte, t.lastWord = ch, ""
		case ch == '`':
			start := t.pos
			t.pos = skipTemplate(t.src, t.pos)
			t.out.WriteString(t.src[start:t.pos])
			t.lastByte, t.lastWord = '`', ""
		case ch == '/' && t.pos+1 < len(t.src) && t.src[t.pos+1] == '/':
			start := t.pos
			t.pos = skipLineComment(t.src, t.pos)
			t.out.WriteString(t.src[start:t.pos])
		case ch == '/' && t.pos+1 < len(t.src) && t.src[t.pos+1] == '*':
			start := t.pos
			t.pos = skipBlockComment(t.src, t.pos)
			t.out.WriteString(t.src[start:t.pos])
		case ch == '/' && regexPosition(t.lastByte, t.lastWord):
			start := t.pos
			t.pos = skipRegex(t.src, t.pos)
			t.out.WriteString(t.src[start:t.pos])
			t.lastByte, t.lastWord = '/', ""
		case isIdentStart(ch):
			word, next := peekIdent(t.src, t.pos)
			if t.lastByte != '.' {
				if word == "export" {
					handled, err := t.handleExport(next)
					if err != nil {
						return err
					}
					if handled {
						continue
					}
				}
				if word == "import" {
					handled, err := t.handleImport(next)
					if err != nil {
						return err
					}
					if handled {
						continue
					}
				}
			}
			t.out.WriteString(word)
			t.pos = next
			t.lastByte, t.lastWord = word[len(word)-1], word
		default:
			t.out.WriteByte(ch)
			t.pos++
			t.lastByte, t.lastWord = ch, ""
		}
	}
	return nil
}

func (t *moduleTransformer) handleExport(afterWord int) (bool, error) {
	q := skipTrivia(t.src, afterWord)
	if q >= len(t.src) {
		return false, nil
	}
	if t.src[q] == '{' {
		bindings, end, err := t.exportList(q)
		if err != nil {
			return false, err
		}
		t.esm = true
		t.bindings = append(t.bindings, bindings...)
		t.pos = end
		t.lastByte, t.lastWord = ';', ""
		return true, nil
	}
	if t.src[q] == '*' {
		return false, t.unsupported(q, "export * from")
	}
	word, after := peekIdent(t.src, q)
	switch word {
	case "default":
		t.esm = true
		t.defaults++
		name := fmt.Sprintf("__yukinoDefault%d", t.defaults)
		t.out.WriteString("var " + name + " =")
		t.bindings = append(t.bindings, exportBinding{exported: "default", local: name})
		t.pos = skipTrivia(t.src, after)
		t.lastByte, t.lastWord = '=', ""
		return true, nil
	case "function", "class", "async":
		name, err := declarationExportName(t.src, q)
		if err != nil {
			return false, t.unsupported(q, err.Error())
		}
		t.esm = true
		t.bindings = append(t.bindings, exportBinding{exported: name, local: name})
		t.pos = q
		return true, nil
	case "const", "let", "var":
		names, err := declaratorNames(t.src, after)
		if err != nil {
			return false, t.unsupported(q, err.Error())
		}
		t.esm = true
		for _, name := range names {
			t.bindings = append(t.bindings, exportBinding{exported: name, local: name})
		}
		t.pos = q
		return true, nil
	default:
		return false, nil
	}
}

func (t *moduleTransformer) handleImport(afterWord int) (bool, error) {
	q := skipTrivia(t.src, afterWord)
	if q >= len(t.src) {
		return false, nil
	}
	ch := t.src[q]
	if ch == '(' || ch == '.' || ch == ':' {
		return false, nil
	}
	if ch == '\'' || ch == '"' || ch == '{' || ch == '*' || isIdentStart(ch) {
		return false, t.unsupported(q, "static import")
	}
	return false, nil
}

func (t *moduleTransformer) unsupported(pos int, detail string) error {
	line := strings.Count(t.src[:pos], "\n") + 1
	return fmt.Errorf("%s:%d: %s is not supported; project extensions must be single-file modules without imports or re-exports", t.path, line, detail)
}

func (t *moduleTransformer) exportList(q int) ([]exportBinding, int, error) {
	p := q + 1
	var bindings []exportBinding
	for {
		p = skipTrivia(t.src, p)
		if p >= len(t.src) {
			return nil, 0, t.unsupported(q, "unterminated export list")
		}
		if t.src[p] == '}' {
			p++
			break
		}
		local, next := peekIdent(t.src, p)
		if local == "" {
			return nil, 0, t.unsupported(p, "export specifier")
		}
		p = skipTrivia(t.src, next)
		exported := local
		if word, after := peekIdent(t.src, p); word == "as" {
			p = skipTrivia(t.src, after)
			exported, next = peekIdent(t.src, p)
			if exported == "" {
				return nil, 0, t.unsupported(p, "export alias")
			}
			p = skipTrivia(t.src, next)
		}
		bindings = append(bindings, exportBinding{exported: exported, local: local})
		if p < len(t.src) && t.src[p] == ',' {
			p++
			continue
		}
		if p < len(t.src) && t.src[p] == '}' {
			p++
			break
		}
		return nil, 0, t.unsupported(p, "export list")
	}
	p = skipTrivia(t.src, p)
	if word, _ := peekIdent(t.src, p); word == "from" {
		return nil, 0, t.unsupported(p, "export from")
	}
	if p < len(t.src) && t.src[p] == ';' {
		p++
	}
	return bindings, p, nil
}

func (t *moduleTransformer) wrap() string {
	var b strings.Builder
	b.WriteString("(function () {\n")
	if t.esm {
		b.WriteString("\"use strict\";\n")
	}
	b.WriteString("var module = { exports: {} };\nvar exports = module.exports;\nvar __yukinoExports = {};\n")
	if !t.esm {
		filename, _ := json.Marshal(t.path)
		dirname, _ := json.Marshal(filepath.Dir(t.path))
		b.WriteString("var __filename = " + string(filename) + ";\n")
		b.WriteString("var __dirname = " + string(dirname) + ";\n")
		b.WriteString("var require = function () { throw new Error(\"require is not available in project extensions\"); };\n")
	}
	b.WriteString(t.out.String())
	b.WriteString("\n;")
	for _, binding := range t.bindings {
		b.WriteString("__yukinoExports." + binding.exported + " = " + binding.local + ";")
	}
	b.WriteString("\nreturn Object.keys(__yukinoExports).length > 0 ? __yukinoExports : module.exports;\n})()")
	return b.String()
}

func declarationExportName(src string, q int) (string, error) {
	word, after := peekIdent(src, q)
	if word == "async" {
		q = skipTrivia(src, after)
		word, after = peekIdent(src, q)
	}
	if word != "function" && word != "class" {
		return "", fmt.Errorf("export declaration")
	}
	p := skipTrivia(src, after)
	if word == "function" && p < len(src) && src[p] == '*' {
		p = skipTrivia(src, p+1)
	}
	name, _ := peekIdent(src, p)
	if name == "" {
		return "", fmt.Errorf("anonymous exported declaration")
	}
	return name, nil
}

func declaratorNames(src string, p int) ([]string, error) {
	p = skipTrivia(src, p)
	var names []string
	for p < len(src) {
		if src[p] == '{' || src[p] == '[' {
			return nil, fmt.Errorf("destructuring export binding")
		}
		name, next := peekIdent(src, p)
		if name == "" {
			return nil, fmt.Errorf("export declaration")
		}
		names = append(names, name)
		boundary := scanDeclarator(src, next)
		if boundary < len(src) && src[boundary] == ',' {
			p = skipTrivia(src, boundary+1)
			continue
		}
		break
	}
	return names, nil
}

var statementStarters = map[string]bool{
	"export": true, "import": true, "function": true, "class": true, "const": true,
	"let": true, "var": true, "async": true, "if": true, "for": true, "while": true,
	"switch": true, "try": true, "throw": true, "return": true, "do": true,
	"break": true, "continue": true, "debugger": true, "with": true,
}

// scanDeclarator advances past one exported declarator initializer and returns
// the index of the terminating ',', ';', next statement, or end of source.
func scanDeclarator(src string, p int) int {
	depth := 0
	var lastByte byte
	var lastWord string
	for p < len(src) {
		ch := src[p]
		switch {
		case ch == ' ' || ch == '\t' || ch == '\r':
			p++
		case ch == '\n':
			if depth == 0 {
				q := skipTrivia(src, p)
				if word, _ := peekIdent(src, q); statementStarters[word] {
					return q
				}
			}
			p++
		case ch == '\'' || ch == '"':
			p = skipString(src, p, ch)
			lastByte, lastWord = ch, ""
		case ch == '`':
			p = skipTemplate(src, p)
			lastByte, lastWord = '`', ""
		case ch == '/' && p+1 < len(src) && src[p+1] == '/':
			p = skipLineComment(src, p)
		case ch == '/' && p+1 < len(src) && src[p+1] == '*':
			p = skipBlockComment(src, p)
		case ch == '/' && regexPosition(lastByte, lastWord):
			p = skipRegex(src, p)
			lastByte, lastWord = '/', ""
		case isIdentStart(ch):
			word, next := peekIdent(src, p)
			if depth == 0 && lastByte != '.' && (word == "export" || word == "import") {
				return p
			}
			lastByte, lastWord = word[len(word)-1], word
			p = next
		case ch == '(' || ch == '[' || ch == '{':
			depth++
			lastByte, lastWord = ch, ""
			p++
		case ch == ')' || ch == ']' || ch == '}':
			depth--
			lastByte, lastWord = ch, ""
			p++
			if depth < 0 {
				return p
			}
		case ch == ',' || ch == ';':
			if depth == 0 {
				return p
			}
			lastByte, lastWord = ch, ""
			p++
		default:
			lastByte, lastWord = ch, ""
			p++
		}
	}
	return p
}

// regexPosition applies the classic division-vs-regex heuristic: a slash starts
// a literal only in expression position.
func regexPosition(lastByte byte, lastWord string) bool {
	switch lastWord {
	case "return", "typeof", "instanceof", "in", "of", "new", "delete", "void",
		"throw", "do", "else", "yield", "await", "case":
		return true
	}
	if lastWord != "" {
		return false
	}
	switch lastByte {
	case 0, '=', '(', ',', '[', ':', ';', '!', '&', '|', '?', '{', '}', '+', '-', '*', '%', '~', '^', '<', '>':
		return true
	}
	return false
}

func isIdentStart(ch byte) bool {
	return ch == '_' || ch == '$' || ch >= 'a' && ch <= 'z' || ch >= 'A' && ch <= 'Z' || ch >= 0x80
}

func isIdentPart(ch byte) bool {
	return isIdentStart(ch) || ch >= '0' && ch <= '9'
}

func peekIdent(src string, p int) (string, int) {
	if p >= len(src) || !isIdentStart(src[p]) {
		return "", p
	}
	start := p
	for p < len(src) && isIdentPart(src[p]) {
		p++
	}
	return src[start:p], p
}

func skipTrivia(src string, p int) int {
	for p < len(src) {
		switch {
		case src[p] == ' ' || src[p] == '\t' || src[p] == '\n' || src[p] == '\r':
			p++
		case src[p] == '/' && p+1 < len(src) && src[p+1] == '/':
			p = skipLineComment(src, p)
		case src[p] == '/' && p+1 < len(src) && src[p+1] == '*':
			p = skipBlockComment(src, p)
		default:
			return p
		}
	}
	return p
}

func skipLineComment(src string, p int) int {
	for p < len(src) && src[p] != '\n' {
		p++
	}
	return p
}

func skipBlockComment(src string, p int) int {
	p += 2
	for p+1 < len(src) {
		if src[p] == '*' && src[p+1] == '/' {
			return p + 2
		}
		p++
	}
	return len(src)
}

func skipString(src string, p int, quote byte) int {
	p++
	for p < len(src) {
		ch := src[p]
		if ch == '\\' {
			p += 2
			continue
		}
		p++
		if ch == quote {
			break
		}
	}
	if p > len(src) {
		p = len(src)
	}
	return p
}

func skipTemplate(src string, p int) int {
	p++
	for p < len(src) {
		ch := src[p]
		if ch == '\\' {
			p += 2
			continue
		}
		if ch == '`' {
			p++
			break
		}
		if ch == '$' && p+1 < len(src) && src[p+1] == '{' {
			p = skipInterpolation(src, p+2)
			continue
		}
		p++
	}
	if p > len(src) {
		p = len(src)
	}
	return p
}

func skipInterpolation(src string, p int) int {
	depth := 1
	for p < len(src) && depth > 0 {
		ch := src[p]
		switch {
		case ch == '{':
			depth++
			p++
		case ch == '}':
			depth--
			p++
		case ch == '\'' || ch == '"':
			p = skipString(src, p, ch)
		case ch == '`':
			p = skipTemplate(src, p)
		case ch == '/' && p+1 < len(src) && src[p+1] == '/':
			p = skipLineComment(src, p)
		case ch == '/' && p+1 < len(src) && src[p+1] == '*':
			p = skipBlockComment(src, p)
		default:
			p++
		}
	}
	return p
}

func skipRegex(src string, p int) int {
	p++
	inClass := false
	for p < len(src) {
		ch := src[p]
		if ch == '\\' {
			p += 2
			continue
		}
		if ch == '[' {
			inClass = true
		} else if ch == ']' {
			inClass = false
		} else if ch == '/' && !inClass {
			p++
			for p < len(src) && isIdentPart(src[p]) {
				p++
			}
			break
		}
		p++
	}
	if p > len(src) {
		p = len(src)
	}
	return p
}
