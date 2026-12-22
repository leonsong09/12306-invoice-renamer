package processor

import (
	"archive/zip"
	"bytes"
	"os"
	"path/filepath"
	"testing"

	"TrainTicketsTool/internal/invoice"
	"TrainTicketsTool/internal/testpdf"
)

const (
	xbrlForProcessor = `<xbrl xmlns:rai="urn:rai"><rai:TravelDate>2026-02-24</rai:TravelDate><rai:DateOfIssue>2026-02-28</rai:DateOfIssue><rai:DepartureStation>郑州东</rai:DepartureStation><rai:DestinationStation>三门峡南</rai:DestinationStation><rai:ElectronicInvoiceNumber>1001</rai:ElectronicInvoiceNumber></xbrl>`
	xbrlOtherInvoice = `<xbrl xmlns:rai="urn:rai"><rai:TravelDate>2026-02-24</rai:TravelDate><rai:DateOfIssue>2026-02-28</rai:DateOfIssue><rai:DepartureStation>郑州东</rai:DepartureStation><rai:DestinationStation>三门峡南</rai:DestinationStation><rai:ElectronicInvoiceNumber>1002</rai:ElectronicInvoiceNumber></xbrl>`

	einvoiceXMLForTest = `<?xml version="1.0" encoding="UTF-8"?>
<EInvoice xmlns="http://www.chinatax.gov.cn/eInvoice">
  <EInvoiceData>
    <SellerInformation><Name>北京三快科技有限公司</Name></SellerInformation>
    <BasicInformation>
      <InvoiceNumber>26112000000012345678</InvoiceNumber>
      <IssueTime>2026-02-20</IssueTime>
      <TotalTax-includedAmount>128.50</TotalTax-includedAmount>
    </BasicInformation>
  </EInvoiceData>
</EInvoice>`

	didiAmount = "86.40"
)

func didiPDF() []byte {
	return testpdf.SimpleTextPDF([]string{
		"滴滴出行-电子行程单",
		"行程人：张三",
		"申请日期：2026-02-24",
		"行程起止日期：2026-02-20 至 2026-02-24",
		"共 3 笔行程",
		"合计金额：" + didiAmount + "元",
	})
}

func newLogCollector() *logCollector { return &logCollector{} }

type logCollector struct{ lines []string }

func (c *logCollector) Add(s string) { c.lines = append(c.lines, s) }

func writeFile(t *testing.T, path string, data []byte) {
	t.Helper()
	if err := os.WriteFile(path, data, defaultFileMode); err != nil {
		t.Fatalf("write %s: %v", path, err)
	}
}

func mustRun(t *testing.T, cfg Config) Summary {
	t.Helper()
	sum, err := Run(cfg, newLogCollector().Add)
	if err != nil {
		t.Fatalf("Run error: %v", err)
	}
	return sum
}

func mustStat(t *testing.T, path string) {
	t.Helper()
	if _, err := os.Stat(path); err != nil {
		t.Fatalf("expected output file %s: %v", path, err)
	}
}

func mustNotExist(t *testing.T, path string) {
	t.Helper()
	if _, err := os.Stat(path); err == nil {
		t.Fatalf("did not expect %s", path)
	} else if !os.IsNotExist(err) {
		t.Fatalf("stat %s: %v", path, err)
	}
}

func TestRun_WritesRenamedPDF(t *testing.T) {
	inDir, outDir := t.TempDir(), t.TempDir()
	writeFile(t, filepath.Join(inDir, "a.pdf"), testpdf.PlainXMLPDF(xbrlForProcessor))

	sum := mustRun(t, Config{InputDir: inDir, OutputDir: outDir, DateField: invoice.DateFieldTravel})
	if sum.Found != 1 || sum.Succeeded != 1 || sum.Failed != 0 {
		t.Fatalf("unexpected summary: %+v", sum)
	}
	mustStat(t, filepath.Join(outDir, "2026-02-24-郑州东-三门峡南.pdf"))
	if sum.ByKind["train"] != 1 {
		t.Fatalf("byKind: %+v", sum.ByKind)
	}
}

func TestRun_DateFieldIssue(t *testing.T) {
	inDir, outDir := t.TempDir(), t.TempDir()
	writeFile(t, filepath.Join(inDir, "a.pdf"), testpdf.PlainXMLPDF(xbrlForProcessor))

	sum := mustRun(t, Config{InputDir: inDir, OutputDir: outDir, DateField: invoice.DateFieldIssue})
	if sum.Succeeded != 1 {
		t.Fatalf("unexpected summary: %+v", sum)
	}
	mustStat(t, filepath.Join(outDir, "2026-02-28-郑州东-三门峡南.pdf"))
}

func TestRun_ZipNestedPDF(t *testing.T) {
	inDir, outDir := t.TempDir(), t.TempDir()
	zipPath := filepath.Join(inDir, "multi.zip")
	if err := writeNestedZipWithPDF(zipPath, "inner.zip", "x.pdf", testpdf.PlainXMLPDF(xbrlForProcessor)); err != nil {
		t.Fatalf("write zip: %v", err)
	}

	sum := mustRun(t, Config{InputDir: inDir, OutputDir: outDir, DateField: invoice.DateFieldTravel})
	if sum.Found != 1 || sum.Succeeded != 1 || sum.Failed != 0 {
		t.Fatalf("unexpected summary: %+v", sum)
	}
	mustStat(t, filepath.Join(outDir, "2026-02-24-郑州东-三门峡南.pdf"))
}

func TestRun_CollisionAddsSuffix(t *testing.T) {
	inDir, outDir := t.TempDir(), t.TempDir()
	writeFile(t, filepath.Join(inDir, "a.pdf"), testpdf.PlainXMLPDF(xbrlForProcessor))
	writeFile(t, filepath.Join(inDir, "b.pdf"), testpdf.PlainXMLPDF(xbrlOtherInvoice))

	sum := mustRun(t, Config{InputDir: inDir, OutputDir: outDir, DateField: invoice.DateFieldTravel})
	if sum.Found != 2 || sum.Succeeded != 2 || sum.Failed != 0 {
		t.Fatalf("unexpected summary: %+v", sum)
	}
	mustStat(t, filepath.Join(outDir, "2026-02-24-郑州东-三门峡南.pdf"))
	mustStat(t, filepath.Join(outDir, "2026-02-24-郑州东-三门峡南-2.pdf"))
}

func TestRun_DedupSameContentInDirs(t *testing.T) {
	inDir, outDir := t.TempDir(), t.TempDir()
	dirA, dirB := filepath.Join(inDir, "a"), filepath.Join(inDir, "b")
	if err := os.MkdirAll(dirA, defaultDirMode); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(dirB, defaultDirMode); err != nil {
		t.Fatal(err)
	}
	pdf := testpdf.PlainXMLPDF(xbrlForProcessor)
	writeFile(t, filepath.Join(dirA, "same.pdf"), pdf)
	writeFile(t, filepath.Join(dirB, "same.pdf"), pdf)

	sum := mustRun(t, Config{InputDir: inDir, OutputDir: outDir, DateField: invoice.DateFieldTravel})
	if sum.Found != 2 || sum.Succeeded != 1 || sum.Skipped != 1 || sum.Failed != 0 {
		t.Fatalf("unexpected summary: %+v", sum)
	}
	mustStat(t, filepath.Join(outDir, "2026-02-24-郑州东-三门峡南.pdf"))
	mustNotExist(t, filepath.Join(outDir, "2026-02-24-郑州东-三门峡南-2.pdf"))
}

func TestRun_DedupSameContentInZip(t *testing.T) {
	inDir, outDir := t.TempDir(), t.TempDir()
	zipPath := filepath.Join(inDir, "dup.zip")
	pdfBytes := testpdf.PlainXMLPDF(xbrlForProcessor)
	if err := writeZipWithEntries(zipPath, []zipEntry{
		{name: "x/same.pdf", bytes: pdfBytes},
		{name: "y/same.pdf", bytes: pdfBytes},
	}); err != nil {
		t.Fatalf("write zip: %v", err)
	}

	sum := mustRun(t, Config{InputDir: inDir, OutputDir: outDir, DateField: invoice.DateFieldTravel})
	if sum.Found != 2 || sum.Succeeded != 1 || sum.Skipped != 1 || sum.Failed != 0 {
		t.Fatalf("unexpected summary: %+v", sum)
	}
	mustStat(t, filepath.Join(outDir, "2026-02-24-郑州东-三门峡南.pdf"))
	mustNotExist(t, filepath.Join(outDir, "2026-02-24-郑州东-三门峡南-2.pdf"))
}

func TestRun_EInvoiceXMLAndPDFDedupByInvoiceNo(t *testing.T) {
	inDir, outDir := t.TempDir(), t.TempDir()
	writeFile(t, filepath.Join(inDir, "inv.pdf"), testpdf.EmbeddedXMLPDF([]byte(einvoiceXMLForTest), true))
	writeFile(t, filepath.Join(inDir, "inv.xml"), []byte(einvoiceXMLForTest))

	sum := mustRun(t, Config{InputDir: inDir, OutputDir: outDir, DateField: invoice.DateFieldTravel})
	if sum.Found != 2 || sum.Succeeded != 1 || sum.Skipped != 1 || sum.Failed != 0 {
		t.Fatalf("unexpected summary: %+v", sum)
	}
	mustStat(t, filepath.Join(outDir, "2026-02-20-数电票-北京三快科技有限公司-128.50元.pdf"))
	if sum.ByKind["einvoice"] != 1 {
		t.Fatalf("byKind: %+v", sum.ByKind)
	}
}

func TestRun_DidiPDF(t *testing.T) {
	inDir, outDir := t.TempDir(), t.TempDir()
	writeFile(t, filepath.Join(inDir, "didi.pdf"), didiPDF())

	sum := mustRun(t, Config{InputDir: inDir, OutputDir: outDir, DateField: invoice.DateFieldTravel})
	if sum.Succeeded != 1 || sum.Failed != 0 {
		t.Fatalf("unexpected summary: %+v", sum)
	}
	mustStat(t, filepath.Join(outDir, "2026-02-20-滴滴行程单-86.40元.pdf"))
	if sum.ByKind["didi"] != 1 {
		t.Fatalf("byKind: %+v", sum.ByKind)
	}
}

func TestRun_MixedAndGroupByKind(t *testing.T) {
	inDir, outDir := t.TempDir(), t.TempDir()
	writeFile(t, filepath.Join(inDir, "train.pdf"), testpdf.PlainXMLPDF(xbrlForProcessor))
	writeFile(t, filepath.Join(inDir, "invoice.xml"), []byte(einvoiceXMLForTest))
	writeFile(t, filepath.Join(inDir, "trip.pdf"), didiPDF())

	sum := mustRun(t, Config{InputDir: inDir, OutputDir: outDir, DateField: invoice.DateFieldTravel, GroupByKind: true})
	if sum.Found != 3 || sum.Succeeded != 3 || sum.Failed != 0 {
		t.Fatalf("unexpected summary: %+v", sum)
	}
	mustStat(t, filepath.Join(outDir, "火车票", "2026-02-24-郑州东-三门峡南.pdf"))
	mustStat(t, filepath.Join(outDir, "数电票", "2026-02-20-数电票-北京三快科技有限公司-128.50元.xml"))
	mustStat(t, filepath.Join(outDir, "滴滴行程单", "2026-02-20-滴滴行程单-86.40元.pdf"))
	if sum.ByKind["train"] != 1 || sum.ByKind["einvoice"] != 1 || sum.ByKind["didi"] != 1 {
		t.Fatalf("byKind: %+v", sum.ByKind)
	}
}

func TestRun_UnsupportedPDFCountsFailed(t *testing.T) {
	inDir, outDir := t.TempDir(), t.TempDir()
	writeFile(t, filepath.Join(inDir, "random.pdf"), testpdf.SimpleTextPDF([]string{"普通文档", "无票据字段"}))
	writeFile(t, filepath.Join(inDir, "plain.txt"), []byte("ignored"))

	sum := mustRun(t, Config{InputDir: inDir, OutputDir: outDir, DateField: invoice.DateFieldTravel})
	if sum.Found != 1 || sum.Succeeded != 0 || sum.Failed != 1 {
		t.Fatalf("unexpected summary: %+v", sum)
	}
}

func TestRun_SameInputOutputRejected(t *testing.T) {
	dir := t.TempDir()
	if _, err := Run(Config{InputDir: dir, OutputDir: dir, DateField: invoice.DateFieldTravel}, newLogCollector().Add); err == nil {
		t.Fatal("expected error for same input/output dir")
	}
}

func TestRun_OutputInsideInputIsSkipped(t *testing.T) {
	inDir := t.TempDir()
	outDir := filepath.Join(inDir, "out")
	writeFile(t, filepath.Join(inDir, "train.pdf"), testpdf.PlainXMLPDF(xbrlForProcessor))

	sum := mustRun(t, Config{InputDir: inDir, OutputDir: outDir, DateField: invoice.DateFieldTravel})
	if sum.Found != 1 || sum.Succeeded != 1 || sum.Failed != 0 {
		t.Fatalf("unexpected summary: %+v", sum)
	}
	mustStat(t, filepath.Join(outDir, "2026-02-24-郑州东-三门峡南.pdf"))
}

type zipEntry struct {
	name  string
	bytes []byte
}

func writeZipWithEntries(zipPath string, entries []zipEntry) error {
	zipFile, err := os.Create(zipPath)
	if err != nil {
		return err
	}
	zipWriter := zip.NewWriter(zipFile)
	for _, entry := range entries {
		w, err := zipWriter.Create(entry.name)
		if err != nil {
			_ = zipWriter.Close()
			_ = zipFile.Close()
			return err
		}
		if _, err := w.Write(entry.bytes); err != nil {
			_ = zipWriter.Close()
			_ = zipFile.Close()
			return err
		}
	}
	if err := zipWriter.Close(); err != nil {
		_ = zipFile.Close()
		return err
	}
	return zipFile.Close()
}

func writeNestedZipWithPDF(zipPath string, innerZipName string, pdfName string, pdfBytes []byte) error {
	var inner bytes.Buffer
	innerW := zip.NewWriter(&inner)
	f, err := innerW.Create(pdfName)
	if err != nil {
		return err
	}
	if _, err := f.Write(pdfBytes); err != nil {
		return err
	}
	if err := innerW.Close(); err != nil {
		return err
	}

	outFile, err := os.Create(zipPath)
	if err != nil {
		return err
	}
	outerW := zip.NewWriter(outFile)
	zf, err := outerW.Create(innerZipName)
	if err != nil {
		_ = outFile.Close()
		return err
	}
	if _, err := zf.Write(inner.Bytes()); err != nil {
		_ = outFile.Close()
		return err
	}
	if err := outerW.Close(); err != nil {
		_ = outFile.Close()
		return err
	}
	return outFile.Close()
}

func TestNormalizeDateVariants(t *testing.T) {
	cases := map[string]string{
		"2026-02-22":                    "2026-02-22",
		"2026/2/2":                      "2026-02-02",
		"2026.2.2":                      "2026-02-02",
		"2026.2.22 08:00":               "2026-02-22",
		"20260222":                      "2026-02-22",
		"2026-02-22 14:30:25":           "2026-02-22",
		"2026-02-22T14:30:25":           "2026-02-22",
		"2026-02-22 14:30":              "2026-02-22",
		"2026年2月22日":                    "2026-02-22",
		"2026年02月22日 14:30:25":          "2026-02-22",
		"2026-02-22 14:30:25.123+08:00": "2026-02-22",
	}
	for in, want := range cases {
		got, err := NormalizeDate(in)
		if err != nil || got != want {
			t.Fatalf("NormalizeDate(%q) = %q, %v; want %q", in, got, err, want)
		}
	}
	if _, err := NormalizeDate("not-a-date"); err == nil {
		t.Fatal("expected error for garbage date")
	}
}

func TestIsChildDirRootDrive(t *testing.T) {
	if !isChildDir(`D:\input`, `D:\`) {
		t.Fatal("D:\\input should be child of D:\\")
	}
	if isChildDir(`D:\`, `D:\`) {
		t.Fatal("same dir is not child")
	}
	if isChildDir(`E:\input`, `D:\`) {
		t.Fatal("other drive is not child")
	}
}

func TestSanitizeFileNamePartStripsControlChars(t *testing.T) {
	got := SanitizeFileNamePart("a\x00b\nc")
	if got != "ab c" {
		t.Fatalf("got %q", got)
	}
	if TruncateRunes("一二三四五六七八九十", 4) != "一二三四" {
		t.Fatalf("TruncateRunes failed: %q", TruncateRunes("一二三四五六七八九十", 4))
	}
}

func TestRun_EInvoiceIssueTimeWithClock(t *testing.T) {
	inDir := t.TempDir()
	outDir := t.TempDir()
	xml := `<?xml version="1.0" encoding="UTF-8"?><EInvoice><EInvoiceData><SellerInformation><Name>测试酒店</Name></SellerInformation><BasicInformation><TotalTax-includedAmount>88.00</TotalTax-includedAmount><InvoiceNumber>26112000000000000001</InvoiceNumber><IssueTime>2026-02-22 14:30:25</IssueTime></BasicInformation></EInvoiceData></EInvoice>`
	writeFile(t, filepath.Join(inDir, "inv.xml"), []byte(xml))
	logs := newLogCollector()
	sum, err := Run(Config{InputDir: inDir, OutputDir: outDir, DateField: invoice.DateFieldTravel}, logs.Add)
	if err != nil {
		t.Fatal(err)
	}
	if sum.Succeeded != 1 {
		t.Fatalf("sum=%+v logs=%v", sum, logs.lines)
	}
	outPath := filepath.Join(outDir, "2026-02-22-数电票-测试酒店-88.00元.xml")
	if _, err := os.Stat(outPath); err != nil {
		t.Fatalf("expected %s: %v (logs=%v)", outPath, err, logs.lines)
	}
}
