//go:build windows

package gui

import (
	"reflect"
	"strings"
	"testing"

	"TrainTicketsTool/internal/invoice"
	"TrainTicketsTool/internal/processor"
)

func TestPresetOptionsMapping(t *testing.T) {
	if presetIndex(`classic`) != 0 || presetIndex(`reimburser`) != 1 || presetIndex(`custom`) != 2 {
		t.Fatalf("presetIndex mapping changed: %d %d %d", presetIndex(`classic`), presetIndex(`reimburser`), presetIndex(`custom`))
	}
	for i, want := range []string{`classic`, `reimburser`, `custom`} {
		if got := presetFromIndex(i); got != want {
			t.Errorf("presetFromIndex(%d)=%q want %q", i, got, want)
		}
	}
	if presetFromIndex(-1) != `classic` || presetFromIndex(99) != `classic` {
		t.Errorf("out-of-range preset should fall back to classic")
	}
	if presetLabel(`classic`) != `经典命名` || presetLabel(`reimburser`) != `带报销人` || presetLabel(`custom`) != `自定义字段` {
		t.Errorf("preset labels changed")
	}
}

func TestBuildMainPreview(t *testing.T) {
	cases := []struct {
		name   string
		naming processor.NamingConfig
		want   string
		warn   bool
	}{
		{
			name:   "classic zero value",
			naming: processor.NamingConfig{},
			want:   "2026-04-15-北京南-上海虹桥.pdf",
		},
		{
			name:   "reimburser with prefix falls back to passenger",
			naming: processor.NamingConfig{Preset: processor.NamingReimburser, Prefix: "2026差旅", Reimburser: ""},
			want:   "2026差旅-张三-2026-04-15-北京南-上海虹桥.pdf",
		},
		{
			name:   "reimburser manual wins and prefix plus name",
			naming: processor.NamingConfig{Preset: processor.NamingReimburser, Prefix: "差旅", Reimburser: "李四"},
			want:   "差旅-李四-2026-04-15-北京南-上海虹桥.pdf",
		},
		{
			name:   "custom order and empty amount skipped",
			naming: processor.NamingConfig{Preset: processor.NamingCustom, FieldOrder: []string{"reimburser", "date", "dep", "dst", "amount", "seller"}},
			want:   "张三-2026-04-15-北京南-上海虹桥-553.00元.pdf",
		},
		{
			name:   "custom all fields empty warns",
			naming: processor.NamingConfig{Preset: processor.NamingCustom, FieldOrder: []string{}},
			warn:   true,
		},
	}
	for _, c := range cases {
		got, warn := buildMainPreview(c.naming, invoice.DateFieldTravel)
		if warn != c.warn {
			t.Errorf("%s: warn=%v want %v (text=%q)", c.name, warn, c.warn, got)
			continue
		}
		if c.want != "" && got != c.want {
			t.Errorf("%s: text=%q want %q", c.name, got, c.want)
		}
		if c.warn && !strings.Contains(got, "勾选") {
			t.Errorf("%s: warn text=%q should mention 勾选", c.name, got)
		}
	}
}

func TestBuildThreePreviews(t *testing.T) {
	lines := buildThreePreviews(processor.NamingConfig{Preset: processor.NamingClassic}, invoice.DateFieldTravel)
	if lines[0].label != "火车票" || lines[1].label != "数电票" || lines[2].label != "滴滴" {
		t.Fatalf("preview labels changed: %+v", lines)
	}
	if lines[0].text != "2026-04-15-北京南-上海虹桥.pdf" {
		t.Errorf("train preview = %q", lines[0].text)
	}
	if lines[1].text != "2026-02-20-数电票-北京三快科技有限公司-128.50元.pdf" {
		t.Errorf("einvoice preview = %q", lines[1].text)
	}
	if lines[2].text != "2026-02-20-滴滴行程单-86.40元.pdf" {
		t.Errorf("didi preview = %q", lines[2].text)
	}

	custom := buildThreePreviews(processor.NamingConfig{Preset: processor.NamingCustom, FieldOrder: []string{"date", "kind", "amount"}}, invoice.DateFieldTravel)
	if custom[0].text != "2026-04-15-火车票-553.00元.pdf" {
		t.Errorf("custom train preview = %q", custom[0].text)
	}

	empty := buildThreePreviews(processor.NamingConfig{Preset: processor.NamingCustom}, invoice.DateFieldTravel)
	for i := range empty {
		if !empty[i].warn || !strings.Contains(empty[i].text, "勾选") {
			t.Errorf("empty custom preview[%d]=%+v should warn", i, empty[i])
		}
	}
}

func TestDialogOrderAndMove(t *testing.T) {
	order := buildDialogOrder(nil)
	defaults := processor.DefaultFieldOrder()
	if !reflect.DeepEqual(order, defaults) {
		t.Fatalf("empty dialog order = %v, want defaults %v", order, defaults)
	}

	order = buildDialogOrder([]string{"dst", "dep", "dst", "unknown", "date"})
	wantPrefix := []string{"dst", "dep", "date"}
	if !reflect.DeepEqual(order[:3], wantPrefix) {
		t.Fatalf("dialog order prefix = %v, want %v", order[:3], wantPrefix)
	}
	if len(order) != len(processor.NamingFields) {
		t.Fatalf("dialog order len=%d, want %d", len(order), len(processor.NamingFields))
	}

	order, idx := moveFieldOrder(order, 0, 1)
	if idx != 1 || order[0] != "dep" || order[1] != "dst" {
		t.Fatalf("move down failed: idx=%d order=%v", idx, order[:3])
	}
	order, idx = moveFieldOrder(order, 0, -1)
	if idx != 0 || order[0] != "dep" {
		t.Fatalf("move up at top should be no-op: idx=%d order=%v", idx, order[:3])
	}
	order, idx = moveFieldOrder(order, 1, -1)
	if idx != 0 || order[0] != "dst" || order[1] != "dep" {
		t.Fatalf("move up failed: idx=%d order=%v", idx, order[:3])
	}

	checked := fieldCheckedMap([]string{"date", "dep"})
	got := checkedFieldOrder(order, checked)
	if !reflect.DeepEqual(got, []string{"dep", "date"}) {
		t.Fatalf("checked order = %v, want [dep date]", got)
	}
	if len(checkedFieldOrder(order, map[string]bool{})) != 0 {
		t.Fatalf("empty checked should produce empty order")
	}
	if len(allFieldsChecked()) != len(processor.NamingFields) {
		t.Fatalf("allFieldsChecked size wrong")
	}
}

func TestFieldCheckboxLabelAndNamingConfigParts(t *testing.T) {
	label := fieldCheckboxLabel("reimburser")
	if !strings.Contains(label, "报销人") || !strings.Contains(label, "张三") {
		t.Errorf("reimburser label = %q", label)
	}
	if fieldCheckboxLabel("invoiceNo") == "" {
		t.Errorf("invoiceNo label empty")
	}

	n := namingConfigFromParts("bogus", " p ", " 张三 ", []string{"dep", "date"})
	if n.Preset != processor.NamingClassic {
		t.Errorf("unknown preset should normalize to classic, got %q", n.Preset)
	}
	if n.Prefix != " p " || n.Reimburser != " 张三 " {
		t.Errorf("prefix/reimburser should be preserved for trimming at build time: %+v", n)
	}
	if len(n.FieldOrder) == 0 {
		t.Errorf("field order should be normalized")
	}
}
