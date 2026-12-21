package pdftext

import (
	"bytes"
	"encoding/hex"
	"strconv"
	"strings"
	"unicode/utf16"
)

// cmap 是 ToUnicode CMap 的解码表。
type cmap struct {
	codeLen int
	m       map[uint32]string
}

// parseCMap 解析 ToUnicode CMap 流（begincodespacerange / beginbfchar / beginbfrange）。
func parseCMap(data []byte) *cmap {
	c := &cmap{m: make(map[uint32]string)}
	s := string(data)

	if i := strings.Index(s, "begincodespacerange"); i >= 0 {
		section := s[i+len("begincodespacerange"):]
		if j := strings.Index(section, "endcodespacerange"); j >= 0 {
			lines := strings.Split(section[:j], "\n")
			for _, ln := range lines {
				parts := hexTokens(ln)
				if len(parts) >= 2 && len(parts[0]) > 0 {
					c.codeLen = len(parts[0]) / 2
					break
				}
			}
		}
	}

	// bfchar
	rest := s
	for {
		i := strings.Index(rest, "beginbfchar")
		if i < 0 {
			break
		}
		rest = rest[i+len("beginbfchar"):]
		j := strings.Index(rest, "endbfchar")
		if j < 0 {
			break
		}
		section := rest[:j]
		rest = rest[j:]
		toks := hexTokens(section)
		for k := 0; k+1 < len(toks); k += 2 {
			src, err := strconv.ParseUint(toks[k], 16, 32)
			if err != nil {
				continue
			}
			c.m[uint32(src)] = decodeUTF16BE(toks[k+1])
			if c.codeLen == 0 {
				c.codeLen = len(toks[k]) / 2
			}
		}
	}

	// bfrange
	rest = s
	for {
		i := strings.Index(rest, "beginbfrange")
		if i < 0 {
			break
		}
		rest = rest[i+len("beginbfrange"):]
		j := strings.Index(rest, "endbfrange")
		if j < 0 {
			break
		}
		section := rest[:j]
		rest = rest[j:]
		parseBfRange(section, c)
	}

	if c.codeLen <= 0 {
		c.codeLen = 2
	}
	return c
}

func parseBfRange(section string, c *cmap) {
	// 逐行解析，兼容 "<lo> <hi> <dst>" 与 "<lo> <hi> [<d1> <d2> ...]"
	lines := strings.Split(section, "\n")
	for _, raw := range lines {
		ln := strings.TrimSpace(raw)
		if ln == "" {
			continue
		}
		lo, hi, dst, ok := parseRangeLine(ln)
		if !ok {
			continue
		}
		if c.codeLen == 0 {
			c.codeLen = hexDigitsLen(ln)
		}
		if hi-lo > 65535 {
			continue // 拒绝异常跨度，防 OOM / uint32 回绕死循环
		}
		if dst.array != nil {
			for code := uint64(lo); code <= uint64(hi) && int(code-uint64(lo)) < len(dst.array); code++ {
				c.m[uint32(code)] = dst.array[code-uint64(lo)]
			}
		} else {
			// 起始码 + offset
			base := []rune(dst.single)
			for code := uint64(lo); code <= uint64(hi); code++ {
				off := int(code - uint64(lo))
				rr := make([]rune, len(base))
				copy(rr, base)
				if len(rr) > 0 {
					rr[len(rr)-1] += rune(off)
				}
				c.m[uint32(code)] = string(rr)
			}
		}
	}
}

type rangeDst struct {
	single string
	array  []string
}

func parseRangeLine(ln string) (uint32, uint32, rangeDst, bool) {
	// 找第一段 <hex> <hex>
	hexes := make([][2]int, 0, 4)
	for i := 0; i < len(ln); i++ {
		if ln[i] == '<' {
			j := strings.IndexByte(ln[i:], '>')
			if j < 0 {
				break
			}
			hexes = append(hexes, [2]int{i + 1, i + j})
			i = i + j
		}
	}
	if len(hexes) < 3 {
		return 0, 0, rangeDst{}, false
	}
	loStr := ln[hexes[0][0]:hexes[0][1]]
	hiStr := ln[hexes[1][0]:hexes[1][1]]
	lo, e1 := strconv.ParseUint(loStr, 16, 32)
	hi, e2 := strconv.ParseUint(hiStr, 16, 32)
	if e1 != nil || e2 != nil || hi < lo {
		return 0, 0, rangeDst{}, false
	}
	// 数组形式：'[' 出现在第二个 hex 之后（兼容 '[ <0041>' 中括号与 hex 间有空白）
	if open := strings.Index(ln, "["); open >= 0 && open > hexes[1][1] {
		var arr []string
		for k := 2; k < len(hexes); k++ {
			arr = append(arr, decodeUTF16BE(ln[hexes[k][0]:hexes[k][1]]))
		}
		return uint32(lo), uint32(hi), rangeDst{array: arr}, true
	}
	// 单目标
	return uint32(lo), uint32(hi), rangeDst{single: decodeUTF16BE(ln[hexes[2][0]:hexes[2][1]])}, true
}

func hexDigitsLen(s string) int {
	for i := 0; i < len(s); i++ {
		if s[i] == '<' {
			j := strings.IndexByte(s[i:], '>')
			if j < 0 {
				return 2
			}
			return (j - 1) / 2
		}
	}
	return 2
}

// hexTokens 提取字符串中所有 <hex> 的十六进制内容。
func hexTokens(s string) []string {
	var out []string
	for i := 0; i < len(s); i++ {
		if s[i] == '<' {
			j := strings.IndexByte(s[i:], '>')
			if j < 0 {
				break
			}
			tok := strings.TrimSpace(s[i+1 : i+j])
			if _, err := hex.DecodeString(padHex(tok)); err == nil && len(tok) > 0 {
				out = append(out, tok)
			}
			i = i + j
		}
	}
	return out
}

func padHex(s string) string {
	if len(s)%2 == 1 {
		return s + "0"
	}
	if len(s) == 0 {
		return "00"
	}
	return s
}

func decodeUTF16BE(h string) string {
	b, err := hex.DecodeString(padHex(h))
	if err != nil {
		return ""
	}
	if len(b)%2 == 1 {
		b = append(b, 0)
	}
	u := make([]uint16, len(b)/2)
	for i := 0; i < len(u); i++ {
		u[i] = uint16(b[i*2])<<8 | uint16(b[i*2+1])
	}
	return string(utf16.Decode(u))
}

// decodeBytes16BE 把原始字节按 UTF-16BE 解码。
func decodeBytes16BE(b []byte) string {
	if len(b)%2 == 1 {
		b = b[:len(b)-1]
	}
	u := make([]uint16, len(b)/2)
	for i := 0; i < len(u); i++ {
		u[i] = uint16(b[i*2])<<8 | uint16(b[i*2+1])
	}
	return string(utf16.Decode(u))
}

// decode 使用 CMap 解码一段字符串字节，返回文本与是否存在未映射码位。
func (c *cmap) decode(b []byte) (string, bool) {
	n := c.codeLen
	if n <= 0 {
		n = 2
	}
	var sb bytes.Buffer
	unmapped := false
	for i := 0; i+n <= len(b); i += n {
		var code uint32
		for k := 0; k < n; k++ {
			code = code<<8 | uint32(b[i+k])
		}
		if s, ok := c.m[code]; ok {
			sb.WriteString(s)
		} else {
			unmapped = true
		}
	}
	return sb.String(), unmapped
}
