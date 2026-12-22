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
	const def = `D:\app\output`
	cases := []struct {
		name string
		cur  string
		last string
		want bool
	}{
		{"空值", "", "", true},
		{"上次自动值", `D:\in\已整理_报销票据`, `D:\in\已整理_报销票据`, true},
		{"自动目录名", `D:\in\已整理_报销票据`, "", true},
		{"自动目录名带尾斜杠", `D:\in\已整理_报销票据\`, "", true},
		{"旧默认 output 精确匹配", `D:\app\output`, "", true},
		{"旧默认大小写差异", `d:\APP\OUTPUT`, "", true},
		{"非 exe 目录的 output 不算默认", `E:\财务归档\output`, "", false},
		{"末尾斜杠的旧默认", `D:\app\output\`, "", true},
		{"用户自选目录", `D:\报销\2026最终版`, "", false},
		{"用户自选但等于 last", `D:\报销\2026最终版`, `D:\报销\2026最终版`, true},
	}
	for _, c := range cases {
		if got := isAutoLikeOutput(c.cur, c.last, def); got != c.want {
			t.Errorf("%s: isAutoLikeOutput(%q, %q, %q) = %v, want %v", c.name, c.cur, c.last, def, got, c.want)
		}
	}
}

func TestSuggestOutputDir(t *testing.T) {
	const def = `D:\app\output`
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
		{"旧默认 output 自动填", `D:\票据\2026-03`, def, "", false, `D:\票据\2026-03\已整理_报销票据`, true},
		{"上次自动值跟随更新", `E:\新票据`, `D:\旧票据\已整理_报销票据`, `D:\旧票据\已整理_报销票据`, false, `E:\新票据\已整理_报销票据`, true},
		{"用户手选输出不覆盖", `D:\票据\2026-03`, `D:\报销\最终版`, "", true, "", false},
		{"非自动值不覆盖", `D:\票据\2026-03`, `D:\报销\最终版`, "", false, "", false},
		{"非 exe 的 output 目录不覆盖", `D:\票据\2026-03`, `E:\财务归档\output`, "", false, "", false},
		{"输入为空不动", "", "", "", false, "", false},
	}
	for _, c := range cases {
		got, ok := suggestOutputDir(c.input, c.current, c.lastAuto, def, c.userPicked)
		if got != c.wantDir || ok != c.wantApplied {
			t.Errorf("%s: suggestOutputDir() = (%q, %v), want (%q, %v)", c.name, got, ok, c.wantDir, c.wantApplied)
		}
	}
}

func TestWindowTitle(t *testing.T) {
	old := version.Version
	defer func() { version.Version = old }()

	version.Version = "dev"
	if got, want := windowTitle(), "报销票据整理器 "+devDisplayVersion; got != want {
		t.Errorf("dev title = %q, want %q", got, want)
	}
	if got, want := versionLabel(), devDisplayVersion; got != want {
		t.Errorf("dev label = %q, want %q", got, want)
	}
	version.Version = "v0.2.2"
	if got, want := windowTitle(), "报销票据整理器 v0.2.2"; got != want {
		t.Errorf("release title = %q, want %q", got, want)
	}
	if autoOutputDirName != "已整理_报销票据" {
		t.Errorf("auto output dir name changed: %q", autoOutputDirName)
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
	for _, sz := range []int32{0, -10} {
		if _, err := pngToHBITMAP(buf.Bytes(), sz); err == nil {
			t.Errorf("pngToHBITMAP(size=%d) error = nil, want error", sz)
		}
	}
}

func bgraAt(buf []byte, size, x, y int) (b, g, r, a byte) {
	off := (y*size + x) * 4
	return buf[off], buf[off+1], buf[off+2], buf[off+3]
}

func TestRenderContainBGRA(t *testing.T) {
	// 非正方形 40×20 纯红图 → 100×100 画布：内容区应为 100×50 居中（上下各留白 25px），不拉伸。
	wide := image.NewNRGBA(image.Rect(0, 0, 40, 20))
	for y := 0; y < 20; y++ {
		for x := 0; x < 40; x++ {
			wide.SetNRGBA(x, y, color.NRGBA{255, 0, 0, 255})
		}
	}
	out := renderContainBGRA(wide, 100)
	if len(out) != 100*100*4 {
		t.Fatalf("canvas len = %d, want %d", len(out), 100*100*4)
	}
	if b, g, r, a := bgraAt(out, 100, 50, 10); b != 255 || g != 255 || r != 255 || a != 255 {
		t.Errorf("top letterbox pixel = BGRA(%d,%d,%d,%d), want white", b, g, r, a)
	}
	if b, g, r, a := bgraAt(out, 100, 10, 50); b > 8 || g > 8 || r < 247 || a != 255 {
		t.Errorf("content pixel = BGRA(%d,%d,%d,%d), want red", b, g, r, a)
	}
	if b, g, r, _ := bgraAt(out, 100, 50, 99); b != 255 || g != 255 || r != 255 {
		t.Errorf("bottom letterbox pixel = BGRA(%d,%d,%d), want white", b, g, r)
	}

	// 半透明与全透明像素应合成到白底，不出现黑块。
	alpha := image.NewNRGBA(image.Rect(0, 0, 2, 2))
	alpha.SetNRGBA(0, 0, color.NRGBA{0, 0, 0, 0})   // 全透明
	alpha.SetNRGBA(1, 0, color.NRGBA{0, 0, 0, 128}) // 半透明黑
	alpha.SetNRGBA(0, 1, color.NRGBA{0, 0, 255, 255})
	alpha.SetNRGBA(1, 1, color.NRGBA{255, 255, 255, 255})
	out2 := renderContainBGRA(alpha, 2)
	if b, g, r, a := bgraAt(out2, 2, 0, 0); b != 255 || g != 255 || r != 255 || a != 255 {
		t.Errorf("transparent pixel = BGRA(%d,%d,%d,%d), want white", b, g, r, a)
	}
	if b, _, _, _ := bgraAt(out2, 2, 1, 0); b < 120 || b > 136 {
		t.Errorf("half-transparent black = %d, want ~128 (white-blended)", b)
	}
}
