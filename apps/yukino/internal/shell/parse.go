package shell

import (
	"regexp"
	"strings"
	"unicode"
)

type Command struct {
	Content string
	Words   []string
}

type Analysis struct {
	Commands []Command
	Complete bool
}

var (
	shellWordFlagRe  = regexp.MustCompile(`[\s*?[\]~]`)
	shellVarAssignRe = regexp.MustCompile(`^[a-zA-Z_][a-zA-Z0-9_]*\+?=`)
)

// Parse analyzes literal simple commands and lists; expansion,
// redirection and control syntax deliberately require a separate approval
// instead of prefix authority.
func Parse(command string, powershell bool) Analysis {
	var commands []Command
	complete := !strings.ContainsAny(command, "\r\n\x00\x60")
	quote := ""
	var word strings.Builder
	inWord := false
	var words []string

	endWord := func() {
		if inWord {
			words = append(words, word.String())
			word.Reset()
			inWord = false
		}
	}
	endCommand := func() {
		endWord()
		if len(words) > 0 {
			if words[0] == "" ||
				shellWordFlagRe.MatchString(words[0]) || strings.ContainsFunc(words[0], shellWhitespace) ||
				shellVarAssignRe.MatchString(words[0]) {
				complete = false
			}
			commands = append(commands, Command{Content: strings.Join(words, " "), Words: words})
			words = nil
		}
	}

	escape := '\\'
	if powershell {
		escape = '`'
	}
	runes := []rune(command)
	for i := 0; i < len(runes); i++ {
		c := runes[i]
		var next rune
		hasNext := i+1 < len(runes)
		if hasNext {
			next = runes[i+1]
		}
		if quote == "'" {
			if c == '\'' {
				if powershell && hasNext && next == '\'' {
					word.WriteString("'")
					i++
				} else {
					quote = ""
				}
			} else {
				word.WriteRune(c)
			}
			continue
		}
		if c == escape {
			if !hasNext {
				complete = false
			} else if next == '\n' {
				i++
			} else if next == '\r' && i+2 < len(runes) && runes[i+2] == '\n' {
				i += 2
			} else if quote == "" || powershell || next == '$' || next == '`' || next == '"' || next == '\\' {
				word.WriteRune(next)
				inWord = true
				i++
			} else {
				word.WriteRune(c)
			}
			continue
		}
		if quote == "\"" {
			if c == '"' {
				if powershell && hasNext && next == '"' {
					word.WriteString("\"")
					i++
				} else {
					quote = ""
				}
			} else {
				if c == '$' || (!powershell && c == '`') {
					complete = false
				}
				word.WriteRune(c)
			}
			continue
		}
		if c == '\'' || c == '"' {
			quote = string(c)
			inWord = true
		} else if c == '#' && !inWord {
			for i+1 < len(runes) && runes[i+1] != '\r' && runes[i+1] != '\n' {
				i++
			}
		} else if c == ';' || c == '|' || c == '&' || c == '\r' || c == '\n' {
			if len(words) == 0 && !inWord && (c == '|' || c == '&') {
				complete = false
			}
			endCommand()
			if (c == '&' || c == '|') && hasNext && next == c {
				i++
			}
		} else if shellWhitespace(c) {
			endWord()
		} else {
			if strings.ContainsRune("$`(){}\x00<>", c) {
				complete = false
			}
			word.WriteRune(c)
			inWord = true
		}
	}
	if quote != "" {
		complete = false
	}
	endCommand()
	return Analysis{Commands: commands, Complete: complete && len(commands) > 0}
}

func Base(word string) string { return word[strings.LastIndexAny(word, "/\\")+1:] }

func shellWhitespace(r rune) bool {
	return r == '\uFEFF' || unicode.IsSpace(r) && r != '\u0085'
}
