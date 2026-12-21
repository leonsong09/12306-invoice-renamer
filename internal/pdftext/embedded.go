package pdftext

import (
	"errors"
	"strings"
)

// ExtractEmbeddedFiles 返回 PDF 中所有 /Type /EmbeddedFile 附件的解码后内容。
func ExtractEmbeddedFiles(pdfBytes []byte) ([][]byte, error) {
	store, err := ParseStore(pdfBytes)
	if err != nil {
		return nil, err
	}
	var out [][]byte
	for _, o := range store.All() {
		if !o.HasStream {
			continue
		}
		if !strings.EqualFold(keyName(o.Dict, "/Type"), "EmbeddedFile") {
			continue
		}
		b, err := store.StreamBytes(o)
		if err != nil || len(b) == 0 {
			continue
		}
		out = append(out, b)
	}
	if len(out) == 0 {
		return nil, errors.New("未找到 EmbeddedFile")
	}
	return out, nil
}
