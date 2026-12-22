//go:build windows

package gui

import (
	"errors"
	"strings"

	"TrainTicketsTool/internal/invoice"
	"TrainTicketsTool/internal/processor"
)

// presetOption 是主窗「命名格式」下拉项。key 与 settings.json 的 namingPreset 一致。
type presetOption struct{ key, label string }

var presetOptions = []presetOption{
	{key: string(processor.NamingClassic), label: "经典命名"},
	{key: string(processor.NamingReimburser), label: "带报销人"},
	{key: string(processor.NamingCustom), label: "自定义字段"},
}

func presetIndex(preset string) int {
	for i, p := range presetOptions {
		if p.key == preset {
			return i
		}
	}
	return 0
}

func presetFromIndex(idx int) string {
	if idx < 0 || idx >= len(presetOptions) {
		return string(processor.NamingClassic)
	}
	return presetOptions[idx].key
}

func presetLabel(preset string) string {
	return presetOptions[presetIndex(preset)].label
}

func trainSample() invoice.Record {
	return invoice.Record{
		Kind:        invoice.KindTrain12306,
		TravelDate:  "2026-04-15",
		IssueDate:   "2026-04-16",
		Departure:   "北京南",
		Destination: "上海虹桥",
		Passenger:   "张三",
		Buyer:       "某某科技有限公司",
		Amount:      "553.00",
		InvoiceNo:   "26112000000012345678",
	}
}

func einvoiceSample() invoice.Record {
	return invoice.Record{
		Kind:         invoice.KindEInvoice,
		Date:         "2026-02-20",
		IssueDate:    "2026-02-20",
		Counterparty: "北京三快科技有限公司",
		Amount:       "128.50",
		Buyer:        "某某科技有限公司",
		InvoiceNo:    "26112000000087654321",
	}
}

func didiSample() invoice.Record {
	return invoice.Record{
		Kind:         invoice.KindDidiTrip,
		Date:         "2026-02-20",
		Counterparty: "滴滴出行",
		Amount:       "86.40",
	}
}

// buildMainPreview 返回主窗预览条文案；warn=true 时用警告色（未勾选字段/无法生成）。
func buildMainPreview(naming processor.NamingConfig, dateField invoice.DateField) (string, bool) {
	if naming.Preset == processor.NamingCustom && len(checkedFieldOrder(naming.FieldOrder, fieldCheckedMap(naming.FieldOrder))) == 0 {
		return "请至少勾选一个命名字段", true
	}
	name, _, err := naming.BuildName(trainSample(), ".pdf", dateField)
	if errors.Is(err, processor.ErrNoNamingFields) {
		return "未提取到可用字段，将保留原文件名", true
	}
	if err != nil {
		return "示例不可用：" + err.Error(), true
	}
	return name, false
}

type previewLine struct {
	label string
	text  string
	warn  bool
}

// buildThreePreviews 返回弹窗底部三类票据预览（顺序固定：火车票 / 数电票 / 滴滴）。
func buildThreePreviews(naming processor.NamingConfig, dateField invoice.DateField) [3]previewLine {
	out := [3]previewLine{
		{label: "火车票"},
		{label: "数电票"},
		{label: "滴滴"},
	}
	if naming.Preset == processor.NamingCustom && len(checkedFieldOrder(naming.FieldOrder, fieldCheckedMap(naming.FieldOrder))) == 0 {
		for i := range out {
			out[i].text = "请至少勾选一个命名字段"
			out[i].warn = true
		}
		return out
	}
	records := []invoice.Record{trainSample(), einvoiceSample(), didiSample()}
	for i, rec := range records {
		name, _, err := naming.BuildName(rec, ".pdf", dateField)
		switch {
		case errors.Is(err, processor.ErrNoNamingFields):
			out[i].text = "未提取到可用字段，将保留原文件名"
			out[i].warn = true
		case err != nil:
			out[i].text = "示例不可用：" + err.Error()
			out[i].warn = true
		default:
			out[i].text = name
		}
	}
	return out
}

func fieldExample(key string) string {
	switch key {
	case "reimburser":
		return "张三"
	case "date":
		return "2026-04-15"
	case "kind":
		return "火车票"
	case "dep":
		return "北京南"
	case "dst":
		return "上海虹桥"
	case "seller":
		return "北京三快"
	case "amount":
		return "553.00元"
	case "buyer":
		return "某某科技"
	case "invoiceNo":
		return "2611…5678"
	default:
		return ""
	}
}

func fieldCheckboxLabel(key string) string {
	label := processor.FieldLabel(key)
	ex := fieldExample(key)
	if ex == "" {
		return label
	}
	return label + " · " + ex
}

// buildDialogOrder 把当前勾选顺序放在前面，其余字段按默认顺序补在后面，保证列表始终是 9 项。
func buildDialogOrder(current []string) []string {
	seen := make(map[string]bool, len(current))
	out := make([]string, 0, len(processor.NamingFields))
	for _, raw := range current {
		key := strings.TrimSpace(raw)
		if key == "" || seen[key] || !processor.IsValidField(key) {
			continue
		}
		seen[key] = true
		out = append(out, key)
	}
	for _, key := range processor.DefaultFieldOrder() {
		if !seen[key] {
			out = append(out, key)
		}
	}
	return out
}

func fieldCheckedMap(keys []string) map[string]bool {
	m := make(map[string]bool, len(keys))
	for _, k := range keys {
		m[k] = true
	}
	return m
}

func allFieldsChecked() map[string]bool {
	m := make(map[string]bool, len(processor.NamingFields))
	for _, f := range processor.NamingFields {
		m[f.Key] = true
	}
	return m
}

// checkedFieldOrder 按列表顺序挑出勾选项；空表示一个都没勾。
func checkedFieldOrder(order []string, checked map[string]bool) []string {
	out := make([]string, 0, len(order))
	for _, key := range order {
		if checked[key] {
			out = append(out, key)
		}
	}
	return out
}

// moveFieldOrder 把索引 idx 的字段上移/下移 delta 位，返回新顺序与新索引。
func moveFieldOrder(order []string, idx, delta int) ([]string, int) {
	if idx < 0 || idx >= len(order) || delta == 0 {
		return order, idx
	}
	to := idx + delta
	if to < 0 || to >= len(order) {
		return order, idx
	}
	out := append([]string(nil), order...)
	out[idx], out[to] = out[to], out[idx]
	return out, to
}

// namingConfigFromParts 汇总主窗/弹窗的命名输入；字段顺序仅 custom 档位使用。
func namingConfigFromParts(preset, prefix, reimburser string, order []string) processor.NamingConfig {
	p := processor.NamingPreset(strings.TrimSpace(preset))
	switch p {
	case processor.NamingClassic, processor.NamingReimburser, processor.NamingCustom:
	default:
		p = processor.NamingClassic
	}
	return processor.NamingConfig{
		Preset:     p,
		Prefix:     prefix,
		Reimburser: reimburser,
		FieldOrder: processor.NormalizeFieldOrder(order),
	}
}
