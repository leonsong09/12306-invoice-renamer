package processor

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"TrainTicketsTool/internal/invoice"
)

func trainRecord() invoice.Record {
	return invoice.Record{
		Kind:        invoice.KindTrain12306,
		TravelDate:  "2026-04-15",
		IssueDate:   "2026-04-16",
		Departure:   "北京南",
		Destination: "上海虹桥",
		Passenger:   "张三",
		Buyer:       "某某科技有限公司",
		Amount:      "553.00",
		Ext:         ".pdf",
	}
}

func TestBuildNameClassicUnchanged(t *testing.T) {
	name, date, err := NamingConfig{}.BuildName(trainRecord(), ".pdf", invoice.DateFieldTravel)
	if err != nil {
		t.Fatalf("err: %v", err)
	}
	if name != "2026-04-15-北京南-上海虹桥.pdf" || date != "2026-04-15" {
		t.Fatalf("name=%q date=%q", name, date)
	}
}

func TestBuildNameReimburserFallsBackToPassenger(t *testing.T) {
	cfg := NamingConfig{Preset: NamingReimburser, Prefix: "2026差旅"}
	name, _, err := cfg.BuildName(trainRecord(), ".pdf", invoice.DateFieldTravel)
	if err != nil {
		t.Fatalf("err: %v", err)
	}
	want := "2026差旅-张三-2026-04-15-北京南-上海虹桥.pdf"
	if name != want {
		t.Fatalf("name=%q want %q", name, want)
	}
}

func TestBuildNameReimburserManualWins(t *testing.T) {
	cfg := NamingConfig{Preset: NamingReimburser, Reimburser: "李四"}
	name, _, err := cfg.BuildName(trainRecord(), ".pdf", invoice.DateFieldTravel)
	if err != nil {
		t.Fatalf("err: %v", err)
	}
	if !strings.HasPrefix(name, "李四-2026-04-15-") {
		t.Fatalf("name=%q", name)
	}
}

func TestBuildNameCustomOrderAndEmptySkip(t *testing.T) {
	cfg := NamingConfig{
		Preset:     NamingCustom,
		FieldOrder: []string{"reimburser", "date", "dep", "dst", "amount"},
	}
	name, date, err := cfg.BuildName(trainRecord(), ".pdf", invoice.DateFieldTravel)
	if err != nil {
		t.Fatalf("err: %v", err)
	}
	want := "张三-2026-04-15-北京南-上海虹桥-553.00元.pdf"
	if name != want || date != "2026-04-15" {
		t.Fatalf("name=%q date=%q want %q", name, date, want)
	}

	rec := trainRecord()
	rec.Amount = ""
	name, _, err = cfg.BuildName(rec, ".pdf", invoice.DateFieldTravel)
	if err != nil {
		t.Fatalf("err: %v", err)
	}
	if strings.Contains(name, "元") || strings.HasSuffix(name, "-.pdf") {
		t.Fatalf("empty amount not skipped: %q", name)
	}
}

func TestBuildNameCustomSanitizesAndTruncates(t *testing.T) {
	rec := trainRecord()
	rec.Departure = "北京/南"
	rec.Counterparty = strings.Repeat("长", 40)
	cfg := NamingConfig{Preset: NamingCustom, FieldOrder: []string{"dep", "seller"}}
	name, _, err := cfg.BuildName(rec, ".pdf", invoice.DateFieldTravel)
	if err != nil {
		t.Fatalf("err: %v", err)
	}
	if !strings.HasPrefix(name, "北京-南-") {
		t.Fatalf("illegal char not sanitized: %q", name)
	}
	stem := strings.TrimSuffix(name, ".pdf")
	seller := strings.TrimPrefix(stem, "北京-南-")
	if len([]rune(seller)) != 24 {
		t.Fatalf("seller not truncated to 24 runes: %q", name)
	}
}

func TestBuildNameCustomAllEmpty(t *testing.T) {
	rec := trainRecord()
	rec.Departure = ""
	cfg := NamingConfig{Preset: NamingCustom, FieldOrder: []string{"dep"}}
	_, _, err := cfg.BuildName(rec, ".pdf", invoice.DateFieldTravel)
	if !errors.Is(err, ErrNoNamingFields) {
		t.Fatalf("err=%v want ErrNoNamingFields", err)
	}
}

func TestBuildNameCustomPrefixOnlyFallsBack(t *testing.T) {
	rec := trainRecord()
	rec.Departure = ""
	cfg := NamingConfig{Preset: NamingCustom, Prefix: "2026差旅", FieldOrder: []string{"dep"}}
	name, _, err := cfg.BuildName(rec, ".pdf", invoice.DateFieldTravel)
	if !errors.Is(err, ErrNoNamingFields) {
		t.Fatalf("prefix-only should fall back, got name=%q err=%v", name, err)
	}
}

func TestBuildNamePrefixTrimmed(t *testing.T) {
	rec := trainRecord()
	cfg := NamingConfig{Preset: NamingReimburser, Prefix: "2026差旅---"}
	name, _, err := cfg.BuildName(rec, ".pdf", invoice.DateFieldTravel)
	if err != nil {
		t.Fatalf("err: %v", err)
	}
	if name != "2026差旅-张三-2026-04-15-北京南-上海虹桥.pdf" {
		t.Fatalf("prefix not trimmed: %q", name)
	}
	cfg.Prefix = "---"
	name, _, err = cfg.BuildName(rec, ".pdf", invoice.DateFieldTravel)
	if err != nil {
		t.Fatalf("err: %v", err)
	}
	if name != "张三-2026-04-15-北京南-上海虹桥.pdf" {
		t.Fatalf("pure-dash prefix should disappear: %q", name)
	}
}

func TestNamingConfigValidate(t *testing.T) {
	if err := (NamingConfig{}).Validate(); err != nil {
		t.Fatalf("zero config should be valid: %v", err)
	}
	if err := (NamingConfig{Preset: "bogus"}).Validate(); err == nil {
		t.Fatal("unknown preset should fail")
	}
	if err := (NamingConfig{Preset: NamingCustom, FieldOrder: []string{"bogus"}}).Validate(); err == nil {
		t.Fatal("unknown field should fail")
	}
}

func TestNormalizeFieldOrder(t *testing.T) {
	got := NormalizeFieldOrder([]string{" date ", "date", "bogus", "", "dep"})
	if strings.Join(got, ",") != "date,dep" {
		t.Fatalf("got %v", got)
	}
	if len(NormalizeFieldOrder(nil)) != len(NamingFields) {
		t.Fatalf("empty order should fall back to default")
	}
}

func TestFallbackFileName(t *testing.T) {
	cases := []struct{ in, ext, want string }{
		{"a.zip!dir/b.pdf", ".pdf", "b.pdf"},
		{`C:\in\x.xml`, ".xml", "x.xml"},
		{"a.zip!", ".pdf", "未命名.pdf"},
		// 普通文件名自带 '!' 时不得截断前半段。
		{"发票!加急.pdf", ".pdf", "发票!加急.pdf"},
	}
	for _, c := range cases {
		if got := FallbackFileName(c.in, c.ext); got != c.want {
			t.Errorf("FallbackFileName(%q,%q)=%q want %q", c.in, c.ext, got, c.want)
		}
	}
}

func TestRun_CustomNamingAndFallback(t *testing.T) {
	in := t.TempDir()
	out := t.TempDir()
	writeFile(t, filepath.Join(in, "ticket.xml"), []byte(xbrlForProcessor))
	// 数电票缺少销方：自定义只选 dep/seller 时应回退原文件名。
	noSeller := `<EInvoice><EInvoiceData><BasicInformation><InvoiceNumber>9999</InvoiceNumber><IssueTime>2026-02-20</IssueTime><TotalTax-includedAmount>10.00</TotalTax-includedAmount></BasicInformation></EInvoiceData></EInvoice>`
	writeFile(t, filepath.Join(in, "无名.xml"), []byte(noSeller))

	cfg := Config{
		InputDir:  in,
		OutputDir: out,
		Naming:    NamingConfig{Preset: NamingCustom, FieldOrder: []string{"dep", "seller"}},
	}
	sum := mustRun(t, cfg)
	if sum.Succeeded != 2 || sum.Failed != 0 {
		t.Fatalf("summary=%+v", sum)
	}
	mustStat(t, filepath.Join(out, "郑州东.xml"))
	mustStat(t, filepath.Join(out, "无名.xml"))
	if _, err := os.Stat(filepath.Join(out, "2026-02-24-郑州东-三门峡南.xml")); err == nil {
		t.Fatal("unexpected classic name")
	}
}
