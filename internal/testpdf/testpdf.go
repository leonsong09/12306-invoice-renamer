// Package testpdf 在内存中构造合成 PDF 夹具（仅用于测试、演示与冒烟）。
// 不包含任何真实票据数据。
package testpdf

import (
	"bytes"
	"compress/zlib"
	"fmt"
	"sort"
	"strings"
	"unicode/utf16"
)

func flate(in []byte) []byte {
	var buf bytes.Buffer
	w := zlib.NewWriter(&buf)
	_, _ = w.Write(in)
	_ = w.Close()
	return buf.Bytes()
}

type builder struct {
	objs map[int][]byte
}

func newBuilder() *builder { return &builder{objs: make(map[int][]byte)} }

func (b *builder) setStr(num int, body string) {
	b.objs[num] = []byte(body)
}

func (b *builder) setStream(num int, dict string, data []byte, useFlate bool) {
	d := data
	filt := ""
	if useFlate {
		d = flate(data)
		filt = "/Filter /FlateDecode "
	}
	var buf bytes.Buffer
	fmt.Fprintf(&buf, "<< %s%s /Length %d >>\nstream\n", dict, filt, len(d))
	buf.Write(d)
	buf.WriteString("\nendstream")
	b.objs[num] = buf.Bytes()
}

func (b *builder) render(rootNum int) []byte {
	var nums []int
	for n := range b.objs {
		nums = append(nums, n)
	}
	sort.Ints(nums)
	var out bytes.Buffer
	out.WriteString("%PDF-1.5\n%\xe2\xe3\xcf\xd3\n")
	offsets := make(map[int]int, len(nums))
	for _, n := range nums {
		offsets[n] = out.Len()
		fmt.Fprintf(&out, "%d 0 obj\n", n)
		out.Write(b.objs[n])
		out.WriteString("\nendobj\n")
	}
	xrefPos := out.Len()
	maxNum := 0
	for _, n := range nums {
		if n > maxNum {
			maxNum = n
		}
	}
	fmt.Fprintf(&out, "xref\n0 %d\n0000000000 65535 f \n", maxNum+1)
	for i := 1; i <= maxNum; i++ {
		if off, ok := offsets[i]; ok {
			fmt.Fprintf(&out, "%010d 00000 n \n", off)
		} else {
			out.WriteString("0000000000 65535 f \n")
		}
	}
	fmt.Fprintf(&out, "trailer\n<< /Size %d /Root %d 0 R >>\nstartxref\n%d\n%%%%EOF\n", maxNum+1, rootNum, xrefPos)
	return out.Bytes()
}

type cidTable struct {
	ids    map[rune]int
	runes  []rune
	byRune []int
}

func buildCID(lines []string) *cidTable {
	ct := &cidTable{ids: make(map[rune]int)}
	for _, ln := range lines {
		for _, r := range ln {
			if _, ok := ct.ids[r]; !ok {
				ct.ids[r] = len(ct.runes) + 1
				ct.runes = append(ct.runes, r)
			}
		}
	}
	return ct
}

func (ct *cidTable) encodeLine(s string) string {
	var sb strings.Builder
	for _, r := range s {
		fmt.Fprintf(&sb, "%04X", ct.ids[r])
	}
	return sb.String()
}

func toUnicodeCMap(ct *cidTable) []byte {
	var sb strings.Builder
	sb.WriteString("/CIDInit /ProcSet findresource begin\n12 dict begin\nbegincmap\n")
	sb.WriteString("/CIDSystemInfo << /Registry (Adobe) /Ordering (UCS) /Supplement 0 >> def\n")
	sb.WriteString("/CMapName /Adobe-Identity-UCS def\n/CMapType 2 def\n")
	sb.WriteString("1 begincodespacerange\n<0000> <FFFF>\nendcodespacerange\n")
	// 前一半 bfchar，后一半 bfrange 以覆盖两种语法
	n := len(ct.runes)
	half := n / 2
	if half > 0 {
		fmt.Fprintf(&sb, "%d beginbfchar\n", half)
		for i := 0; i < half; i++ {
			fmt.Fprintf(&sb, "<%04X> <%s>\n", ct.ids[ct.runes[i]], utf16Hex(ct.runes[i]))
		}
		sb.WriteString("endbfchar\n")
	}
	if n-half > 0 {
		fmt.Fprintf(&sb, "%d beginbfrange\n", n-half)
		for i := half; i < n; i++ {
			fmt.Fprintf(&sb, "<%04X> <%04X> <%s>\n", ct.ids[ct.runes[i]], ct.ids[ct.runes[i]], utf16Hex(ct.runes[i]))
		}
		sb.WriteString("endbfrange\n")
	}
	sb.WriteString("endcmap\nCMapName currentdict /CMap defineresource pop\nend\nend\n")
	return []byte(sb.String())
}

func utf16Hex(r rune) string {
	u := utf16.Encode([]rune{r})
	var sb strings.Builder
	for _, v := range u {
		fmt.Fprintf(&sb, "%04X", v)
	}
	return sb.String()
}

// SimpleTextPDF 生成带 Type0/Identity-H 字体与 ToUnicode CMap 的单页 PDF。
// 文本按行分别写入，便于抽取器按 Y 聚行还原。
func SimpleTextPDF(lines []string) []byte {
	return buildTextPDF(lines, false)
}

// ObjStmTextPDF 生成 PDF 1.5 对象流版本：字体字典放在 /ObjStm 中，用于验证展开逻辑。
func ObjStmTextPDF(lines []string) []byte {
	return buildTextPDF(lines, true)
}

// NoToUnicodeTextPDF 生成缺少 ToUnicode 的 CID 字体 PDF（应明确报错）。
func NoToUnicodeTextPDF(lines []string) []byte {
	b := newBuilder()
	ct := buildCID(lines)
	var content strings.Builder
	for i, ln := range lines {
		fmt.Fprintf(&content, "BT /F1 12 Tf 1 0 0 1 50 %d Tm <%s> Tj ET\n", 760-i*22, ct.encodeLine(ln))
	}
	b.setStr(1, "<< /Type /Catalog /Pages 2 0 R >>")
	b.setStr(2, "<< /Type /Pages /Kids [3 0 R] /Count 1 >>")
	b.setStr(3, "<< /Type /Page /Parent 2 0 R /MediaBox [0 0 595 842] /Resources << /Font << /F1 4 0 R >> >> /Contents 5 0 R >>")
	b.setStr(4, "<< /Type /Font /Subtype /Type0 /BaseFont /TestCID /Encoding /Identity-H >>")
	b.setStream(5, "", []byte(content.String()), true)
	return b.render(1)
}

func buildTextPDF(lines []string, useObjStm bool) []byte {
	b := newBuilder()
	ct := buildCID(lines)

	var content strings.Builder
	for i, ln := range lines {
		fmt.Fprintf(&content, "BT /F1 12 Tf 1 0 0 1 50 %d Tm <%s> Tj ET\n", 760-i*22, ct.encodeLine(ln))
	}

	b.setStr(1, "<< /Type /Catalog /Pages 2 0 R >>")
	b.setStr(2, "<< /Type /Pages /Kids [3 0 R] /Count 1 >>")
	b.setStr(3, "<< /Type /Page /Parent 2 0 R /MediaBox [0 0 595 842] /Resources << /Font << /F1 4 0 R >> >> /Contents 5 0 R >>")
	b.setStream(5, "", []byte(content.String()), true)
	b.setStr(6, "<< /Type /Font /Subtype /CIDFontType2 /BaseFont /TestCID /Encoding /Identity-H /DW 1000 >>")
	b.setStream(7, "", toUnicodeCMap(ct), true)

	fontDict := "<< /Type /Font /Subtype /Type0 /BaseFont /TestCID /Encoding /Identity-H /DescendantFonts [6 0 R] /ToUnicode 7 0 R >>"
	if !useObjStm {
		b.setStr(4, fontDict)
		return b.render(1)
	}

	// 把字体字典（对象 4）塞进对象流 8
	body := fontDict
	header := "4 0 "
	first := len(header)
	objStmData := []byte(header + body)
	b.setStream(8, "/Type /ObjStm /N 1 /First "+fmt.Sprint(first)+" ", objStmData, true)
	return b.render(1)
}

// EmbeddedXMLPDF 生成内嵌 /Type /EmbeddedFile 附件的 PDF。
// useFlate=false 时附件不压缩，用于验证「无 /Filter 不解压」的修复。
func EmbeddedXMLPDF(xml []byte, useFlate bool) []byte {
	b := newBuilder()
	b.setStr(1, "<< /Type /Catalog /Pages 2 0 R >>")
	b.setStr(2, "<< /Type /Pages /Kids [3 0 R] /Count 1 >>")
	b.setStr(3, "<< /Type /Page /Parent 2 0 R /MediaBox [0 0 595 842] >>")
	b.setStream(4, "/Type /EmbeddedFile /Subtype /text#2Fxml ", xml, useFlate)
	return b.render(1)
}

// PlainXMLPDF 生成把 XML 明文直接放在 PDF 字节流中的夹具（兼容旧版 12306 样本形态）。
func PlainXMLPDF(xml string) []byte {
	return []byte("%PDF-1.7\nstream\n" + xml + "\nendstream\n%%EOF\n")
}

// EncryptedPDF 生成带 /Encrypt 标记的 PDF（应报 ErrEncryptedPDF）。
func EncryptedPDF() []byte {
	return []byte("%PDF-1.7\n1 0 obj\n<< /Type /Catalog >>\nendobj\ntrailer\n<< /Root 1 0 R /Encrypt 9 0 R >>\n%%EOF\n")
}

// ScannedPDF 生成仅含图形、无文本的 PDF（应报 ErrNoExtractableText）。
func ScannedPDF() []byte {
	b := newBuilder()
	b.setStr(1, "<< /Type /Catalog /Pages 2 0 R >>")
	b.setStr(2, "<< /Type /Pages /Kids [3 0 R] /Count 1 >>")
	b.setStr(3, "<< /Type /Page /Parent 2 0 R /MediaBox [0 0 595 842] /Contents 4 0 R >>")
	b.setStream(4, "", []byte("0 0 100 100 re f\n"), true)
	return b.render(1)
}

func contentLines(ct *cidTable, lines []string) string {
	var sb strings.Builder
	for i, ln := range lines {
		fmt.Fprintf(&sb, "BT /F1 12 Tf 1 0 0 1 50 %d Tm <%s> Tj ET\n", 760-i*22, ct.encodeLine(ln))
	}
	return sb.String()
}

// MultiContentTextPDF 生成 /Contents 为间接引用数组（[5 0 R 10 0 R]）的单页 PDF。
func MultiContentTextPDF(lines []string) []byte {
	b := newBuilder()
	ct := buildCID(lines)
	mid := len(lines) / 2
	var c1, c2 string
	c1 = contentLines(ct, lines[:mid])
	c2 = contentLines(ct, lines[mid:])
	b.setStr(1, "<< /Type /Catalog /Pages 2 0 R >>")
	b.setStr(2, "<< /Type /Pages /Kids [3 0 R] /Count 1 >>")
	b.setStr(3, "<< /Type /Page /Parent 2 0 R /MediaBox [0 0 595 842] /Resources << /Font << /F1 4 0 R >> >> /Contents [5 0 R 10 0 R] >>")
	b.setStr(4, "<< /Type /Font /Subtype /Type0 /BaseFont /TestCID /Encoding /Identity-H /ToUnicode 7 0 R >>")
	b.setStream(5, "", []byte(c1), true)
	b.setStream(7, "", toUnicodeCMap(ct), true)
	b.setStream(10, "", []byte(c2), true)
	return b.render(1)
}

// TwoPageTextPDF 生成两页 PDF（/Kids [3 0 R 10 0 R]），每页独立内容流，共用一个字体。
func TwoPageTextPDF(p1 []string, p2 []string) []byte {
	b := newBuilder()
	all := append(append([]string{}, p1...), p2...)
	ct := buildCID(all)
	b.setStr(1, "<< /Type /Catalog /Pages 2 0 R >>")
	b.setStr(2, "<< /Type /Pages /Kids [3 0 R 10 0 R] /Count 2 >>")
	b.setStr(3, "<< /Type /Page /Parent 2 0 R /MediaBox [0 0 595 842] /Resources << /Font << /F1 4 0 R >> >> /Contents 5 0 R >>")
	b.setStr(4, "<< /Type /Font /Subtype /Type0 /BaseFont /TestCID /Encoding /Identity-H /ToUnicode 7 0 R >>")
	b.setStream(5, "", []byte(contentLines(ct, p1)), true)
	b.setStream(7, "", toUnicodeCMap(ct), true)
	b.setStr(10, "<< /Type /Page /Parent 2 0 R /MediaBox [0 0 595 842] /Resources << /Font << /F1 4 0 R >> >> /Contents 11 0 R >>")
	b.setStream(11, "", []byte(contentLines(ct, p2)), true)
	return b.render(1)
}
