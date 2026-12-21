package pdftext

import (
	"errors"
	"strings"
	"testing"

	"TrainTicketsTool/internal/testpdf"
)

var sampleLines = []string{
	"滴滴出行-电子行程单",
	"行程人：张三",
	"申请日期：2026-02-24",
	"共 3 笔行程，合计 86.40 元",
}

func assertContainsAll(t *testing.T, lines []string, want []string) {
	t.Helper()
	joined := strings.Join(lines, "\n")
	for _, w := range want {
		if !strings.Contains(joined, w) {
			t.Fatalf("提取结果缺少 %q，实际：\n%s", w, joined)
		}
	}
}

func TestExtractLines_SimpleCID(t *testing.T) {
	lines, err := ExtractLines(testpdf.SimpleTextPDF(sampleLines))
	if err != nil {
		t.Fatalf("err: %v", err)
	}
	assertContainsAll(t, lines, sampleLines)
}

func TestExtractLines_ObjStm(t *testing.T) {
	lines, err := ExtractLines(testpdf.ObjStmTextPDF(sampleLines))
	if err != nil {
		t.Fatalf("err: %v", err)
	}
	assertContainsAll(t, lines, sampleLines)
}

func TestExtractLines_Encrypted(t *testing.T) {
	_, err := ExtractLines(testpdf.EncryptedPDF())
	if !errors.Is(err, ErrEncryptedPDF) {
		t.Fatalf("want ErrEncryptedPDF, got %v", err)
	}
}

func TestExtractLines_Scanned(t *testing.T) {
	_, err := ExtractLines(testpdf.ScannedPDF())
	if !errors.Is(err, ErrNoExtractableText) {
		t.Fatalf("want ErrNoExtractableText, got %v", err)
	}
}

func TestExtractLines_NoToUnicode(t *testing.T) {
	_, err := ExtractLines(testpdf.NoToUnicodeTextPDF(sampleLines))
	if !errors.Is(err, ErrUnsupportedFontEncode) {
		t.Fatalf("want ErrUnsupportedFontEncode, got %v", err)
	}
}

func TestExtractEmbeddedFiles_Flate(t *testing.T) {
	xml := `<EInvoice><SellerName>测试公司</SellerName></EInvoice>`
	files, err := ExtractEmbeddedFiles(testpdf.EmbeddedXMLPDF([]byte(xml), true))
	if err != nil {
		t.Fatalf("err: %v", err)
	}
	if len(files) != 1 || string(files[0]) != xml {
		t.Fatalf("unexpected embedded files: %q", files)
	}
}

func TestExtractEmbeddedFiles_Uncompressed(t *testing.T) {
	xml := `<EInvoice><SellerName>测试公司</SellerName></EInvoice>`
	files, err := ExtractEmbeddedFiles(testpdf.EmbeddedXMLPDF([]byte(xml), false))
	if err != nil {
		t.Fatalf("err: %v", err)
	}
	if len(files) != 1 || string(files[0]) != xml {
		t.Fatalf("unexpected embedded files: %q", files)
	}
}

func TestExtractLines_MultiContent(t *testing.T) {
	got, err := ExtractLines(testpdf.MultiContentTextPDF(sampleLines))
	if err != nil {
		t.Fatalf("err: %v", err)
	}
	assertContainsAll(t, got, sampleLines)
}

func TestExtractLines_TwoPages(t *testing.T) {
	p1 := []string{"第一页 火车票", "2026-02-24"}
	p2 := []string{"第二页 行程单", "合计金额：86.40元"}
	got, err := ExtractLines(testpdf.TwoPageTextPDF(p1, p2))
	if err != nil {
		t.Fatalf("err: %v", err)
	}
	assertContainsAll(t, got, append(p1, p2...))
}

func TestParseCMap_HugeRangeRejected(t *testing.T) {
	cm := parseCMap([]byte("3 begincodespacerange\n<0000> <FFFF>\nendcodespacerange\n1 beginbfrange\n<0000> <FFFFFFFF> <0041>\nendbfrange\n"))
	if len(cm.m) != 0 {
		t.Fatalf("huge bfrange should be rejected, got %d entries", len(cm.m))
	}
}

func TestExtractLines_MalformedNoPanic(t *testing.T) {
	full := testpdf.SimpleTextPDF(sampleLines)
	cases := [][]byte{
		nil,
		{},
		[]byte("%PDF-1.5"),
		[]byte("%PDF-1.5\n1 0 obj\n<< /Type /Page >>\nendobj\n"),
		full[:len(full)/2],
		[]byte("%PDF-1.5\nstream\n\nendstream\n%%EOF"),
	}
	for i, c := range cases {
		_, _ = ExtractLines(c)
		_ = i
	}
}
