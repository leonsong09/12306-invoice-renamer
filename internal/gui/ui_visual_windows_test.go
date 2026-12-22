//go:build windows

package gui

import (
	"TrainTicketsTool/internal/processor"
	"errors"
	"math"
	"strings"
	"testing"
)

// 说明：本文件覆盖《前端优化与验收标准》里可纯函数验证的部分：
// 布局几何（8px 栅格 / DPI 缩放 / 主按钮尺寸 / 日志区高度）、色彩对比度、
// 6 态状态机文案与「发生了什么 + 怎么解决」的人话错误文案。

func TestScalePx(t *testing.T) {
	cases := []struct {
		v, dpi, want int32
	}{
		{16, 96, 16},
		{16, 120, 20},
		{16, 144, 24},
		{36, 120, 45},
		{36, 144, 54},
		{13, 120, 16},
		{1, 144, 2},
	}
	for _, c := range cases {
		if got := scalePx(c.v, c.dpi); got != c.want {
			t.Errorf("scalePx(%d, %d) = %d, want %d", c.v, c.dpi, got, c.want)
		}
	}
}

func rectInside(inner, outer rect) bool {
	return inner.left >= outer.left && inner.top >= outer.top &&
		inner.right <= outer.right && inner.bottom <= outer.bottom
}

func rectOverlap(a, b rect) bool {
	return a.left < b.right && b.left < a.right && a.top < b.bottom && b.top < a.bottom
}

func TestComputeMainLayoutDefault680x580(t *testing.T) {
	m := computeMainLayout(680, 580, 96)

	if m.card1.left != 16 || m.card1.right != 664 {
		t.Fatalf("card1 horizontal margins: %+v", m.card1)
	}
	if m.card2.top-m.card1.bottom != uiGap {
		t.Errorf("card gap = %d, want %d", m.card2.top-m.card1.bottom, uiGap)
	}
	if got := m.startBtn.height(); got != uiStartH {
		t.Errorf("primary button height = %d, want %d", got, uiStartH)
	}
	if m.startBtn.width() < 112 {
		t.Errorf("primary button width = %d, want >= 112", m.startBtn.width())
	}
	if got := m.inputBrowse.height(); got != uiRowH {
		t.Errorf("secondary button height = %d, want %d", got, uiRowH)
	}
	if m.inputBrowse.width() < 80 {
		t.Errorf("secondary button width = %d, want >= 80", m.inputBrowse.width())
	}
	if got := m.aboutBtn.height(); got != uiAboutBtnH {
		t.Errorf("text button height = %d, want %d", got, uiAboutBtnH)
	}
	if got := m.statusBar.height(); got != uiStatusH {
		t.Errorf("status bar height = %d, want %d", got, uiStatusH)
	}
	if m.statusBar.bottom != 580 {
		t.Errorf("status bar bottom = %d, want 580", m.statusBar.bottom)
	}
	// 命名行与预览条占用卡片 1 高度后，日志区仍保留约 128px（≈9 行）。
	if got := m.logFrame.height(); got < 120 || got > 140 {
		t.Errorf("log area height = %d, want within 120..140", got)
	}
	if m.inputBrowse.left != m.inputFrame.right+8 {
		t.Errorf("browse gap = %d, want 8", m.inputBrowse.left-m.inputFrame.right)
	}
	if m.inputFrame.left != m.outputFrame.left {
		t.Errorf("input/output left edges not aligned: %d vs %d", m.inputFrame.left, m.outputFrame.left)
	}
	// 同一卡片内元素都在卡片矩形里。
	for name, r := range map[string]rect{
		"card1Title": m.card1Title, "labelInput": m.labelInput, "inputFrame": m.inputFrame,
		"inputBrowse": m.inputBrowse, "labelOutput": m.labelOutput, "outputFrame": m.outputFrame,
		"outputBrowse": m.outputBrowse, "labelDate": m.labelDate,
	} {
		if !rectInside(r, m.card1) {
			t.Errorf("%s %+v not inside card1 %+v", name, r, m.card1)
		}
	}
	for name, r := range map[string]rect{
		"logTitle": m.logTitle, "startBtn": m.startBtn, "logFrame": m.logFrame,
	} {
		if !rectInside(r, m.card2) {
			t.Errorf("%s %+v not inside card2 %+v", name, r, m.card2)
		}
	}
	if rectOverlap(m.startBtn, m.logTitle) {
		t.Errorf("start button overlaps log title")
	}
	if rectOverlap(m.logTitle, m.logFrame) || m.logFrame.top < m.startBtn.bottom {
		t.Errorf("log frame overlaps title/start button: log=%+v start=%+v", m.logFrame, m.startBtn)
	}
	if m.aboutBtn.right != 664 {
		t.Errorf("about button right = %d, want 664", m.aboutBtn.right)
	}
}

func TestComputeMainLayoutMinAndWide(t *testing.T) {
	// 最小 600×540：不越界、卡片不重叠、日志区仍至少 40px。
	m := computeMainLayout(600, 540, 96)
	if m.card2.bottom > m.statusBar.top {
		t.Errorf("card2 bottom %d overlaps status bar top %d", m.card2.bottom, m.statusBar.top)
	}
	if m.logFrame.height() < 40 {
		t.Errorf("min-size log height = %d, want >= 40", m.logFrame.height())
	}
	if m.inputBrowse.right > m.card1.right {
		t.Errorf("browse button overflows card at min width")
	}
	if m.inputFrame.width() < 80 {
		t.Errorf("input frame too narrow: %d", m.inputFrame.width())
	}

	// 宽屏：内容最大 960 居中。
	w := computeMainLayout(1400, 900, 96)
	if w.contentW != uiMaxContentW {
		t.Errorf("wide contentW = %d, want %d", w.contentW, uiMaxContentW)
	}
	if w.contentX != (1400-uiMaxContentW)/2 {
		t.Errorf("wide contentX = %d, want centered %d", w.contentX, (1400-uiMaxContentW)/2)
	}
	if w.logFrame.height() <= m.logFrame.height() {
		t.Errorf("log area should grow with taller window: %d vs %d", w.logFrame.height(), m.logFrame.height())
	}
}

func TestComputeMainLayoutDPI(t *testing.T) {
	for _, dpi := range []int32{120, 144} {
		cw, ch := scalePx(680, dpi), scalePx(580, dpi)
		m := computeMainLayout(cw, ch, dpi)
		if got, want := m.startBtn.height(), scalePx(uiStartH, dpi); got != want {
			t.Errorf("dpi %d: primary h = %d, want %d", dpi, got, want)
		}
		if got, want := m.inputBrowse.height(), scalePx(uiRowH, dpi); got != want {
			t.Errorf("dpi %d: secondary h = %d, want %d", dpi, got, want)
		}
		// 各分量独立四舍五入，总高度允许 ±2px 取整偏差。
		if got, want := m.logFrame.height(), scalePx(128, dpi); got < want-2 || got > want+2 {
			t.Errorf("dpi %d: log h = %d, want %d±2", dpi, got, want)
		}
		if m.statusBar.bottom != ch {
			t.Errorf("dpi %d: status bar bottom = %d, want %d", dpi, m.statusBar.bottom, ch)
		}
		if !rectInside(m.startBtn, m.card2) {
			t.Errorf("dpi %d: start button outside card2", dpi)
		}
	}
}

func TestLayoutOptionRowNoOverlap(t *testing.T) {
	for _, dpi := range []int32{96, 120, 144} {
		measure := func(s string) int32 { return int32(len([]rune(s))) * scalePx(12, dpi) }
		for _, size := range [][2]int32{{600, 540}, {680, 580}, {960, 700}} {
			m := computeMainLayout(scalePx(size[0], dpi), scalePx(size[1], dpi), dpi)
			cb := defaultGroupByKindLabel
			layoutOptionRow(&m, dpi, measure, &cb)
			limit := m.card1.right - scalePx(uiCardPad, dpi)
			if cb == "" {
				t.Fatalf("checkbox label emptied")
			}
			if m.dateTravel.left != m.inputFrame.left {
				t.Errorf("dpi %d size %v: date radio left %d != field left %d", dpi, size, m.dateTravel.left, m.inputFrame.left)
			}
			if m.dateTravel.right > m.dateIssue.left || m.dateIssue.right > m.groupByKind.left {
				t.Errorf("dpi %d size %v: option overlap travel=%+v issue=%+v cb=%+v", dpi, size, m.dateTravel, m.dateIssue, m.groupByKind)
			}
			if m.groupByKind.right > limit {
				t.Errorf("dpi %d size %v: checkbox right %d > limit %d", dpi, size, m.groupByKind.right, limit)
			}
		}
	}
}

func TestLayoutNamingRow(t *testing.T) {
	for _, dpi := range []int32{96, 120, 144} {
		for _, size := range [][2]int32{{600, 540}, {680, 580}, {960, 700}} {
			m := computeMainLayout(scalePx(size[0], dpi), scalePx(size[1], dpi), dpi)
			limit := m.card1.right - scalePx(uiCardPad, dpi)
			for name, r := range map[string]rect{
				"labelNaming": m.labelNaming, "reimburser": m.reimburserFrame, "prefix": m.prefixFrame,
				"preset": m.presetFrame, "customBtn": m.customFieldsBtn, "preview": m.previewBar,
			} {
				if !rectInside(r, m.card1) {
					t.Errorf("dpi %d size %v: %s %+v outside card1 %+v", dpi, size, name, r, m.card1)
				}
			}
			if m.reimburserFrame.right > m.prefixFrame.left ||
				m.prefixFrame.right > m.presetFrame.left ||
				m.presetFrame.right > m.customFieldsBtn.left {
				t.Errorf("dpi %d size %v: naming controls overlap: %+v %+v %+v %+v",
					dpi, size, m.reimburserFrame, m.prefixFrame, m.presetFrame, m.customFieldsBtn)
			}
			if m.customFieldsBtn.right > limit {
				t.Errorf("dpi %d size %v: custom button right %d > limit %d", dpi, size, m.customFieldsBtn.right, limit)
			}
			if m.reimburserFrame.width() < scalePx(96, dpi) || m.prefixFrame.width() < scalePx(104, dpi) || m.presetFrame.width() < scalePx(104, dpi) {
				t.Errorf("dpi %d size %v: naming control too narrow: %d/%d/%d",
					dpi, size, m.reimburserFrame.width(), m.prefixFrame.width(), m.presetFrame.width())
			}
			if m.previewBar.left != m.inputFrame.left {
				t.Errorf("dpi %d size %v: preview left %d != field left %d", dpi, size, m.previewBar.left, m.inputFrame.left)
			}
			if m.previewBar.right != limit {
				t.Errorf("dpi %d size %v: preview right %d != limit %d", dpi, size, m.previewBar.right, limit)
			}
			if m.previewBar.top < m.reimburserFrame.bottom+scalePx(4, dpi) {
				t.Errorf("dpi %d size %v: preview overlaps naming row", dpi, size)
			}
			if m.previewBar.bottom+scalePx(uiCardPad, dpi) > m.card1.bottom {
				t.Errorf("dpi %d size %v: preview overflows card1 bottom", dpi, size)
			}
		}
	}
}

func TestComputeCustomFieldsLayout(t *testing.T) {
	for _, dpi := range []int32{96, 120, 144} {
		rc, h := computeCustomFieldsLayout(dpi)
		if h != scalePx(customFieldsClientH, dpi) {
			t.Errorf("dpi %d: client height = %d, want %d", dpi, h, scalePx(customFieldsClientH, dpi))
		}
		client := rectOf(0, 0, scalePx(customFieldsClientW, dpi), h)
		for name, r := range map[string]rect{
			"subtitle": rc.subtitle, "up": rc.up, "down": rc.down, "reset": rc.reset,
			"ok": rc.ok, "cancel": rc.cancel,
			"preview0": rc.previews[0], "preview1": rc.previews[1], "preview2": rc.previews[2],
		} {
			if !rectInside(r, client) {
				t.Errorf("dpi %d: %s %+v outside dialog %+v", dpi, name, r, client)
			}
		}
		for i := 0; i < 9; i++ {
			if !rectInside(rc.list[i], client) {
				t.Errorf("dpi %d: row %d outside dialog", dpi, i)
			}
			if i > 0 && rc.list[i].top < rc.list[i-1].bottom {
				t.Errorf("dpi %d: row %d overlaps previous row", dpi, i)
			}
		}
		if rc.list[8].bottom > rc.previews[0].top {
			t.Errorf("dpi %d: previews overlap field list", dpi)
		}
		if rc.previews[2].bottom > rc.ok.top {
			t.Errorf("dpi %d: buttons overlap previews", dpi)
		}
		if rc.up.left < rc.list[0].right || rc.reset.bottom > rc.ok.top {
			t.Errorf("dpi %d: action column overlaps list/buttons", dpi)
		}
		if rc.ok.right > client.right || rc.cancel.left < client.left {
			t.Errorf("dpi %d: bottom buttons outside dialog", dpi)
		}
	}
}

func TestComputeAboutLayout(t *testing.T) {
	rc0, h0 := computeAboutLayout(96, 0)
	rc1, h1 := computeAboutLayout(96, 1)
	rc2, h2 := computeAboutLayout(96, 2)
	if rc0.star.height() != 36 || rc0.star.width() < 112 {
		t.Errorf("star CTA size: %+v", rc0.star)
	}
	if rc0.degrade.width() != 384 || rc0.degrade.height() != 96 {
		t.Errorf("degrade box = %+v, want 384x96", rc0.degrade)
	}
	if h2-h0 != aboutCardH-aboutDegradeH {
		t.Errorf("client height delta = %d, want %d", h2-h0, aboutCardH-aboutDegradeH)
	}
	if h1 != h2 {
		t.Errorf("single vs dual card client height: %d vs %d", h1, h2)
	}
	if rc1.qrCards[0].left != (480-aboutCardW)/2 || rc1.qrCards[0].width() != 184 || rc1.qrCards[0].height() != 208 {
		t.Errorf("single qr card not centered: %+v", rc1.qrCards[0])
	}
	if rc2.qrCards[0].left != 48 || rc2.qrCards[0].width() != 184 || rc2.qrCards[0].height() != 208 {
		t.Errorf("qr card0 = %+v", rc2.qrCards[0])
	}
	if rc2.qrCards[1].left-rc2.qrCards[0].right != 16 {
		t.Errorf("qr card gap = %d, want 16", rc2.qrCards[1].left-rc2.qrCards[0].right)
	}
	if rc1.qrImgs[0].width() != 160 || rc1.qrImgs[0].height() != 160 {
		t.Errorf("qr image = %+v, want 160x160", rc1.qrImgs[0])
	}
	if rc1.qrImgs[0].left != rc1.qrCards[0].left+12 || rc1.qrImgs[0].top != rc1.qrCards[0].top+12 {
		t.Errorf("qr image padding != 12: card=%+v img=%+v", rc1.qrCards[0], rc1.qrImgs[0])
	}
	if rc1.qrCaption[0].top < rc1.qrImgs[0].bottom+8 {
		t.Errorf("caption overlaps qr image")
	}
	if rc1.home.left != 48 || rc1.closeBtn.right != 480-48 {
		t.Errorf("bottom buttons don't align with QR row: home=%+v close=%+v", rc1.home, rc1.closeBtn)
	}
	if rc1.home.bottom > h1 || rc1.closeBtn.bottom > h1 {
		t.Errorf("buttons overflow client height %d", h1)
	}
	// 125% / 150%
	for _, dpi := range []int32{120, 144} {
		rc, h := computeAboutLayout(dpi, 1)
		if rc.star.height() != scalePx(36, dpi) || rc.qrImgs[0].width() != scalePx(160, dpi) {
			t.Errorf("dpi %d scale wrong: star=%+v img=%+v", dpi, rc.star, rc.qrImgs[0])
		}
		if h <= scalePx(aboutCardH, dpi) {
			t.Errorf("dpi %d height suspicious: %d", dpi, h)
		}
	}
}

func TestComputeDoneLayout(t *testing.T) {
	rc, h := computeDoneLayout(96, false)
	rcF, hF := computeDoneLayout(96, true)
	if rc.openBtn.height() != 36 || rc.openBtn.width() < 112 {
		t.Errorf("open button = %+v", rc.openBtn)
	}
	if rc.closeBtn.height() != 32 || rc.closeBtn.width() < 80 {
		t.Errorf("close button = %+v", rc.closeBtn)
	}
	if rc.hint.height() != 0 {
		t.Errorf("no-failure layout should not reserve hint, got %+v", rc.hint)
	}
	if rcF.hint.height() != doneHintH {
		t.Errorf("failure hint height = %d, want %d", rcF.hint.height(), doneHintH)
	}
	if hF-h != doneHintH+8 {
		t.Errorf("failure dialog height delta = %d, want %d", hF-h, doneHintH+8)
	}
	for i := 0; i < 4; i++ {
		if rc.stats[i].width() <= 0 || !rectInside(rc.stats[i], rectOf(donePadX, rc.stats[i].top, doneClientW-2*donePadX, doneStatH)) {
			t.Errorf("stat cell %d = %+v", i, rc.stats[i])
		}
		if i > 0 && rc.stats[i].left < rc.stats[i-1].right {
			t.Errorf("stat cells overlap at %d", i)
		}
	}
	if rc.stats[0].left != donePadX || rc.stats[3].right != doneClientW-donePadX {
		t.Errorf("stats row not aligned to content box: %+v .. %+v", rc.stats[0], rc.stats[3])
	}
	if !rectInside(rc.pathEdit, rc.pathFrame) {
		t.Errorf("path edit %+v outside frame %+v", rc.pathEdit, rc.pathFrame)
	}
	if rc.openBtn.bottom+donePadBot != h {
		t.Errorf("bottom padding mismatch: open bottom %d clientH %d", rc.openBtn.bottom, h)
	}
}

func TestDoneHeaderTexts(t *testing.T) {
	title, sub, col, glyph := doneHeaderTexts(processor.Summary{Found: 0})
	if !strings.Contains(title, "未发现") || col != colWarning || glyph != "!" {
		t.Errorf("found=0: %q %q %v %q", title, sub, col, glyph)
	}
	title, sub, col, glyph = doneHeaderTexts(processor.Summary{Found: 5, Succeeded: 3, Failed: 2})
	if !strings.Contains(title, "部分失败") || !strings.Contains(sub, "2") || col != colWarning || glyph != "!" {
		t.Errorf("failed>0: %q %q %v %q", title, sub, col, glyph)
	}
	title, sub, col, glyph = doneHeaderTexts(processor.Summary{Found: 5, Succeeded: 5})
	if title != "整理完成" || sub == "" || col != colSuccess || glyph != "✓" {
		t.Errorf("success: %q %q %v %q", title, sub, col, glyph)
	}
}

func TestApplyProgressStates(t *testing.T) {
	a := &app{}
	a.applyProgress(processor.Progress{Phase: processor.PhaseScanning, Total: 12})
	if a.status.kind != stScanning || !strings.Contains(a.status.text, "扫描") || a.status.total != 12 {
		t.Errorf("scanning state: %+v", a.status)
	}
	a.applyProgress(processor.Progress{Phase: processor.PhaseProcessing, Done: 3, Total: 12})
	if a.status.kind != stProcessing || a.status.done != 3 || !strings.Contains(a.status.text, "已完成 3/12") {
		t.Errorf("processing state: %+v", a.status)
	}
}

func TestFriendlyErrorCopy(t *testing.T) {
	check := func(name, title, body string) {
		t.Helper()
		if strings.TrimSpace(title) == "" || strings.TrimSpace(body) == "" {
			t.Errorf("%s: empty title/body", name)
		}
		if strings.Contains(strings.ToLower(body), "goroutine") || strings.Contains(body, "runtime error") {
			t.Errorf("%s: raw stack leaked: %q", name, body)
		}
		if !strings.Contains(body, "请") && !strings.Contains(body, "重新") {
			t.Errorf("%s: advice missing: %q", name, body)
		}
	}

	cases := []struct {
		err   error
		title string
	}{
		{errors.New("输入目录为空"), "还没有选择输入目录"},
		{errors.New("输出目录为空"), "还没有选择输出目录"},
		{errors.New("输出目录不能与输入目录相同"), "输出目录不能和输入目录相同"},
		{errors.New("输入目录无效: bad"), "文件夹路径无效"},
		{errors.New("其他"), "参数需要调整"},
	}
	for _, c := range cases {
		title, body := friendlyConfigError(c.err)
		check("config:"+c.err.Error(), title, body)
		if title != c.title {
			t.Errorf("config %q title = %q, want %q", c.err.Error(), title, c.title)
		}
	}

	dirCases := []struct {
		err   error
		title string
	}{
		{errors.New("输入目录不是文件夹: X"), "选择的位置不是文件夹"},
		{errors.New("输出目录不存在: X"), "文件夹不存在"},
		{errors.New("读取输出目录失败: Access is denied."), "没有权限访问该文件夹"},
		{errors.New("读取输出目录失败: 其他错误"), "无法使用该文件夹"},
	}
	for _, c := range dirCases {
		title, body := friendlyDirError(c.err)
		check("dir:"+c.err.Error(), title, body)
		if title != c.title {
			t.Errorf("dir %q title = %q, want %q", c.err.Error(), title, c.title)
		}
	}

	runCases := []struct {
		err   error
		title string
	}{
		{errors.New("输出目录不能与输入目录相同"), "输出目录不能和输入目录相同"},
		{errors.New("open X: Access is denied."), "没有权限写入输出目录"},
		{errors.New("创建输出目录失败: mkdir X"), "无法准备输出目录"},
		{errors.New("未知错误"), "整理没有完成"},
	}
	for _, c := range runCases {
		title, body, short := friendlyRunError(c.err)
		check("run:"+c.err.Error(), title, body)
		if title != c.title || short == "" {
			t.Errorf("run %q => title %q short %q, want %q", c.err.Error(), title, short, c.title)
		}
	}

	if err := validateRequiredText("  ", "输入目录"); err == nil {
		t.Error("validateRequiredText should reject blank")
	}
	if err := validateRequiredText("Z:\\票据", "输入目录"); err != nil {
		t.Errorf("validateRequiredText unexpected error: %v", err)
	}
}

func relativeLuminance(c rgbColor) float64 {
	lin := func(v uint32) float64 {
		s := float64(v) / 255.0
		if s <= 0.03928 {
			return s / 12.92
		}
		return math.Pow((s+0.055)/1.055, 2.4)
	}
	return 0.2126*lin(c.r()) + 0.7152*lin(c.g()) + 0.0722*lin(c.b())
}

func contrastRatio(a, b rgbColor) float64 {
	la, lb := relativeLuminance(a), relativeLuminance(b)
	if la < lb {
		la, lb = lb, la
	}
	return (la + 0.05) / (lb + 0.05)
}

func TestDesignTokensContrast(t *testing.T) {
	// 主要文字/主色组合达到 WCAG AA（≥4.5:1）；辅助/禁用色按规范仅用于占位与禁用态。
	pairs := []struct {
		name string
		fg   rgbColor
		bg   rgbColor
	}{
		{"主文字/卡片", colText, colCard},
		{"主文字/画布", colText, colCanvas},
		{"次文字/卡片", colTextSub, colCard},
		{"次文字/画布", colTextSub, colCanvas},
		{"次文字/次级底", colTextSub, colSubtle},
		{"主色/卡片", colPrimary, colCard},
		{"主色/画布", colPrimary, colCanvas},
		{"主色/浅底", colPrimary, colPrimarySoft},
		{"白字/主按钮", colCard, colPrimary},
		{"成功字/卡片", colSuccessText, colCard},
		{"警告字/卡片", colWarningText, colCard},
		{"错误字/卡片", colError, colCard},
		{"错误字/次级底", colError, colSubtle},
	}
	for _, p := range pairs {
		if got := contrastRatio(p.fg, p.bg); got < 4.5 {
			t.Errorf("%s contrast = %.2f, want >= 4.5", p.name, got)
		}
	}
	// 核心令牌值锁定，防止被无意改色。
	if colCanvas != 0xF3F5F8 || colCard != 0xFFFFFF || colPrimary != 0x2563EB ||
		colBorder != 0xE2E8F0 || colText != 0x0F172A || colTextSub != 0x475569 {
		t.Errorf("core design tokens changed")
	}
}
