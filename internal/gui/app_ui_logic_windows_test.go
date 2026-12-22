//go:build windows

package gui

import (
	"TrainTicketsTool/internal/version"
	"bytes"
	"image"
	"image/color"
	"image/png"
	"testing"
)

func TestIsAutoLikeOutput(t *testing.T) {
	cases := []struct {
		name string
		cur  string
		last string
		want bool
	}{
		{"空值", "", "", true},
		{"上次自动值", `D:\in\已整理_报销票据`, `D:\in\已整理_报销票据`, true},
		{"自动目录名", `D:\in\已整理_报销票据`, "", true},
		{"旧默认 output", `D:\app\output`, "", true},
		{"大小写差异", `d:\APP\OUTPUT`, "", true},
		{"用户自选目录", `D:\报销\2026最终版`, "", false},
		{"用户自选但等于 last", `D:\报销\2026最终版`, `D:\报销\2026最终版`, true},
	}
	for _, c := range cases {
		if got := isAutoLikeOutput(c.cur, c.last); got != c.want {
			t.Errorf("%s: isAutoLikeOutput(%q, %q) = %v, want %v", c.name, c.cur, c.last, got, c.want)
		}
	}
}

func TestSuggestOutputDir(t *testing.T) {
	cases := []struct {
		name        string
		input       string
		current     string
		lastAuto    string
		userPicked  bool
		wantDir     string
		wantApplied bool
	}{
		{"空输出自动填", `D:\票据\2026-03`, "", "", false, `D:\票据\2026-03\已整理_报销票据`, true},
		{"旧默认 output 自动填", `D:\票据\2026-03`, `D:\票据\output`, "", false, `D:\票据\2026-03\已整理_报销票据`, true},
		{"上次自动值跟随更新", `E:\新票据`, `D:\旧票据\已整理_报销票据`, `D:\旧票据\已整理_报销票据`, false, `E:\新票据\已整理_报销票据`, true},
		{"用户手选输出不覆盖", `D:\票据\2026-03`, `D:\报销\最终版`, "", true, "", false},
		{"非自动值不覆盖", `D:\票据\2026-03`, `D:\报销\最终版`, "", false, "", false},
		{"输入为空不动", "", "", "", false, "", false},
	}
	for _, c := range cases {
		got, ok := suggestOutputDir(c.input, c.current, c.lastAuto, c.userPicked)
		if got != c.wantDir || ok != c.wantApplied {
			t.Errorf("%s: suggestOutputDir() = (%q, %v), want (%q, %v)", c.name, got, ok, c.wantDir, c.wantApplied)
		}
	}
}

func TestWindowTitle(t *testing.T) {
	old := version.Version
	defer func() { version.Version = old }()

	version.Version = "dev"
	if got, want := windowTitle(), "报销票据整理器 v0.2.x"; got != want {
		t.Errorf("dev title = %q, want %q", got, want)
	}
	version.Version = "v0.2.2"
	if got, want := windowTitle(), "报销票据整理器 v0.2.2"; got != want {
		t.Errorf("release title = %q, want %q", got, want)
	}
	if outputDirName := autoOutputDirName; outputDirName != "已整理_报销票据" {
		t.Errorf("auto output dir name changed: %q", outputDirName)
	}
}

func TestPNGToHBITMAP(t *testing.T) {
	img := image.NewRGBA(image.Rect(0, 0, 24, 24))
	for y := 0; y < 24; y++ {
		for x := 0; x < 24; x++ {
			c := color.RGBA{255, 255, 255, 255}
			if (x/4+y/4)%2 == 0 {
				c = color.RGBA{0, 0, 0, 255}
			}
			img.SetRGBA(x, y, c)
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatalf("encode: %v", err)
	}
	hbm, err := pngToHBITMAP(buf.Bytes(), 170)
	if err != nil || hbm == 0 {
		t.Fatalf("pngToHBITMAP() = %v, %v; want valid handle", hbm, err)
	}
	deleteGdiObject(hbm)
	if _, err := pngToHBITMAP([]byte("not a png"), 170); err == nil {
		t.Error("pngToHBITMAP(invalid) error = nil, want error")
	}
}
