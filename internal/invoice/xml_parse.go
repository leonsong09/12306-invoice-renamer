package invoice

import (
	"bytes"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"math"
	"strconv"
	"strings"
)

// aliasOrder 定义各逻辑字段的标签别名及优先级（越靠前越优先）。
// 同时覆盖国家税务总局 <EInvoice> 规范（IssueTime / SellerName / TotalTax-includedAmount）
// 与财政部 <xbrl>/<xbrli:xbrl> 规范（NameOfSeller / TotalTaxIncludedAmount 等）。
var aliasOrder = map[string][]string{
	"travel_date":  {"TravelDate"},
	"issue_date":   {"IssueTime", "IssueDate", "DateOfIssue", "BillingDate", "InvoiceDate"},
	"departure":    {"DepartureStation", "Departure", "FromStation"},
	"destination":  {"DestinationStation", "Destination", "ToStation"},
	"seller":       {"SellerName", "NameOfSeller", "SalesName", "SalerName", "SellerTitle"},
	"buyer":        {"BuyerName", "NameOfBuyer", "BuyerTitle"},
	"passenger":    {"PassengerName", "TravellerName", "TravelerName", "Passenger"},
	"amount":       {"TotalTax-includedAmount", "TotalTaxIncludedAmount", "TotalTaxInclusiveAmount", "TotalAmountIncludingTax", "AmountInFigures", "TaxIncludedAmount", "TotalAmount", "Fare", "TicketPrice"},
	"invoice_no":   {"InvoiceNumber", "ElectronicInvoiceNumber", "NumberOfInvoice", "InvoiceNo"},
	"invoice_type": {"InvoiceType"},
}

type xmlScan struct {
	root  string
	vals  map[string]string
	ranks map[string]int
}

func newXMLScan() *xmlScan {
	return &xmlScan{vals: make(map[string]string), ranks: make(map[string]int)}
}

func (s *xmlScan) assign(field, text string, rank int) {
	if text == "" {
		return
	}
	cur, exists := s.ranks[field]
	if !exists || rank < cur {
		s.ranks[field] = rank
		s.vals[field] = text
	}
}

func (s *xmlScan) assignByLocal(local, ctx, text string) {
	for field, aliases := range aliasOrder {
		for rank, a := range aliases {
			if local == a {
				s.assign(field, text, rank)
			}
		}
	}
	if local == "Name" {
		switch {
		case strings.Contains(ctx, "Seller"):
			s.assign("seller", text, 50)
		case strings.Contains(ctx, "Buyer"):
			s.assign("buyer", text, 50)
		case strings.Contains(ctx, "Passenger") || strings.Contains(ctx, "Traveller") || strings.Contains(ctx, "Traveler"):
			s.assign("passenger", text, 50)
		}
	}
}

func (s *xmlScan) scan(raw []byte) error {
	dec := xml.NewDecoder(bytes.NewReader(raw))
	dec.Strict = false
	var stack []string
	for {
		tok, err := dec.Token()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return fmt.Errorf("解析 XML 失败: %w", err)
		}
		switch t := tok.(type) {
		case xml.StartElement:
			local := t.Name.Local
			if s.root == "" {
				s.root = local
			}
			stack = append(stack, local)
		case xml.EndElement:
			if len(stack) > 0 {
				stack = stack[:len(stack)-1]
			}
		case xml.CharData:
			if len(stack) == 0 {
				continue
			}
			text := strings.TrimSpace(string(t))
			if text == "" {
				continue
			}
			local := stack[len(stack)-1]
			ctx := strings.Join(stack, "/")
			s.assignByLocal(local, ctx, text)
		}
	}
	return nil
}

func (s *xmlScan) get(field string) string { return strings.TrimSpace(s.vals[field]) }

// ParseXMLRecord 解析独立 XML 或 PDF 内嵌 XML，自动判定 12306 / 数电票。
func ParseXMLRecord(raw []byte, ext string) (Record, error) {
	sc := newXMLScan()
	if err := sc.scan(raw); err != nil {
		return Record{}, err
	}
	if sc.root == "" {
		return Record{}, ErrUnknownXML
	}

	dep, dst := sc.get("departure"), sc.get("destination")
	travel, issue := sc.get("travel_date"), sc.get("issue_date")
	seller, amount := sc.get("seller"), normalizeAmount(sc.get("amount"))
	buyer, passenger := sc.get("buyer"), sc.get("passenger")
	invoiceNo := sc.get("invoice_no")

	// 12306 铁路电子发票
	if dep != "" && dst != "" && (travel != "" || issue != "") {
		return Record{
			Kind:        KindTrain12306,
			TravelDate:  travel,
			IssueDate:   issue,
			Departure:   dep,
			Destination: dst,
			InvoiceNo:   invoiceNo,
			Amount:      amount,
			Buyer:       buyer,
			Passenger:   passenger,
			Ext:         ext,
		}, nil
	}

	// 数电票：根元素 EInvoice，或 xbrl 且具备开票要素
	rootLower := strings.ToLower(sc.root)
	if rootLower == "einvoice" || (rootLower == "xbrl" && (seller != "" || amount != "")) {
		if issue == "" {
			return Record{}, fmt.Errorf("数电票缺少开票日期（根标签 %s，销方 %q，金额 %q）", sc.root, seller, amount)
		}
		if seller == "" && amount == "" {
			return Record{}, fmt.Errorf("数电票缺少销方名称与价税合计（根标签 %s）", sc.root)
		}
		return Record{
			Kind:         KindEInvoice,
			Date:         issue,
			IssueDate:    issue,
			Counterparty: seller,
			Amount:       amount,
			InvoiceNo:    invoiceNo,
			Buyer:        buyer,
			Ext:          ext,
		}, nil
	}

	if rootLower == "einvoice" || rootLower == "xbrl" || rootLower == "xbrli:xbrl" {
		return Record{}, fmt.Errorf("%w：根标签 %s，但缺少必要字段（日期=%q 销方=%q 金额=%q）", ErrUnknownXML, sc.root, issue, seller, amount)
	}
	return Record{}, fmt.Errorf("%w（根标签 %s）", ErrUnknownXML, sc.root)
}

// NormalizeAmount 清洗货币符号并格式化为两位小数；无法解析时返回空串。
func NormalizeAmount(s string) string {
	return normalizeAmount(s)
}

func normalizeAmount(s string) string {
	s = strings.TrimSpace(s)
	if s == "" {
		return ""
	}
	rep := strings.NewReplacer("¥", "", "￥", "", "元", "", ",", "", "，", "", " ", "", "+", "", "\u00a0", "",
		"CNY", "", "cny", "", "RMB", "", "rmb", "")
	s = rep.Replace(s)
	f, err := strconv.ParseFloat(s, 64)
	if err != nil || math.IsNaN(f) || math.IsInf(f, 0) {
		return ""
	}
	return strconv.FormatFloat(f, 'f', 2, 64)
}
