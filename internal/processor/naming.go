package processor

import (
	"errors"
	"fmt"
	"path/filepath"
	"strings"

	"TrainTicketsTool/internal/invoice"
)

// NamingPreset 是命名档位。空值等价 classic，保证旧配置/零值行为不变。
type NamingPreset string

const (
	NamingClassic    NamingPreset = "classic"    // 经典命名（v0.1.x 行为）
	NamingReimburser NamingPreset = "reimburser" // 前缀 + 报销人 + 经典命名
	NamingCustom     NamingPreset = "custom"     // 前缀 + 自定义字段顺序
)

// ErrNoNamingFields 表示自定义命名里所有字段都为空，调用方应回退原文件名。
var ErrNoNamingFields = errors.New("未提取到可用字段")

// NamingConfig 是命名规则。零值 = 经典命名。
type NamingConfig struct {
	Preset     NamingPreset
	Prefix     string   // 可选前缀（如「2026差旅」）
	Reimburser string   // 报销人；12306 为空时回退乘车人
	FieldOrder []string // 自定义字段顺序（仅 custom 使用）
}

// FieldToken 描述一个可勾选/排序的命名字段。
type FieldToken struct {
	Key   string
	Label string
}

// NamingFields 是 GUI 勾选列表与 CLI -fields 的合法字段（顺序即默认顺序）。
var NamingFields = []FieldToken{
	{Key: "reimburser", Label: "报销人"},
	{Key: "date", Label: "日期"},
	{Key: "kind", Label: "票据类型"},
	{Key: "dep", Label: "出发站"},
	{Key: "dst", Label: "到达站"},
	{Key: "seller", Label: "销方/对方"},
	{Key: "amount", Label: "金额"},
	{Key: "buyer", Label: "购买方"},
	{Key: "invoiceNo", Label: "发票号"},
}

// DefaultFieldOrder 返回全部字段的默认顺序。
func DefaultFieldOrder() []string {
	out := make([]string, 0, len(NamingFields))
	for _, f := range NamingFields {
		out = append(out, f.Key)
	}
	return out
}

// FieldLabel 返回字段中文名；未知字段返回 key 本身。
func FieldLabel(key string) string {
	for _, f := range NamingFields {
		if f.Key == key {
			return f.Label
		}
	}
	return key
}

// IsValidField 判断 key 是否为合法命名字段。
func IsValidField(key string) bool {
	for _, f := range NamingFields {
		if f.Key == key {
			return true
		}
	}
	return false
}

// NormalizeFieldOrder 去空白、去重、过滤未知字段；为空时回退默认顺序。
func NormalizeFieldOrder(order []string) []string {
	seen := make(map[string]bool, len(order))
	out := make([]string, 0, len(order))
	for _, raw := range order {
		key := strings.TrimSpace(raw)
		if key == "" || seen[key] || !IsValidField(key) {
			continue
		}
		seen[key] = true
		out = append(out, key)
	}
	if len(out) == 0 {
		return DefaultFieldOrder()
	}
	return out
}

// Validate 校验命名配置（CLI/GUI 保存前调用）。
func (n NamingConfig) Validate() error {
	switch n.preset() {
	case NamingClassic, NamingReimburser, NamingCustom:
	default:
		return fmt.Errorf("未知命名档位: %q（可选 classic/reimburser/custom）", n.Preset)
	}
	for _, raw := range n.FieldOrder {
		key := strings.TrimSpace(raw)
		if key == "" {
			continue
		}
		if !IsValidField(key) {
			return fmt.Errorf("未知命名字段: %q（可选 %s）", key, strings.Join(DefaultFieldOrder(), ","))
		}
	}
	return nil
}

func (n NamingConfig) preset() NamingPreset {
	if n.Preset == "" {
		return NamingClassic
	}
	return n.Preset
}

// normalizeNamingConfig 归一化运行期命名配置：未知档位退回经典，字段顺序清洗并补默认。
func normalizeNamingConfig(n NamingConfig) NamingConfig {
	p := n.preset()
	switch p {
	case NamingClassic, NamingReimburser, NamingCustom:
	default:
		p = NamingClassic
	}
	return NamingConfig{
		Preset:     p,
		Prefix:     strings.TrimSpace(n.Prefix),
		Reimburser: strings.TrimSpace(n.Reimburser),
		FieldOrder: NormalizeFieldOrder(n.FieldOrder),
	}
}

// cleanPrefixPart 清理前缀：先做文件名清洗与 24 字截断，再去掉首尾连字符与空白。
// 这样 "2026差旅-" / "2026差旅/" / "---" 都不会产生 "--" 或纯连字符文件名。
func cleanPrefixPart(prefix string) string {
	p := TruncateRunes(SanitizeFileNamePart(prefix), 24)
	return strings.Trim(p, "- ")
}

// ReimburserValue 返回实际报销人：手动填写优先，12306 为空时回退乘车人。
func (n NamingConfig) ReimburserValue(rec invoice.Record) string {
	v := strings.TrimSpace(n.Reimburser)
	if v == "" && rec.Kind == invoice.KindTrain12306 {
		v = rec.Passenger
	}
	return TruncateRunes(SanitizeFileNamePart(v), 24)
}

// BuildName 按配置生成文件名（含扩展名）与用于汇总的日期。
// 经典/带报销人档位缺少必要字段时返回错误；自定义档位字段全空时返回 ErrNoNamingFields。
func (n NamingConfig) BuildName(rec invoice.Record, ext string, dateField invoice.DateField) (string, string, error) {
	ext = strings.ToLower(ext)
	switch n.preset() {
	case NamingClassic:
		return buildClassicName(rec, ext, dateField)
	case NamingReimburser:
		base, date, err := buildClassicName(rec, ext, dateField)
		if err != nil {
			return "", "", err
		}
		parts := make([]string, 0, 3)
		if p := cleanPrefixPart(n.Prefix); p != "" {
			parts = append(parts, p)
		}
		if p := n.ReimburserValue(rec); p != "" {
			parts = append(parts, p)
		}
		parts = append(parts, strings.TrimSuffix(base, ext))
		name := strings.Join(parts, "-") + ext
		if err := ValidateOutputFileName(name); err != nil {
			return "", "", err
		}
		return name, date, nil
	case NamingCustom:
		return n.buildCustomName(rec, ext, dateField)
	default:
		return "", "", fmt.Errorf("未知命名档位: %q", n.Preset)
	}
}

func (n NamingConfig) buildCustomName(rec invoice.Record, ext string, dateField invoice.DateField) (string, string, error) {
	date := recordDate(rec, dateField)
	parts := make([]string, 0, len(n.FieldOrder))
	for _, key := range NormalizeFieldOrder(n.FieldOrder) {
		if v := n.fieldValue(key, rec, date); v != "" {
			parts = append(parts, v)
		}
	}
	// 没有任何字段值时一律回退原文件名；前缀本身不能构成文件名（M3）。
	if len(parts) == 0 {
		return "", date, ErrNoNamingFields
	}
	// 前缀仅在已有字段值时拼入，并清理首尾连字符/空白（H2）。
	if p := cleanPrefixPart(n.Prefix); p != "" {
		parts = append([]string{p}, parts...)
	}
	name := strings.Join(parts, "-") + ext
	if err := ValidateOutputFileName(name); err != nil {
		return "", "", err
	}
	return name, date, nil
}

func (n NamingConfig) fieldValue(key string, rec invoice.Record, date string) string {
	var v string
	switch key {
	case "reimburser":
		v = n.ReimburserValue(rec)
	case "date":
		v = date
	case "kind":
		v = rec.Kind.Label()
	case "dep":
		v = rec.Departure
	case "dst":
		v = rec.Destination
	case "seller":
		v = rec.Counterparty
	case "amount":
		if rec.Amount != "" {
			v = rec.Amount + "元"
		}
	case "buyer":
		v = rec.Buyer
		if v == "" && rec.Kind == invoice.KindTrain12306 {
			v = rec.Passenger
		}
	case "invoiceNo":
		v = rec.InvoiceNo
	}
	return TruncateRunes(SanitizeFileNamePart(v), 24)
}

// buildClassicName 保持 v0.1.x 的命名与错误文案不变。
func buildClassicName(rec invoice.Record, ext string, dateField invoice.DateField) (string, string, error) {
	switch rec.Kind {
	case invoice.KindTrain12306:
		// 保持 v0.1.x 命名：yyyy-mm-dd-出发站-到达站.ext
		dateStr := rec.TravelDate
		label := "乘车日期(TravelDate)"
		if dateField == invoice.DateFieldIssue {
			dateStr = rec.IssueDate
			label = "开票日期(DateOfIssue)"
		}
		if strings.TrimSpace(dateStr) == "" {
			return "", "", fmt.Errorf("缺少%s", label)
		}
		date, err := NormalizeDate(dateStr)
		if err != nil {
			return "", "", err
		}
		dep := TruncateRunes(SanitizeFileNamePart(rec.Departure), 24)
		dst := TruncateRunes(SanitizeFileNamePart(rec.Destination), 24)
		if dep == "" || dst == "" {
			return "", "", errors.New("站点为空")
		}
		name := fmt.Sprintf("%s-%s-%s%s", date, dep, dst, ext)
		if err := ValidateOutputFileName(name); err != nil {
			return "", "", err
		}
		return name, date, nil
	case invoice.KindEInvoice:
		date, err := NormalizeDate(rec.Date)
		if err != nil {
			return "", "", fmt.Errorf("数电票开票日期无效: %w", err)
		}
		seller := TruncateRunes(SanitizeFileNamePart(rec.Counterparty), 24)
		if seller == "" {
			seller = "未知销方"
		}
		amount := rec.Amount
		if amount == "" {
			amount = "未知金额"
		}
		name := fmt.Sprintf("%s-%s-%s-%s元%s", date, rec.Kind.Label(), seller, amount, ext)
		if err := ValidateOutputFileName(name); err != nil {
			return "", "", err
		}
		return name, date, nil
	case invoice.KindDidiTrip:
		date, err := NormalizeDate(rec.Date)
		if err != nil {
			return "", "", fmt.Errorf("滴滴行程单日期无效: %w", err)
		}
		amount := rec.Amount
		if amount == "" {
			return "", "", errors.New("滴滴行程单缺少合计金额")
		}
		name := fmt.Sprintf("%s-%s-%s元%s", date, rec.Kind.Label(), amount, ext)
		if err := ValidateOutputFileName(name); err != nil {
			return "", "", err
		}
		return name, date, nil
	default:
		return "", "", fmt.Errorf("未知票据类型: %q", rec.Kind)
	}
}

// recordDate 返回用于汇总/命名的归一化日期；无法归一化时返回空串。
func recordDate(rec invoice.Record, dateField invoice.DateField) string {
	var raw string
	switch rec.Kind {
	case invoice.KindTrain12306:
		raw = rec.TravelDate
		if dateField == invoice.DateFieldIssue {
			raw = rec.IssueDate
		}
	case invoice.KindEInvoice, invoice.KindDidiTrip:
		raw = rec.Date
	}
	if strings.TrimSpace(raw) == "" {
		return ""
	}
	date, err := NormalizeDate(raw)
	if err != nil {
		return ""
	}
	return date
}

// FallbackFileName 在自定义命名无可用字段时保留原文件名（去掉 ZIP 前缀）。
func FallbackFileName(source, ext string) string {
	base := source
	// 仅当 source 是 "<zip 路径>!<成员路径>" 形式时才按最后一个 '!' 截取，
	// 避免普通文件名自带 '!' 时被误截断。
	if i := strings.LastIndex(base, "!"); i >= 0 {
		head := base[:i]
		if strings.HasSuffix(strings.ToLower(head), extZIP) {
			base = base[i+1:]
		}
	}
	base = filepath.Base(base)
	stem := strings.TrimSuffix(base, filepath.Ext(base))
	stem = TruncateRunes(SanitizeFileNamePart(stem), 80)
	if stem == "" {
		stem = "未命名"
	}
	return stem + strings.ToLower(ext)
}
