package invoice

import (
	"fmt"
	"strings"

	"TrainTicketsTool/internal/pdftext"
)

// ParseBytes 按内容嗅探解析一张票据（ext 仅用于初筛：.pdf / .xml）。
func ParseBytes(ext string, data []byte) (Record, error) {
	ext = strings.ToLower(strings.TrimSpace(ext))
	switch ext {
	case ".xml":
		raw, ok := ExtractXMLPayload(data)
		if !ok {
			return Record{}, ErrUnknownXML
		}
		return ParseXMLRecord(raw, ext)
	case ".pdf":
		// 1) 优先内嵌 XML/XBRL：滴滴电子发票（数电票）在 PDF 内带 <EInvoice>，直接判为数电票
		if xmlPayload, ok := ExtractXMLFromPDF(data); ok {
			if rec, err := ParseXMLRecord(xmlPayload, ext); err == nil {
				return rec, nil
			}
		}
		// 2) 退回文本抽取，识别滴滴行程单
		lines, err := pdftext.ExtractLines(data)
		if err != nil {
			return Record{}, err
		}
		if IsDidiItinerary(lines) {
			return ParseDidiLines(lines, ext)
		}
		return Record{}, fmt.Errorf("%w（已提取 %d 行文本，但未匹配任何受支持票据）", ErrUnsupportedDocument, len(lines))
	default:
		return Record{}, ErrUnsupportedExt
	}
}
