package utils

import (
	"regexp"
	"strconv"
	"strings"
	"unicode"
)

var (
	internalTagOrCode = regexp.MustCompile("(?im)`+|" + `^ {0,3}~{3,}|<(/?)(system-reminder|project_context|branch-summary-data|file-operations)(?:[ \t][^<>\r\n]*)?>`)
	uploadedImage     = regexp.MustCompile(`(?i)(?:^|[/\\])file-history[/\\](?:upload-[\da-f]{8}-(?:[\da-f]{4}-){3}[\da-f]{12}-[\w.-]{1,80}|[\da-f]{16})\.(?:png|jpe?g|gif|webp)$`)
	attachmentHeader  = regexp.MustCompile(`\r?\n\r?\n<(?:file path="([^\r\n]+?)"(?: lines="\d+-\d+")?>|image type="base64" media_type="image/(?:png|jpe?g|gif|webp)" path="([^\r\n]+?)" />)(?:\r?\n|$)`)
	imageName         = regexp.MustCompile(`(?i)[/\\]([^/\\\r\n]+\.(?:png|jpe?g|gif|webp))$`)
)

func jsSpace(r rune) bool {
	return r == '\ufeff' || (r != '\u0085' && unicode.IsSpace(r))
}

// HasMessageText rejects drafts consisting only of whitespace and zero-width separators.
func HasMessageText(text string) bool {
	for _, r := range text {
		if !jsSpace(r) && (r < '\u200b' || r > '\u200d') && r != '\u2060' {
			return true
		}
	}
	return false
}

// WithoutInternalBlocks removes injected context while keeping Markdown code examples.
func WithoutInternalBlocks(text string) string {
	if !strings.Contains(text, "<") {
		return text
	}
	var visible strings.Builder
	var hidden, code string
	var depth, cursor, opening, previous int
	for _, m := range internalTagOrCode.FindAllStringSubmatchIndex(text, -1) {
		start, end := m[0], m[1]
		token := text[start:end]
		if len(code) < 3 && code != "" && strings.Contains(text[previous:start], "\n") {
			code = ""
		}
		previous = end
		if m[4] < 0 {
			if hidden != "" {
				continue
			}
			marker := strings.TrimSpace(token)
			if code == "" {
				code = marker
			} else if marker == code {
				code = ""
			}
			continue
		}
		tag := strings.ToLower(text[m[4]:m[5]])
		closing := m[2] != m[3]
		if hidden != "" {
			if tag != hidden || strings.HasSuffix(token, "/>") {
				continue
			}
			if closing {
				depth--
			} else {
				depth++
			}
			if depth == 0 {
				cursor = end
				hidden = ""
			}
			continue
		}
		if code != "" || closing {
			continue
		}
		visible.WriteString(text[cursor:start])
		cursor = end
		if !strings.HasSuffix(token, "/>") {
			hidden = tag
			depth = 1
			opening = start
		}
	}
	if hidden != "" {
		line := text[strings.LastIndexByte(text[:opening], '\n')+1 : opening]
		if strings.TrimFunc(line, jsSpace) != "" {
			visible.WriteString(text[opening:])
		}
	} else {
		visible.WriteString(text[cursor:])
	}
	return visible.String()
}

func mentionPath(text string, match []int) string {
	for i := 2; i < len(match); i += 2 {
		if match[i] >= 0 {
			return text[match[i]:match[i+1]]
		}
	}
	return ""
}

func originalPrompt(text string) string {
	header := attachmentHeader.FindStringSubmatchIndex(text)
	if header == nil {
		return text
	}
	prompt := text[:header[0]]
	path := mentionPath(text, header)
	for _, match := range AtRefRe.FindAllStringSubmatchIndex(prompt, -1) {
		file := mentionPath(prompt, match)
		if line := AtRefLineRangeRe.FindStringSubmatch(file); line != nil {
			file = line[1]
		}
		if path == file || path == EscapeXML(file) || `"`+path+`"` == strconv.Quote(file) {
			return prompt
		}
	}
	return text
}

func displayMentions(text string) string {
	prompt := originalPrompt(text)
	var visible strings.Builder
	cursor := 0
	for _, match := range AtRefRe.FindAllStringSubmatchIndex(prompt, -1) {
		path := mentionPath(prompt, match)
		if strings.ContainsAny(path, "\r\n") {
			continue
		}
		start, end := match[0], match[1]
		if i := strings.IndexAny(prompt[start:end], "@'\""); i > 0 {
			start += i
		}
		label := "[Image]"
		if !uploadedImage.MatchString(path) {
			if match[6] < 0 || (start > 0 && prompt[start-1] != '\n') || (end < len(prompt) && prompt[end] != '\r' && prompt[end] != '\n') {
				continue
			}
			name := imageName.FindStringSubmatch(path)
			if name == nil {
				continue
			}
			label = "[Image: " + name[1] + "]"
		}
		visible.WriteString(prompt[cursor:start])
		visible.WriteString(label)
		cursor = end
	}
	visible.WriteString(prompt[cursor:])
	return visible.String()
}

// DisplayMessage projects a stored message into text for chat and branch previews.
func DisplayMessage(text string) string {
	if strings.Contains(text, "@") {
		text = displayMentions(text)
	}
	text = WithoutInternalBlocks(text)
	if !HasMessageText(text) {
		return ""
	}
	return strings.TrimRightFunc(text, jsSpace)
}
