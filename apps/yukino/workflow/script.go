package workflow

import (
	"bytes"
	"encoding/json"
	"fmt"
	"regexp"
	"strings"

	"github.com/hangtiancheng/yukino-code/apps/yukino/internal/js_vm"
	"github.com/tdewolff/parse/v2"
	"github.com/tdewolff/parse/v2/js"
)

// ScriptError marks workflow script compilation and meta errors.
type ScriptError struct{ Message string }

func (e *ScriptError) Error() string { return e.Message }

var metaRe = regexp.MustCompile(`^(?:\s|//[^\n]*\n|/\*(?s:.*?)\*/)*export\s+const\s+meta\s*=\s*`)

var (
	importStmtRe    = regexp.MustCompile(`(?m)^\s*import\b`)
	dynamicImportRe = regexp.MustCompile(`(?m)\bimport\s*\(`)
	exportStmtRe    = regexp.MustCompile(`(?m)^\s*export\b`)
	leadingSemiRe   = regexp.MustCompile(`^[ \t]*;[ \t]*\n`)
)

// ExtractMeta reads the declaration as syntax, without running user code.
func ExtractMeta(source string) (*WorkflowMeta, string, error) {
	match := metaRe.FindStringIndex(source)
	if match == nil {
		return nil, source, nil
	}
	invalid := &ScriptError{Message: "meta must be an object literal"}
	start := match[1]
	for start < len(source) && (source[start] == ' ' || source[start] == '\t' || source[start] == '\n' || source[start] == '\r') {
		start++
	}
	if start >= len(source) || source[start] != '{' {
		return nil, "", invalid
	}
	end, ok := objectLiteralEnd(source, start)
	if !ok {
		return nil, "", invalid
	}
	// The initializer must be exactly the object literal: a trailing member
	// access, call or index (e.g. {...}.toString()) is not a data literal.
	j := end
	for j < len(source) && (source[j] == ' ' || source[j] == '\t') {
		j++
	}
	if j < len(source) {
		if c := source[j]; c != '\n' && c != '\r' && c != ';' && c != '/' {
			return nil, "", invalid
		}
	}
	if end > 64<<10 {
		return nil, "", &ScriptError{Message: "Workflow metadata limit exceeded"}
	}
	value, ok := staticObject(source[start:end], 0)
	if !ok {
		return nil, "", &ScriptError{Message: "Workflow metadata must contain only data literals"}
	}
	meta, err := validateMeta(value.(map[string]any))
	if err != nil {
		return nil, "", err
	}
	rest := leadingSemiRe.ReplaceAllString(source[end:], "\n")
	return meta, strings.Repeat("\n", strings.Count(source[:end], "\n")) + rest, nil
}

// objectLiteralEnd scans a balanced {...} literal, honoring strings, comments
// and template substitutions, and returns the index just past the closing brace.
func objectLiteralEnd(s string, start int) (int, bool) {
	depth, i := 0, start
	for i < len(s) {
		switch c := s[i]; c {
		case '{':
			depth++
			i++
		case '}':
			depth--
			i++
			if depth == 0 {
				return i, true
			}
		case '\'', '"':
			i = skipQuoted(s, i, c)
		case '`':
			i = skipTemplate(s, i)
		case '/':
			if i+1 < len(s) && s[i+1] == '/' {
				for i < len(s) && s[i] != '\n' {
					i++
				}
			} else if i+1 < len(s) && s[i+1] == '*' {
				i += 2
				for i+1 < len(s) && !(s[i] == '*' && s[i+1] == '/') {
					i++
				}
				i += 2
			} else {
				i++
			}
		default:
			i++
		}
		if i < 0 {
			return 0, false
		}
	}
	return 0, false
}

func skipQuoted(s string, i int, quote byte) int {
	i++
	for i < len(s) {
		if s[i] == '\\' {
			i += 2
			continue
		}
		if s[i] == quote {
			return i + 1
		}
		i++
	}
	return -1
}

func skipTemplate(s string, i int) int {
	i++
	for i < len(s) {
		switch s[i] {
		case '\\':
			i += 2
		case '`':
			return i + 1
		case '$':
			if i+1 < len(s) && s[i+1] == '{' {
				end, ok := objectLiteralEnd(s, i+1)
				if !ok {
					return -1
				}
				i = end
			} else {
				i++
			}
		default:
			i++
		}
	}
	return -1
}

// staticObject parses an object literal as syntax and converts it to Go data,
// rejecting non-literal values, computed/spread/method properties, duplicate
// keys and prototype-pollution keys (mirroring the reference acorn walk).
func staticObject(text string, depth int) (any, bool) {
	ast, err := js.Parse(parse.NewInputString("("+text+")"), js.Options{})
	if err != nil || len(ast.List) != 1 {
		return nil, false
	}
	stmt, ok := ast.List[0].(*js.ExprStmt)
	if !ok {
		return nil, false
	}
	expr := stmt.Value
	if group, ok := expr.(*js.GroupExpr); ok {
		expr = group.X
	}
	return staticValue(expr, depth)
}

func staticValue(expr js.IExpr, depth int) (any, bool) {
	if depth > 32 {
		return nil, false
	}
	switch n := expr.(type) {
	case *js.ObjectExpr:
		seen := make(map[string]bool, len(n.List))
		for _, prop := range n.List {
			if prop.Name == nil || prop.Spread || prop.Init != nil || prop.Name.Computed != nil {
				return nil, false
			}
			key, ok := propertyName(prop.Name)
			if !ok || seen[key] || key == "__proto__" || key == "constructor" || key == "prototype" {
				return nil, false
			}
			seen[key] = true
			if _, ok := staticValue(prop.Value, depth+1); !ok {
				return nil, false
			}
		}
		return decodeJSON(n)
	case *js.ArrayExpr:
		for _, el := range n.List {
			if el.Spread || el.Value == nil {
				return nil, false
			}
			if _, ok := staticValue(el.Value, depth+1); !ok {
				return nil, false
			}
		}
		return decodeJSON(n)
	case *js.LiteralExpr:
		return decodeJSON(n)
	}
	return nil, false
}

func propertyName(name *js.PropertyName) (string, bool) {
	lit := name.Literal
	switch lit.TokenType {
	case js.IdentifierToken, js.IntegerToken:
		return string(lit.Data), true
	case js.StringToken:
		var buf bytes.Buffer
		if err := lit.JSON(&buf); err != nil {
			return "", false
		}
		var key string
		if json.Unmarshal(buf.Bytes(), &key) != nil {
			return "", false
		}
		return key, true
	}
	return "", false
}

func decodeJSON(node js.JSONer) (any, bool) {
	var buf bytes.Buffer
	if err := node.JSON(&buf); err != nil {
		return nil, false
	}
	var value any
	if json.Unmarshal(buf.Bytes(), &value) != nil {
		return nil, false
	}
	return value, true
}

func validateMeta(obj map[string]any) (*WorkflowMeta, error) {
	for key := range obj {
		switch key {
		case "name", "description", "whenToUse", "phases":
		default:
			return nil, &ScriptError{Message: "Unknown workflow metadata property: " + key}
		}
	}
	meta := &WorkflowMeta{}
	name, ok := obj["name"].(string)
	if !ok || name == "" {
		return nil, &ScriptError{Message: "meta must include string name and description and valid phases"}
	}
	meta.Name = name
	description, ok := obj["description"].(string)
	if !ok {
		return nil, &ScriptError{Message: "meta must include string name and description and valid phases"}
	}
	meta.Description = description
	if value, ok := obj["whenToUse"]; ok && value != nil {
		text, ok := value.(string)
		if !ok {
			return nil, &ScriptError{Message: "meta must include string name and description and valid phases"}
		}
		meta.WhenToUse = text
	}
	if value, ok := obj["phases"]; ok && value != nil {
		list, ok := value.([]any)
		if !ok {
			return nil, &ScriptError{Message: "meta must include string name and description and valid phases"}
		}
		for _, item := range list {
			phaseObj, ok := item.(map[string]any)
			if !ok {
				return nil, &ScriptError{Message: "meta must include string name and description and valid phases"}
			}
			for k := range phaseObj {
				if k != "title" && k != "detail" {
					return nil, &ScriptError{Message: "Unknown workflow phase property: " + k}
				}
			}
			title, ok := phaseObj["title"].(string)
			if !ok {
				return nil, &ScriptError{Message: "meta must include string name and description and valid phases"}
			}
			phase := WorkflowPhase{Title: title}
			if detail, ok := phaseObj["detail"]; ok && detail != nil {
				text, ok := detail.(string)
				if !ok {
					return nil, &ScriptError{Message: "meta must include string name and description and valid phases"}
				}
				phase.Detail = text
			}
			meta.Phases = append(meta.Phases, phase)
		}
	}
	return meta, nil
}

func assertScriptBody(body string) error {
	if importStmtRe.MatchString(body) {
		return &ScriptError{Message: "workflow scripts are the body of new AsyncFunction (not ESM modules); import is not supported. " +
			"agent / parallel / pipeline / phase / log / workflow / args / budget are injected as parameters — use them directly."}
	}
	if dynamicImportRe.MatchString(body) {
		return &ScriptError{Message: "dynamic import(...) is forbidden in workflow scripts. Inject external dependencies via args."}
	}
	if exportStmtRe.MatchString(body) {
		return &ScriptError{Message: "workflow scripts allow only one export const meta = {...} (already extracted by the engine). " +
			"Remove other export / export default statements; use top-level return for the result."}
	}
	return nil
}

// ParsedScript is a compiled workflow script bound to its own QuickJS VM.
type ParsedScript struct {
	Meta *WorkflowMeta
	vm   *js_vm.VM
	body js_vm.Value
}

// VM exposes the script's runtime; all access must happen on the loop
// goroutine that drives the run.
func (p *ParsedScript) VM() *js_vm.VM { return p.vm }

// Close releases the script VM.
func (p *ParsedScript) Close() {
	if p.vm != nil {
		p.vm.Free(p.body)
		p.vm.Close()
		p.vm = nil
	}
}

// ParseScript compiles the source into an async function with the injected
// primitives, mirroring parseScript (AsyncFunction body semantics, Date/Math
// sandbox, import/export guards).
func ParseScript(source string) (*ParsedScript, error) {
	if len(source) > js_vm.MaxSource {
		return nil, &ScriptError{Message: "Workflow source limit exceeded"}
	}
	meta, body, err := ExtractMeta(source)
	if err != nil {
		return nil, err
	}
	if err := assertScriptBody(body); err != nil {
		return nil, err
	}
	vm, err := js_vm.New()
	if err != nil {
		return nil, &ScriptError{Message: err.Error()}
	}
	bytecode, err := js_vm.CompileBody(vm, "workflow.js", body)
	if err != nil {
		vm.Close()
		return nil, &ScriptError{Message: fmt.Sprintf("Script syntax error: %s", err)}
	}
	value, err := vm.EvalBytecode(bytecode)
	if err != nil {
		vm.Close()
		return nil, &ScriptError{Message: fmt.Sprintf("Script syntax error: %s", err)}
	}
	return &ParsedScript{Meta: meta, vm: vm, body: value}, nil
}

func (p *ParsedScript) Execute(hooks *Hooks, args any, startedAt int64) (js_vm.Value, error) {
	raw, err := json.Marshal(args)
	if err != nil {
		return 0, err
	}
	if err = js_vm.ValidateJSON(raw, 256<<10, true); err != nil {
		return 0, err
	}
	budget := hooks.ctx.Resources.Budget
	config, err := json.Marshal(map[string]any{"args": json.RawMessage(raw), "budgetSpent": budget.Spent(), "budgetTotal": budget.Total, "maxItems": MaxItemsPerCall})
	if err != nil {
		return 0, err
	}
	return js_vm.ExecuteWorkflow(p.vm, startedAt, config, p.body, hooks.invoke, budget.Spent)
}

// ErrorString mirrors asErrorString for Go errors (QuickJS exceptions already
// surface their message at the VM boundary).
func ErrorString(err error) string {
	if err == nil {
		return ""
	}
	return err.Error()
}

// ExportErrorMessage extracts the message from a rejected promise result.
func ExportErrorMessage(vm *js_vm.VM, value js_vm.Value) string {
	if value == 0 || vm.IsUndefined(value) || vm.IsNull(value) {
		return "unknown error"
	}
	message := vm.GetProp(value, "message")
	if !vm.IsUndefined(message) && !vm.IsNull(message) {
		text := vm.String(message)
		vm.Free(message)
		if text != "" {
			return text
		}
	} else {
		vm.Free(message)
	}
	text := strings.TrimSpace(vm.String(value))
	if text == "" {
		return "unknown error"
	}
	return text
}
