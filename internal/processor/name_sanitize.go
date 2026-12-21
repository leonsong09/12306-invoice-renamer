package processor

import (
	"strings"
	"unicode"
)

var windowsInvalidFileNameChars = []string{
	"\\", "/", ":", "*", "?", "\"", "<", ">", "|",
}

const (
	replaceChar = "-"
)

func SanitizeFileNamePart(input string) string {
	s := strings.TrimSpace(input)
	if s == "" {
		return s
	}
	s = strings.ReplaceAll(s, "\r", " ")
	s = strings.ReplaceAll(s, "\n", " ")
	s = strings.ReplaceAll(s, "\t", " ")
	for _, ch := range windowsInvalidFileNameChars {
		s = strings.ReplaceAll(s, ch, replaceChar)
	}
	s = strings.TrimSpace(s)
	s = strings.TrimRight(s, ". ")
	return s
}

// TruncateRunes 按 rune 截断并去掉首尾空白，避免文件名超长。
func TruncateRunes(s string, max int) string {
	if max <= 0 {
		return ""
	}
	cleaned := strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return -1
		}
		return r
	}, s)
	rs := []rune(strings.TrimSpace(cleaned))
	if len(rs) <= max {
		return string(rs)
	}
	return strings.TrimSpace(string(rs[:max]))
}
