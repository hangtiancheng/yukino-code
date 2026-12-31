package mysql

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/hangtiancheng/yukino-code/apps/mcp/internal/tools/operations"
)

// formatSQL follows mysql2's text-query parameter semantics: ? escapes a value,
// ?? escapes an identifier, and arrays expand into SQL lists. It only changes
// placeholders for which a parameter exists and never splits a statement batch.
func formatSQL(query string, params []any, noBackslash bool) (string, error) {
	var inSet, assignment, keyKeyword, executable bool
	depth := 0
	var output strings.Builder
	index, start := 0, 0
	for i := 0; i < len(query) && index < len(params); {
		c := query[i]
		tail := query[i:]
		if c == '#' || strings.HasPrefix(tail, "--") && (len(tail) == 2 || tail[2] <= ' ') {
			line := strings.IndexByte(tail, '\n')
			if line < 0 {
				break
			}
			i += line + 1
			continue
		}
		if strings.HasPrefix(tail, "/*") {
			if strings.HasPrefix(tail, "/*!") || strings.HasPrefix(tail, "/*+") || strings.HasPrefix(tail, "/*M!") {
				executable = true
				i += 3
			} else {
				end := strings.Index(tail[2:], "*/")
				if end < 0 {
					break
				}
				i += end + 4
			}
			continue
		}
		if executable && strings.HasPrefix(tail, "*/") {
			executable = false
			i += 2
			continue
		}
		if c <= ' ' {
			i++
			continue
		}
		if isWord(c) {
			end := i + 1
			for end < len(query) && isWord(query[end]) {
				end++
			}
			word := strings.ToUpper(query[i:end])
			assignment = false
			if depth == 0 {
				switch word {
				case "SET":
					inSet, assignment = true, true
				case "UPDATE":
					inSet, assignment = keyKeyword, keyKeyword
				case "WHERE", "ORDER", "GROUP", "HAVING", "LIMIT", "UNION", "RETURNING", "INTO", "FOR", "LOCK", "OFFSET", "WINDOW", "PROCEDURE", "ON":
					inSet = false
				}
			}
			keyKeyword = word == "KEY"
			i = end
			continue
		}
		keyKeyword = false
		if c != '?' {
			assignment = false
			i++
			switch c {
			case '\'', '"', '`':
				for i < len(query) {
					b := query[i]
					i++
					if b == '\\' && c != '`' && !noBackslash {
						i++
						continue
					}
					if b == c {
						if i < len(query) && query[i] == c {
							i++
							continue
						}
						break
					}
				}
			case '(':
				depth++
			case ')':
				depth--
			case ';':
				inSet = false
			case ',':
				assignment = inSet && depth == 0
			}
			continue
		}
		end := i + 1
		for end < len(query) && query[end] == '?' {
			end++
		}
		if end-i > 2 {
			i = end
			continue
		}
		output.WriteString(query[start:i])
		var value string
		if end-i == 2 {
			value = escapeIDValue(params[index])
		} else {
			if obj, ok := params[index].(map[string]any); ok && assignment && len(obj) == 0 {
				return "", fmt.Errorf("empty MySQL assignment object")
			}
			value = escapeValue(params[index], !assignment, noBackslash)
		}
		if executable && (strings.Contains(value, "*/") || strings.Contains(value, "/*")) {
			return "", fmt.Errorf("invalid delimiter in executable comment parameter")
		}
		output.WriteString(value)
		assignment = false
		index++
		start, i = end, end
	}
	output.WriteString(query[start:])
	return output.String(), nil
}

func isWord(c byte) bool {
	return c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '_'
}

func escapeID(value string) string {
	return "`" + strings.ReplaceAll(strings.ReplaceAll(value, "`", "``"), ".", "`.`") + "`"
}

func escapeIDValue(value any) string {
	if array, ok := value.([]any); ok {
		parts := make([]string, len(array))
		for i, item := range array {
			parts[i] = escapeIDValue(item)
		}
		return strings.Join(parts, ", ")
	}
	return escapeID(jsString(value))
}

func escapeValue(value any, stringifyObject, noBackslash bool) string {
	switch item := value.(type) {
	case nil:
		return "NULL"
	case bool:
		return strconv.FormatBool(item)
	case float64:
		return operations.JSONValueToString(item)
	case []any:
		parts := make([]string, len(item))
		for i, entry := range item {
			parts[i] = escapeValue(entry, true, noBackslash)
			if _, nested := entry.([]any); nested {
				parts[i] = "(" + parts[i] + ")"
			}
		}
		return strings.Join(parts, ", ")
	case map[string]any:
		if !stringifyObject {
			// Map order does not affect assignment semantics.
			parts := make([]string, 0, len(item))
			for _, key := range operations.SortedKeys(item) {
				parts = append(parts, escapeID(key)+" = "+escapeValue(item[key], true, noBackslash))
			}
			return strings.Join(parts, ", ")
		}
		return quoteString("[object Object]", noBackslash)
	case string:
		return quoteString(item, noBackslash)
	default:
		return fmt.Sprint(item)
	}
}

func jsString(value any) string {
	if value == nil {
		return "null"
	}
	if _, ok := value.(map[string]any); ok {
		return "[object Object]"
	}
	return operations.JSONValueToString(value)
}

var sqlEscapes = strings.NewReplacer(
	"\x00", "\\0", "\b", "\\b", "\t", "\\t", "\n", "\\n", "\r", "\\r",
	"\x1a", "\\Z", "\"", "\\\"", "'", "\\'", "\\", "\\\\",
)

func quoteString(value string, noBackslash bool) string {
	if noBackslash {
		return "'" + strings.ReplaceAll(value, "'", "''") + "'"
	}
	return "'" + sqlEscapes.Replace(value) + "'"
}
