package invoice

import (
	"errors"
	"testing"

	"TrainTicketsTool/internal/pdftext"
	"TrainTicketsTool/internal/testpdf"
)

const trainXbrl = `<xbrl xmlns:rai="urn:rai"><rai:TravelDate>2026-02-11</rai:TravelDate><rai:DateOfIssue>2026-02-28</rai:DateOfIssue><rai:DepartureStation>三门峡南</rai:DepartureStation><rai:DestinationStation>郑州</rai:DestinationStation></xbrl>`

const einvoiceXML = `<?xml version="1.0" encoding="UTF-8"?>
<EInvoice xmlns="http://www.chinatax.gov.cn/eInvoice">
  <Header><EIid>26112000000012345678</EIid></Header>
  <EInvoiceData>
    <SellerInformation><Name>北京三快科技有限公司</Name></SellerInformation>
    <BuyerInformation><Name>张三</Name></BuyerInformation>
    <BasicInformation>
      <InvoiceType>电子发票（普通发票）</InvoiceType>
      <InvoiceNumber>26112000000012345678</InvoiceNumber>
      <IssueTime>2026-02-20</IssueTime>
      <TotalTax-includedAmount>128.50</TotalTax-includedAmount>
    </BasicInformation>
  </EInvoiceData>
</EInvoice>`

func TestParseTrainPlainPDF(t *testing.T) {
	rec, err := ParseBytes(".pdf", testpdf.PlainXMLPDF(trainXbrl))
	if err != nil {
		t.Fatalf("err: %v", err)
	}
	if rec.Kind != KindTrain12306 || rec.TravelDate != "2026-02-11" || rec.IssueDate != "2026-02-28" ||
		rec.Departure != "三门峡南" || rec.Destination != "郑州" {
		t.Fatalf("unexpected record: %+v", rec)
	}
}

func TestParseTrainEmbeddedXML(t *testing.T) {
	for _, useFlate := range []bool{true, false} {
		rec, err := ParseBytes(".pdf", testpdf.EmbeddedXMLPDF([]byte(trainXbrl), useFlate))
		if err != nil {
			t.Fatalf("flate=%v err: %v", useFlate, err)
		}
		if rec.Kind != KindTrain12306 || rec.TravelDate != "2026-02-11" || rec.Departure != "三门峡南" {
			t.Fatalf("flate=%v unexpected record: %+v", useFlate, rec)
		}
	}
}

func TestParseEInvoiceXML(t *testing.T) {
	rec, err := ParseBytes(".xml", []byte(einvoiceXML))
	if err != nil {
		t.Fatalf("err: %v", err)
	}
	if rec.Kind != KindEInvoice {
		t.Fatalf("kind=%q", rec.Kind)
	}
	if rec.Date != "2026-02-20" || rec.IssueDate != "2026-02-20" {
		t.Fatalf("date=%q issue=%q", rec.Date, rec.IssueDate)
	}
	if rec.Counterparty != "北京三快科技有限公司" {
		t.Fatalf("seller=%q", rec.Counterparty)
	}
	if rec.Amount != "128.50" {
		t.Fatalf("amount=%q", rec.Amount)
	}
	if rec.InvoiceNo != "26112000000012345678" {
		t.Fatalf("invoiceNo=%q", rec.InvoiceNo)
	}
	if rec.Buyer != "张三" {
		t.Fatalf("buyer=%q", rec.Buyer)
	}
}

func TestParseTrainBuyerPassengerAndTicketPrice(t *testing.T) {
	xml := `<xbrl xmlns:rai="urn:rai"><rai:TravelDate>2026-04-15</rai:TravelDate><rai:DepartureStation>北京南</rai:DepartureStation><rai:DestinationStation>上海虹桥</rai:DestinationStation><rai:BuyerName>某某科技有限公司</rai:BuyerName><rai:PassengerName>张三</rai:PassengerName><rai:TicketPrice>CNY 553.00</rai:TicketPrice></xbrl>`
	rec, err := ParseBytes(".xml", []byte(xml))
	if err != nil {
		t.Fatalf("err: %v", err)
	}
	if rec.Kind != KindTrain12306 || rec.Buyer != "某某科技有限公司" || rec.Passenger != "张三" || rec.Amount != "553.00" {
		t.Fatalf("unexpected record: %+v", rec)
	}
}

func TestNormalizeAmountCurrencyVariants(t *testing.T) {
	cases := map[string]string{
		"￥128.50":      "128.50",
		"CNY 1,234.50": "1234.50",
		"RMB 88":       "88.00",
		"128.50元":      "128.50",
		"1,234.50":     "1234.50",
		"￥ 0":          "0.00",
	}
	for in, want := range cases {
		if got := NormalizeAmount(in); got != want {
			t.Errorf("NormalizeAmount(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestParseEInvoiceEmbeddedXMLPDF(t *testing.T) {
	rec, err := ParseBytes(".pdf", testpdf.EmbeddedXMLPDF([]byte(einvoiceXML), true))
	if err != nil {
		t.Fatalf("err: %v", err)
	}
	if rec.Kind != KindEInvoice || rec.Counterparty != "北京三快科技有限公司" || rec.Amount != "128.50" || rec.Ext != ".pdf" {
		t.Fatalf("unexpected record: %+v", rec)
	}
}

func TestParseEInvoiceXbrlStyle(t *testing.T) {
	xml := `<xbrli:xbrl xmlns:xbrli="http://www.xbrl.org/2003/instance"><inv:IssueTime xmlns:inv="urn:inv">2026-01-05</inv:IssueTime><inv:SellerName xmlns:inv="urn:inv">上海某某餐饮有限公司</inv:SellerName><inv:TotalTaxIncludedAmount xmlns:inv="urn:inv">1,234.50</inv:TotalTaxIncludedAmount><inv:InvoiceNumber xmlns:inv="urn:inv">26310000000000001234</inv:InvoiceNumber></xbrli:xbrl>`
	rec, err := ParseBytes(".xml", []byte(xml))
	if err != nil {
		t.Fatalf("err: %v", err)
	}
	if rec.Kind != KindEInvoice || rec.Amount != "1234.50" || rec.Counterparty != "上海某某餐饮有限公司" {
		t.Fatalf("unexpected record: %+v", rec)
	}
}

var didiLines = []string{
	"滴滴出行-电子行程单",
	"行程人：张三",
	"手机号：138****0000",
	"申请日期：2026-02-24",
	"行程起止日期：2026-02-20 至 2026-02-24",
	"共 3 笔行程",
	"合计金额：86.40元",
}

func TestParseDidiItineraryPDF(t *testing.T) {
	rec, err := ParseBytes(".pdf", testpdf.SimpleTextPDF(didiLines))
	if err != nil {
		t.Fatalf("err: %v", err)
	}
	if rec.Kind != KindDidiTrip {
		t.Fatalf("kind=%q", rec.Kind)
	}
	if rec.Date != "2026-02-20" {
		t.Fatalf("date=%q", rec.Date)
	}
	if rec.Amount != "86.40" {
		t.Fatalf("amount=%q", rec.Amount)
	}
	if rec.Extra != "3笔" {
		t.Fatalf("extra=%q", rec.Extra)
	}
}

func TestParseDidiItineraryObjStmPDF(t *testing.T) {
	rec, err := ParseBytes(".pdf", testpdf.ObjStmTextPDF(didiLines))
	if err != nil {
		t.Fatalf("err: %v", err)
	}
	if rec.Kind != KindDidiTrip || rec.Amount != "86.40" {
		t.Fatalf("unexpected record: %+v", rec)
	}
}

func TestParseDidiLabelAndValueAcrossLines(t *testing.T) {
	lines := []string{"滴滴出行-行程单", "行程日期：2026-02-21", "合计金额：", "45.00元"}
	rec, err := ParseBytes(".pdf", testpdf.SimpleTextPDF(lines))
	if err != nil {
		t.Fatalf("err: %v", err)
	}
	if rec.Date != "2026-02-21" || rec.Amount != "45.00" {
		t.Fatalf("unexpected record: %+v", rec)
	}
}

func TestParseErrors(t *testing.T) {
	if _, err := ParseBytes(".pdf", testpdf.EncryptedPDF()); !errors.Is(err, pdftext.ErrEncryptedPDF) {
		t.Fatalf("encrypted: got %v", err)
	}
	if _, err := ParseBytes(".pdf", testpdf.ScannedPDF()); !errors.Is(err, pdftext.ErrNoExtractableText) {
		t.Fatalf("scanned: got %v", err)
	}
	if _, err := ParseBytes(".xml", []byte(`<root><a>1</a></root>`)); !errors.Is(err, ErrUnknownXML) {
		t.Fatalf("unknown xml: got %v", err)
	}
	if _, err := ParseBytes(".ofd", []byte("x")); !errors.Is(err, ErrUnsupportedExt) {
		t.Fatalf("unsupported ext: got %v", err)
	}
	plain := testpdf.SimpleTextPDF([]string{"普通文档", "没有票据字段"})
	if _, err := ParseBytes(".pdf", plain); !errors.Is(err, ErrUnsupportedDocument) {
		t.Fatalf("unsupported doc: got %v", err)
	}
}

func TestParseBytes_DidiLowercaseCurrency(t *testing.T) {
	for _, lines := range [][]string{
		{"滴滴出行-电子行程单", "行程日期：2026-02-20", "共 12 笔行程，合计 cny 86.40 元"},
		{"滴滴出行-电子行程单", "行程日期：2026-02-20", "金额: rmb 86.40 元"},
	} {
		rec, err := ParseBytes(".pdf", testpdf.SimpleTextPDF(lines))
		if err != nil {
			t.Fatalf("lines=%v err: %v", lines, err)
		}
		if rec.Amount != "86.40" {
			t.Fatalf("lines=%v amount=%q", lines, rec.Amount)
		}
	}
}

func TestParseBytes_DidiCommaAmount(t *testing.T) {
	lines := []string{"滴滴出行-电子行程单", "行程起止日期：2026-02-20 至 2026-02-22", "共 12 笔行程，合计 1,234.50 元"}
	rec, err := ParseBytes(".pdf", testpdf.SimpleTextPDF(lines))
	if err != nil {
		t.Fatalf("err: %v", err)
	}
	if rec.Kind != KindDidiTrip || rec.Amount != "1234.50" || rec.Date != "2026-02-20" {
		t.Fatalf("unexpected record: %+v", rec)
	}
}

func TestParseBytes_DidiCrossMonthRangeTakesFirstDay(t *testing.T) {
	lines := []string{"滴滴出行-电子行程单", "行程起止日期：2026-12-28 至 2027-01-03", "共 4 笔行程", "合计金额：CNY 1,234.50 元"}
	rec, err := ParseBytes(".pdf", testpdf.SimpleTextPDF(lines))
	if err != nil {
		t.Fatalf("err: %v", err)
	}
	if rec.Date != "2026-12-28" || rec.Amount != "1234.50" {
		t.Fatalf("unexpected record: %+v", rec)
	}
}

func TestParseBytes_DidiAmountAcrossThreeLines(t *testing.T) {
	lines := []string{"滴滴出行-电子行程单", "行程日期：2026.1.5", "共 12 笔", "合计", "1,234.50 元"}
	rec, err := ParseBytes(".pdf", testpdf.SimpleTextPDF(lines))
	if err != nil {
		t.Fatalf("err: %v", err)
	}
	if rec.Date != "2026-01-05" || rec.Amount != "1234.50" {
		t.Fatalf("unexpected record: %+v", rec)
	}
}
