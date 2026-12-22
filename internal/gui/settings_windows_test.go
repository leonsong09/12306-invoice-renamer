//go:build windows

package gui

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"TrainTicketsTool/internal/processor"
)

func TestLoadSettingsLegacyCompatible(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "settings.json")
	legacy := map[string]any{
		"inputDir":    filepath.Join(dir, "in"),
		"outputDir":   filepath.Join(dir, "out"),
		"groupByKind": true,
	}
	b, _ := json.Marshal(legacy)
	if err := os.WriteFile(path, b, 0o644); err != nil {
		t.Fatal(err)
	}
	s, existed, err := loadSettings(path)
	if err != nil || !existed {
		t.Fatalf("legacy load: existed=%v err=%v", existed, err)
	}
	if s.NamingPreset != string(processor.NamingClassic) || s.Prefix != "" || s.Reimburser != "" || len(s.FieldOrder) != 0 {
		t.Fatalf("legacy naming defaults wrong: %+v", s)
	}
}

func TestLoadSettingsNamingFields(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "settings.json")
	raw := map[string]any{
		"inputDir":     filepath.Join(dir, "in"),
		"outputDir":    filepath.Join(dir, "out"),
		"groupByKind":  false,
		"dateField":    "issue",
		"namingPreset": "custom",
		"prefix":       " 2026差旅 ",
		"reimburser":   " 张三 ",
		"fieldOrder":   []string{"dep", "date", "dep", "unknown"},
	}
	b, _ := json.Marshal(raw)
	if err := os.WriteFile(path, b, 0o644); err != nil {
		t.Fatal(err)
	}
	s, existed, err := loadSettings(path)
	if err != nil || !existed {
		t.Fatalf("naming load: existed=%v err=%v", existed, err)
	}
	if s.NamingPreset != "custom" || s.Prefix != "2026差旅" || s.Reimburser != "张三" {
		t.Fatalf("naming fields wrong: %+v", s)
	}
	wantOrder := []string{"dep", "date"}
	if !reflect.DeepEqual(s.FieldOrder, wantOrder) {
		t.Fatalf("field order = %v, want %v", s.FieldOrder, wantOrder)
	}

	// 保存后可原样加载（原子写 + JSON round-trip）。
	out := filepath.Join(dir, "saved.json")
	if err := saveSettingsAtomic(out, s); err != nil {
		t.Fatalf("save: %v", err)
	}
	got, _, err := loadSettings(out)
	if err != nil {
		t.Fatalf("reload: %v", err)
	}
	if !reflect.DeepEqual(got, s) {
		t.Fatalf("round-trip mismatch:\n got=%+v\nwant=%+v", got, s)
	}
}

func TestNormalizeSettingsUnknownNamingPreset(t *testing.T) {
	bad := settingsV1{NamingPreset: "weird", InputDir: "a", OutputDir: "b"}
	n, err := normalizeSettings(bad)
	if err != nil {
		t.Fatalf("unknown namingPreset should normalize to classic, got err=%v", err)
	}
	if n.NamingPreset != string(processor.NamingClassic) {
		t.Fatalf("unknown namingPreset normalized to %q, want classic", n.NamingPreset)
	}
	ok := settingsV1{NamingPreset: "custom", InputDir: "a", OutputDir: "b"}
	n, err = normalizeSettings(ok)
	if err != nil {
		t.Fatalf("custom with empty order should get defaults: %v", err)
	}
	if len(n.FieldOrder) != len(processor.DefaultFieldOrder()) {
		t.Fatalf("custom empty order should default, got %v", n.FieldOrder)
	}
	empty := settingsV1{InputDir: "a", OutputDir: "b"}
	n, err = normalizeSettings(empty)
	if err != nil || n.NamingPreset != string(processor.NamingClassic) {
		t.Fatalf("empty preset normalize: %+v err=%v", n, err)
	}
}
