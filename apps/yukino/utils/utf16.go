package utils

import (
	"unicode/utf16"
	"unicode/utf8"
)

func TruncateUTF16(s string, limit int) string {
	if limit <= 0 {
		return ""
	}
	n := 0
	for i, r := range s {
		w := utf16.RuneLen(r)
		if n+w > limit {
			return s[:i]
		}
		n += w
	}
	return s
}

func UTF16Len(s string) int {
	n := 0
	for _, r := range s {
		n += utf16.RuneLen(r)
	}
	return n
}

func TailUTF16(s string, limit int) string {
	offset := len(s)
	for offset > 0 && limit > 0 {
		r, n := utf8.DecodeLastRuneInString(s[:offset])
		limit -= utf16.RuneLen(r)
		if limit < 0 {
			break
		}
		offset -= n
	}
	return s[offset:]
}
