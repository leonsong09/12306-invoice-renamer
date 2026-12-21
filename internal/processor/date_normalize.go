package processor

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"
)

const (
	dateLayoutDash    = "2006-01-02"
	dateLayoutSlash   = "2006/01/02"
	dateLayoutCompact = "20060102"
)

// dateTimeLayouts 覆盖 数电票/系统导出的常见 IssueTime 形态（含时分秒与中文年月日）。
var dateTimeLayouts = []string{
	"2006-01-02 15:04:05",
	"2006-01-02T15:04:05",
	"2006/01/02 15:04:05",
	"2006-01-02 15:04",
	"2006-01-02T15:04",
	"2006/01/02 15:04",
	"2006-01-02T15:04:05Z07:00",
	"2006-01-02 15:04:05.000",
	"2006-01-02T15:04:05.000Z07:00",
	"2006年1月2日",
	"2006年01月02日",
	"2006年1月2日 15:04:05",
	"2006年01月02日 15:04:05",
	"2006年1月2日15:04:05",
}

var datePrefixRe = regexp.MustCompile(`^\s*(\d{4})\s*[-/.年]\s*(\d{1,2})\s*[-/.月]\s*(\d{1,2})`)

func NormalizeDate(input string) (string, error) {
	s := strings.TrimSpace(input)
	if s == "" {
		return "", fmt.Errorf("日期为空")
	}

	layouts := make([]string, 0, 3+len(dateTimeLayouts))
	layouts = append(layouts, dateLayoutDash, dateLayoutSlash, dateLayoutCompact)
	layouts = append(layouts, dateTimeLayouts...)
	if t, ok := parseByLayouts(s, layouts); ok {
		return t.Format(dateLayoutDash), nil
	}

	// 兜底：取字符串开头的日期部分（如 "2026-02-22 14:30:25.123+08:00" 的未知变体）。
	if m := datePrefixRe.FindStringSubmatch(s); len(m) == 4 {
		mon, _ := strconv.Atoi(m[2])
		day, _ := strconv.Atoi(m[3])
		norm := fmt.Sprintf("%s-%02d-%02d", m[1], mon, day)
		if t, err := time.Parse(dateLayoutDash, norm); err == nil {
			return t.Format(dateLayoutDash), nil
		}
	}
	return "", fmt.Errorf("无法解析日期: %q", input)
}

func parseByLayouts(s string, layouts []string) (time.Time, bool) {
	for _, layout := range layouts {
		if t, err := time.Parse(layout, s); err == nil {
			return t, true
		}
	}
	return time.Time{}, false
}
