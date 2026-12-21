package processor

import "TrainTicketsTool/internal/invoice"

type Config struct {
	InputDir    string
	OutputDir   string
	DateField   invoice.DateField
	GroupByKind bool // true: 输出到 火车票/数电票/滴滴行程单 子目录
}
