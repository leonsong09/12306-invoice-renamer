package invoice

import "errors"

// Kind 是票据类型。
type Kind string

const (
	KindTrain12306 Kind = "train"    // 12306 铁路电子发票
	KindEInvoice   Kind = "einvoice" // 数电票（全面数字化电子发票）
	KindDidiTrip   Kind = "didi"     // 滴滴行程单
)

// Label 返回中文类型名（用于分类子目录与日志）。
func (k Kind) Label() string {
	switch k {
	case KindTrain12306:
		return "火车票"
	case KindEInvoice:
		return "数电票"
	case KindDidiTrip:
		return "滴滴行程单"
	default:
		return string(k)
	}
}

// Record 是三类票据统一后的抽取结果。日期保持原始字符串，由 processor 负责归一化。
type Record struct {
	Kind         Kind
	Date         string // 数电票=开票日期；滴滴=行程日期/申请日期
	TravelDate   string // 12306 乘车日期
	IssueDate    string // 12306/数电票开票日期
	Counterparty string // 数电票=销方名称；滴滴="滴滴出行"
	Amount       string // 规范化金额（两位小数，无单位）
	InvoiceNo    string // 发票号码（用于去重与 JSON 输出，不进默认文件名）
	Departure    string // 12306 出发站
	Destination  string // 12306 到达站
	Buyer        string // 购买方名称（数电票 Buyer / 12306 购买方）；注意不是报销人
	Passenger    string // 乘车人 / 旅客姓名（12306）；可作为报销人为空时的回退
	Extra        string // 扩展信息（如滴滴 "3笔"）
	Ext          string // 原始小写扩展名：".pdf" / ".xml"
}

var (
	ErrUnknownXML          = errors.New("无法识别的 XML 票据格式")
	ErrUnsupportedDocument = errors.New("不支持的 PDF 票据类型")
	ErrUnsupportedExt      = errors.New("不支持的文件类型（仅支持 .pdf/.xml）")
)
