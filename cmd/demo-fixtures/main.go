// Command demo-fixtures 生成一组「合成」示例票据，用于演示与冒烟（不含任何真实票据数据）。
// 用法: go run ./cmd/demo-fixtures -out <目录>
package main

import (
	"archive/zip"
	"bytes"
	"flag"
	"fmt"
	"os"
	"path/filepath"

	"TrainTicketsTool/internal/testpdf"
)

const trainXML = `<xbrl xmlns:rai="urn:rai"><rai:TravelDate>2026-02-11</rai:TravelDate><rai:DateOfIssue>2026-02-28</rai:DateOfIssue><rai:DepartureStation>三门峡南</rai:DepartureStation><rai:DestinationStation>郑州</rai:DestinationStation><rai:ElectronicInvoiceNumber>26112000000011112222</rai:ElectronicInvoiceNumber></xbrl>`

const trainXML3 = `<xbrl xmlns:rai="urn:rai"><rai:TravelDate>2026-02-25</rai:TravelDate><rai:DateOfIssue>2026-02-28</rai:DateOfIssue><rai:DepartureStation>郑州东</rai:DepartureStation><rai:DestinationStation>北京西</rai:DestinationStation><rai:ElectronicInvoiceNumber>26112000000099990000</rai:ElectronicInvoiceNumber></xbrl>`

const trainXML2 = `<xbrl xmlns:rai="urn:rai"><rai:TravelDate>2026-02-24</rai:TravelDate><rai:DateOfIssue>2026-02-28</rai:DateOfIssue><rai:DepartureStation>郑州东</rai:DepartureStation><rai:DestinationStation>三门峡南</rai:DestinationStation><rai:ElectronicInvoiceNumber>26112000000033334444</rai:ElectronicInvoiceNumber></xbrl>`

// 国家税务总局数电票 XML（结构化字段：IssueTime / SellerName / TotalTax-includedAmount / InvoiceNumber）
const einvoiceHotel = `<?xml version="1.0" encoding="UTF-8"?>
<EInvoice xmlns="http://www.chinatax.gov.cn/eInvoice">
  <Header><EIid>26112000000055556666</EIid></Header>
  <EInvoiceData>
    <SellerInformation><Name>北京如家酒店管理有限公司</Name></SellerInformation>
    <BuyerInformation><Name>张三</Name></BuyerInformation>
    <BasicInformation>
      <InvoiceType>电子发票（普通发票）</InvoiceType>
      <InvoiceNumber>26112000000055556666</InvoiceNumber>
      <IssueTime>2026-02-22</IssueTime>
      <TotalTax-includedAmount>520.00</TotalTax-includedAmount>
    </BasicInformation>
  </EInvoiceData>
</EInvoice>`

const einvoiceMeal = `<?xml version="1.0" encoding="UTF-8"?>
<EInvoice xmlns="http://www.chinatax.gov.cn/eInvoice">
  <Header><EIid>26112000000077778888</EIid></Header>
  <EInvoiceData>
    <SellerInformation><Name>上海某某餐饮有限公司</Name></SellerInformation>
    <BuyerInformation><Name>张三</Name></BuyerInformation>
    <BasicInformation>
      <InvoiceType>电子发票（普通发票）</InvoiceType>
      <InvoiceNumber>26112000000077778888</InvoiceNumber>
      <IssueTime>2026-02-21</IssueTime>
      <TotalTax-includedAmount>128.50</TotalTax-includedAmount>
    </BasicInformation>
  </EInvoiceData>
</EInvoice>`

func main() {
	out := flag.String("out", "input", "输出目录")
	includeInvalid := flag.Bool("include-invalid", false, "额外生成一个图片型（无文字层）PDF 作为失败示例")
	flag.Parse()
	if err := os.MkdirAll(*out, 0o755); err != nil {
		fail(err)
	}

	didi := testpdf.SimpleTextPDF([]string{
		"滴滴出行-电子行程单",
		"行程人：张三",
		"手机号：138****0000",
		"申请日期：2026-02-24",
		"行程起止日期：2026-02-20 至 2026-02-24",
		"行程单号：DD202602240001",
		"共 3 笔行程",
		"合计金额：86.40元",
	})

	files := map[string][]byte{
		"12306_1234567890_铁路电子发票.pdf": testpdf.EmbeddedXMLPDF([]byte(trainXML), true),
		"12306_0987654321_铁路电子发票.pdf": testpdf.EmbeddedXMLPDF([]byte(trainXML2), true),
		"数电票_住宿_待报销.pdf":              testpdf.EmbeddedXMLPDF([]byte(einvoiceHotel), true),
		"数电票_餐饮_待报销.xml":              []byte(einvoiceMeal),
		"滴滴出行行程报销单_0224.pdf":          didi,
		"滴滴出行行程报销单_0224_副本.pdf":       didi, // 内容完全一致 → 触发内容哈希去重
	}
	if *includeInvalid {
		files["扫描件_无文字层.pdf"] = testpdf.ScannedPDF()
	}
	for name, data := range files {
		if err := os.WriteFile(filepath.Join(*out, name), data, 0o644); err != nil {
			fail(err)
		}
	}

	// ZIP：演示从邮件附件 ZIP 内提取
	var inner bytes.Buffer
	iw := zip.NewWriter(&inner)
	w, _ := iw.Create("车票/12306_extra.pdf")
	_, _ = w.Write(testpdf.EmbeddedXMLPDF([]byte(trainXML3), true))
	_ = iw.Close()
	if err := os.WriteFile(filepath.Join(*out, "邮件附件.zip"), inner.Bytes(), 0o644); err != nil {
		fail(err)
	}

	fmt.Printf("已生成 %d 个合成示例文件到 %s\n", len(files)+1, *out)
}

func fail(err error) {
	fmt.Fprintln(os.Stderr, "错误:", err)
	os.Exit(1)
}
