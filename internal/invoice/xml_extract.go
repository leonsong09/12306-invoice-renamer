package invoice

import (
	"bytes"

	"TrainTicketsTool/internal/pdftext"
)

var xmlRootNames = []string{"EInvoice", "xbrl", "xbrli:xbrl"}

// ExtractXMLPayload 从任意字节中定位一段以 EInvoice / xbrl / xbrli:xbrl 为根的 XML。
func ExtractXMLPayload(data []byte) ([]byte, bool) {
	if bytes.HasPrefix(data, []byte{0xEF, 0xBB, 0xBF}) {
		data = data[3:]
	}
	for _, name := range xmlRootNames {
		pattern := []byte("<" + name)
		pos := 0
		for pos < len(data) {
			rel := bytes.Index(data[pos:], pattern)
			if rel < 0 {
				break
			}
			abs := pos + rel
			after := abs + len(pattern)
			if after < len(data) && !isXMLNameEnd(data[after]) {
				pos = abs + 1
				continue
			}
			gt := findTagEnd(data, after)
			if gt < 0 {
				break
			}
			if data[gt-1] == '/' {
				return data[abs : gt+1], true
			}
			closeTag := []byte("</" + name + ">")
			relEnd := bytes.Index(data[gt:], closeTag)
			if relEnd < 0 {
				pos = abs + 1
				continue
			}
			end := gt + relEnd + len(closeTag)
			return data[abs:end], true
		}
	}
	return nil, false
}

func isXMLNameEnd(b byte) bool {
	switch b {
	case ' ', '\t', '\r', '\n', '>', '/':
		return true
	}
	return false
}

func findTagEnd(data []byte, from int) int {
	var quote byte
	for i := from; i < len(data); i++ {
		c := data[i]
		if quote != 0 {
			if c == quote {
				quote = 0
			}
			continue
		}
		switch c {
		case '"', '\'':
			quote = c
		case '>':
			return i
		}
	}
	return -1
}

// ExtractXMLFromPDF 从 PDF 中提取内嵌 XML：优先明文，其次 /EmbeddedFile 附件。
// 附件是否压缩由读取器按 /Filter 自动判断（修复旧版强制 Flate 解压的问题）。
func ExtractXMLFromPDF(pdfBytes []byte) ([]byte, bool) {
	if x, ok := ExtractXMLPayload(pdfBytes); ok {
		return x, true
	}
	files, err := pdftext.ExtractEmbeddedFiles(pdfBytes)
	if err != nil {
		return nil, false
	}
	for _, f := range files {
		if x, ok := ExtractXMLPayload(f); ok {
			return x, true
		}
	}
	return nil, false
}
