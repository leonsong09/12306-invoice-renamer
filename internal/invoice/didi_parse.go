package invoice

import (
	"fmt"
	"regexp"
	"strings"
)

var (
	reDateCandidates = []*regexp.Regexp{
		regexp.MustCompile(`(?:行程起止日期|行程日期|行程时间|用车时间)\s*[:：]?\s*(\d{4})\s*[-/.年]\s*(\d{1,2})\s*[-/.月]\s*(\d{1,2})`),
		regexp.MustCompile(`(?:申请日期|开票日期|填开日期|出票日期)\s*[:：]?\s*(\d{4})\s*[-/.年]\s*(\d{1,2})\s*[-/.月]\s*(\d{1,2})`),
	}
	// 任意位置的日期（仅作为行程单兜底，前提前面已通过滴滴锚点判定）
	reAnyDate = regexp.MustCompile(`(\d{4})\s*[-/.年]\s*(\d{1,2})\s*[-/.月]\s*(\d{1,2})\s*日?`)

	reAmountNumber     = `(\d{1,3}(?:,\d{3})+(?:\.\d{1,2})?|\d+(?:\.\d{1,2})?)`
	reAmountCandidates = []*regexp.Regexp{
		regexp.MustCompile(`(?:合计金额|金额合计|行程总金额|总计金额|总金额)\s*[:：]?\s*(?i:CNY|RMB)?\s*[¥￥]?\s*` + reAmountNumber),
		regexp.MustCompile(`(?:合计|总计)\s*[:：]?\s*(?i:CNY|RMB)?\s*[¥￥]?\s*` + reAmountNumber + `\s*元`),
		regexp.MustCompile(`(?:合计|总计)\s*[:：]\s*(?i:CNY|RMB)?\s*[¥￥]?\s*` + reAmountNumber),
		// 新版行程单：「共 X 笔 … 合计 … XX.XX 元」可能断行（中间允许最多 24 个非数字字符）。
		regexp.MustCompile(`共\s*\d+\s*笔[^0-9¥￥]{0,24}?(?i:CNY|RMB)?\s*[¥￥]?\s*` + reAmountNumber + `\s*元`),
	}
	reTripCount = regexp.MustCompile(`共\s*(\d+)\s*笔`)
)

// IsDidiItinerary 依据文本内容判断是否为滴滴行程单（要求品牌锚点 + 行程单锚点，且非增值税电子发票）。
func IsDidiItinerary(lines []string) bool {
	joined := strings.Join(lines, "")
	joined = strings.ReplaceAll(joined, " ", "")
	hasBrand := strings.Contains(joined, "滴滴")
	hasDoc := strings.Contains(joined, "行程单") || strings.Contains(joined, "行程报销单") || strings.Contains(joined, "电子行程单")
	if !hasBrand || !hasDoc {
		return false
	}
	if strings.Contains(joined, "电子发票") && !strings.Contains(joined, "行程单") {
		return false
	}
	return true
}

// ParseDidiLines 从 PDF 文本行中抽取滴滴行程单的日期、合计金额与笔数。
func ParseDidiLines(lines []string, ext string) (Record, error) {
	norm := make([]string, 0, len(lines))
	for _, ln := range lines {
		norm = append(norm, normalizeLine(ln))
	}
	date := findDidiDate(norm)
	amount := findDidiAmount(norm)
	extra := ""
	for _, ln := range norm {
		if m := reTripCount.FindStringSubmatch(ln); len(m) > 1 {
			extra = m[1] + "笔"
			break
		}
	}
	if date == "" || amount == "" {
		return Record{}, fmt.Errorf("滴滴行程单缺少关键字段（日期=%q，金额=%q）", date, amount)
	}
	return Record{
		Kind:         KindDidiTrip,
		Date:         date,
		Counterparty: "滴滴出行",
		Amount:       amount,
		Extra:        extra,
		Ext:          ext,
	}, nil
}

func normalizeLine(s string) string {
	s = strings.TrimSpace(s)
	s = strings.ReplaceAll(s, "：", ":")
	s = strings.ReplaceAll(s, "\u3000", " ")
	s = strings.ReplaceAll(s, "\t", " ")
	for strings.Contains(s, "  ") {
		s = strings.ReplaceAll(s, "  ", " ")
	}
	return s
}

// lineWindows 返回每行、与下一行拼接、以及与后两行拼接的窗口
// （处理「标签在行尾、值在下一行」以及「共 X 笔 / 合计 / 金额」跨三行的版式）。
func lineWindows(lines []string) []string {
	out := make([]string, 0, len(lines)*3)
	for i, ln := range lines {
		out = append(out, ln)
		if i+1 < len(lines) {
			out = append(out, ln+" "+lines[i+1])
		}
		if i+2 < len(lines) {
			out = append(out, ln+" "+lines[i+1]+" "+lines[i+2])
		}
	}
	return out
}

func findDidiDate(lines []string) string {
	windows := lineWindows(lines)
	for _, re := range reDateCandidates {
		for _, w := range windows {
			if m := re.FindStringSubmatch(w); len(m) == 4 {
				return m[1] + "-" + pad2(m[2]) + "-" + pad2(m[3])
			}
		}
	}
	// 兜底：任取首个日期（仅在已被判定为滴滴行程单后调用）
	for _, w := range windows {
		if m := reAnyDate.FindStringSubmatch(w); len(m) == 4 {
			return m[1] + "-" + pad2(m[2]) + "-" + pad2(m[3])
		}
	}
	return ""
}

func findDidiAmount(lines []string) string {
	windows := lineWindows(lines)
	for _, re := range reAmountCandidates {
		for _, w := range windows {
			if m := re.FindStringSubmatch(w); len(m) == 2 {
				if a := normalizeAmount(m[1]); a != "" {
					return a
				}
			}
		}
	}
	// 兜底：「金额：xx」这类泛化标签
	reLoose := regexp.MustCompile(`金额\s*[:：]?\s*(?i:CNY|RMB)?\s*[¥￥]?\s*(\d{1,3}(?:,\d{3})+(?:\.\d{1,2})?|\d+(?:\.\d{1,2})?)`)
	for _, w := range windows {
		if m := reLoose.FindStringSubmatch(w); len(m) == 2 {
			if a := normalizeAmount(m[1]); a != "" {
				return a
			}
		}
	}
	return ""
}

func pad2(s string) string {
	if len(s) == 1 {
		return "0" + s
	}
	return s
}
