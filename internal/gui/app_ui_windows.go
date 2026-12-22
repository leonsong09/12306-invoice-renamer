//go:build windows

package gui

import (
	"TrainTicketsTool/internal/invoice"
	"TrainTicketsTool/internal/processor"
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"syscall"
)

// 逻辑像素（96 DPI 基准）布局常量（《前端优化与验收标准》§1/§2 的 8px 栅格体系）。
const (
	uiPad         int32 = 16
	uiGap         int32 = 12
	uiHeaderH     int32 = 48
	uiCardPad     int32 = 16
	uiCardTitleH  int32 = 18
	uiTitleGap    int32 = 10
	uiRowH        int32 = 32
	uiRowGap      int32 = 10
	uiLabelW      int32 = 56
	uiLabelGap    int32 = 8
	uiBrowseW     int32 = 80
	uiBtnGap      int32 = 8
	uiOptGap      int32 = 12
	uiOptH        int32 = 24
	uiNameGap     int32 = 8
	uiPreviewGap  int32 = 8
	uiPreviewH    int32 = 24
	uiCustomBtnW  int32 = 96
	uiCard1H      int32 = 242
	uiStartW      int32 = 112
	uiStartH      int32 = 36
	uiLogGap      int32 = 12
	uiStatusH     int32 = 30
	uiMinW        int32 = 600
	uiMinH        int32 = 540
	uiDefaultW    int32 = 680
	uiDefaultH    int32 = 580
	uiMaxContentW int32 = 960
	uiAboutBtnW   int32 = 116
	uiAboutBtnH   int32 = 28
	uiEditInsetX  int32 = 8
	uiEditInsetY  int32 = 5
	uiLogInsetX   int32 = 10
	uiLogInsetY   int32 = 8
	uiCardRadius  int32 = 8
	uiFieldRadius int32 = 6

	// autoOutputDirName 是选择输入目录后自动建议的输出文件夹名（位于输入目录内）。
	autoOutputDirName = "已整理_报销票据"

	defaultGroupByKindLabel = "按类型分文件夹（火车票 / 数电票 / 滴滴行程单）"
	compactGroupByKindLabel = "按类型分文件夹（火车票/数电票/滴滴）"

	logPlaceholderText = "准备就绪：选择票据所在文件夹后，点击「开始整理」。\r\n处理日志会逐条显示：OK 成功 / SKIP 重复跳过 / ERR 失败。"
)

// ---- 运行状态机（6 态：idle / scanning / processing / success / partial / failed）----

type runState int

const (
	stIdle runState = iota
	stScanning
	stProcessing
	stSuccess
	stPartial
	stFailed
)

type statusState struct {
	kind  runState
	text  string
	done  int
	total int
	anim  int
}

// ---- 布局 ----

type mainRects struct {
	contentX, contentW int32
	dividerY           int32
	title, subtitle    rect
	aboutBtn           rect
	card1              rect
	card1Title         rect
	labelInput         rect
	labelOutput        rect
	labelDate          rect
	inputFrame         rect
	outputFrame        rect
	inputBrowse        rect
	outputBrowse       rect
	dateTravel         rect
	dateIssue          rect
	groupByKind        rect
	labelNaming        rect
	reimburserFrame    rect
	prefixFrame        rect
	presetFrame        rect
	customFieldsBtn    rect
	previewBar         rect
	card2              rect
	logTitle           rect
	logHelper          rect
	startBtn           rect
	logFrame           rect
	statusBar          rect
}

// computeMainLayout 计算主窗口全部几何（纯函数，可单测）：默认 680×580，最小 600×540，
// 最大内容宽 960 居中；纵向多余空间全部给日志区（默认约 128px，符合产品 A 常驻 120–180px）。
func computeMainLayout(clientW, clientH, dpi int32) mainRects {
	s := func(v int32) int32 { return scalePx(v, dpi) }
	var m mainRects
	margin := s(uiPad)
	cw := clientW - 2*margin
	if cw < s(200) {
		cw = s(200)
	}
	if maxW := s(uiMaxContentW); cw > maxW {
		cw = maxW
	}
	cx := (clientW - cw) / 2
	m.contentX, m.contentW = cx, cw

	top := margin
	headTextW := cw - s(uiAboutBtnW) - s(16)
	if headTextW < s(80) {
		headTextW = s(80)
	}
	m.title = rectOf(cx, top+s(2), headTextW, s(22))
	m.subtitle = rectOf(cx, top+s(24), headTextW, s(18))
	m.aboutBtn = rectOf(cx+cw-s(uiAboutBtnW), top+(s(uiHeaderH)-s(uiAboutBtnH))/2, s(uiAboutBtnW), s(uiAboutBtnH))
	m.dividerY = top + s(uiHeaderH)

	y := m.dividerY + s(uiGap)
	pad := s(uiCardPad)

	// 卡片 1：整理设置（输入目录 / 输出目录 / 日期口径 + 分类）
	m.card1 = rectOf(cx, y, cw, s(uiCard1H))
	m.card1Title = rectOf(cx+pad, y+pad, cw-2*pad, s(uiCardTitleH))
	rowY := y + pad + s(uiCardTitleH) + s(uiTitleGap)
	fieldX := cx + pad + s(uiLabelW) + s(uiLabelGap)
	fieldW := cx + cw - pad - fieldX - s(uiBtnGap) - s(uiBrowseW)
	if fieldW < s(80) {
		fieldW = s(80)
	}
	m.labelInput = rectOf(cx+pad, rowY, s(uiLabelW), s(uiRowH))
	m.inputFrame = rectOf(fieldX, rowY, fieldW, s(uiRowH))
	m.inputBrowse = rectOf(fieldX+fieldW+s(uiBtnGap), rowY, s(uiBrowseW), s(uiRowH))

	row2Y := rowY + s(uiRowH) + s(uiRowGap)
	m.labelOutput = rectOf(cx+pad, row2Y, s(uiLabelW), s(uiRowH))
	m.outputFrame = rectOf(fieldX, row2Y, fieldW, s(uiRowH))
	m.outputBrowse = rectOf(fieldX+fieldW+s(uiBtnGap), row2Y, s(uiBrowseW), s(uiRowH))

	optY := row2Y + s(uiRowH) + s(uiOptGap)
	m.labelDate = rectOf(cx+pad, optY, s(uiLabelW), s(uiOptH))
	// 选项行的最终位置由 layoutOptionRow 按文本测量结果细化（此处给出占位）。
	m.dateTravel = rectOf(fieldX, optY, s(140), s(uiOptH))
	m.dateIssue = rectOf(fieldX+s(148), optY, s(72), s(uiOptH))
	m.groupByKind = rectOf(fieldX+s(240), optY, cx+cw-pad-(fieldX+s(240)), s(uiOptH))

	// 命名行：报销人 / 前缀 / 命名格式下拉 / 自定义字段…（全部从字段列对齐）
	nameY := optY + s(uiOptH) + s(uiNameGap)
	rightLimit := cx + cw - pad
	gap := s(uiBtnGap)
	m.labelNaming = rectOf(cx+pad, nameY, s(uiLabelW), s(uiRowH))
	avail := rightLimit - fieldX - 3*gap - s(uiCustomBtnW)
	if avail < s(200) {
		avail = s(200)
	}
	reimbW := clampI32(avail*30/100, s(96), s(180))
	prefixW := clampI32(avail*35/100, s(104), s(240))
	comboW := avail - reimbW - prefixW
	if comboW < s(104) {
		comboW = s(104)
	}
	if comboW > s(240) {
		comboW = s(240)
	}
	m.reimburserFrame = rectOf(fieldX, nameY, reimbW, s(uiRowH))
	m.prefixFrame = rectOf(m.reimburserFrame.right+gap, nameY, prefixW, s(uiRowH))
	m.presetFrame = rectOf(m.prefixFrame.right+gap, nameY, comboW, s(uiRowH))
	m.customFieldsBtn = rectOf(m.presetFrame.right+gap, nameY, s(uiCustomBtnW), s(uiRowH))

	// 实时预览条：与字段列左对齐，横跨到卡片右内边距。
	previewY := nameY + s(uiRowH) + s(uiPreviewGap)
	m.previewBar = rectOf(fieldX, previewY, rightLimit-fieldX, s(uiPreviewH))
	// 卡片 1 高度由内容实际占用推导，避免各分量独立取整后在 125%/150% DPI 溢出。
	m.card1.bottom = m.previewBar.bottom + pad

	// 卡片 2：处理日志 + 主按钮
	y2 := m.card1.bottom + s(uiGap)
	statusH := s(uiStatusH)
	bottom := clientH - statusH - s(uiGap)
	minCard2H := pad*2 + s(uiStartH) + s(uiLogGap) + s(40)
	if y2+minCard2H > bottom {
		bottom = y2 + minCard2H
	}
	m.card2 = rectOf(cx, y2, cw, bottom-y2)
	m.logTitle = rectOf(cx+pad, y2+pad, s(160), s(uiStartH))
	m.startBtn = rectOf(cx+cw-pad-s(uiStartW), y2+pad, s(uiStartW), s(uiStartH))
	logTop := y2 + pad + s(uiStartH) + s(uiLogGap)
	logH := m.card2.bottom - pad - logTop
	if logH < s(40) {
		logH = s(40)
	}
	m.logFrame = rectOf(cx+pad, logTop, cw-2*pad, logH)
	m.logHelper = rectOf(cx+pad, y2+pad, s(160), s(uiStartH))
	m.statusBar = rectOf(0, clientH-statusH, clientW, statusH)
	return m
}

// layoutOptionRow 用实际字体度量摆放选项行（单选 ×2 + 复选框），优先完整文案，
// 放不下时逐级收紧文案与间距，保证 600px 最小宽度下不重叠、不截断。
func layoutOptionRow(m *mainRects, dpi int32, measure func(string) int32, checkboxText *string) {
	s := func(v int32) int32 { return scalePx(v, dpi) }
	optY := m.labelDate.top
	fieldX := m.inputFrame.left
	rightLimit := m.card1.right - s(uiCardPad)
	const radio1Text = "乘车/出行日期（推荐）"
	const radio2Text = "开票日期"
	glyph := s(20) // 原生单选圆点 / 复选框方框占位（含图文间距）
	r1W := measure(radio1Text) + glyph
	r2W := measure(radio2Text) + glyph
	type cand struct {
		text       string
		gapR, gapC int32
	}
	cands := []cand{
		{*checkboxText, s(16), s(24)},
		{compactGroupByKindLabel, s(16), s(24)},
		{compactGroupByKindLabel, s(12), s(16)},
	}
	chosen := cands[len(cands)-1]
	for _, c := range cands {
		if fieldX+r1W+c.gapR+r2W+c.gapC+measure(c.text)+glyph <= rightLimit {
			chosen = c
			break
		}
	}
	*checkboxText = chosen.text
	cbW := measure(chosen.text) + glyph
	x := fieldX
	m.dateTravel = rectOf(x, optY, r1W, s(uiOptH))
	x += r1W + chosen.gapR
	m.dateIssue = rectOf(x, optY, r2W, s(uiOptH))
	x += r2W + chosen.gapC
	if x+cbW > rightLimit {
		cbW = rightLimit - x
		if cbW < s(60) {
			cbW = s(60)
		}
	}
	m.groupByKind = rectOf(x, optY, cbW, s(uiOptH))
}

// ---- 创建 / 字体 / 重排 ----

func (a *app) onCreate(hwnd syscall.Handle) error {
	a.hwnd = hwnd
	a.dpi = windowDPI(hwnd)
	if err := a.initIcons(hwnd); err != nil {
		return err
	}
	a.fonts = createUiFonts(a.dpi)
	a.brushes = createUiBrushes()
	setWindowText(hwnd, windowTitle())
	setClientWindowSize(hwnd, scalePx(uiDefaultW, a.dpi), scalePx(uiDefaultH, a.dpi))

	a.inputEdit = createEdit(hwnd, idInputEdit, 0, 0, 10, 10)
	setEditCueBanner(a.inputEdit, "请选择或粘贴票据所在文件夹")
	a.inputBrowse = createOwnerButton(hwnd, idInputBrowse, "浏览…", btnSecondary, colCard, a.fonts.button, rectOf(0, 0, 10, 10))
	a.outputEdit = createEdit(hwnd, idOutputEdit, 0, 0, 10, 10)
	setEditCueBanner(a.outputEdit, "选择输入目录后自动填入，也可手动指定")
	a.outputBrowse = createOwnerButton(hwnd, idOutputBrowse, "浏览…", btnSecondary, colCard, a.fonts.button, rectOf(0, 0, 10, 10))
	// 组内第一个单选框带 WS_GROUP，键盘方向键在两个日期选项间形成一组。
	a.dateTravel = createRadioWithStyle(hwnd, idDateTravel, "乘车/出行日期（推荐）", 0, 0, 10, 10, true, wsGroup)
	a.dateIssue = createRadio(hwnd, idDateIssue, "开票日期", 0, 0, 10, 10, false)
	a.groupByKind = createCheckbox(hwnd, idGroupByKind, defaultGroupByKindLabel, 0, 0, 10, 10, a.startGroupByKind)
	a.reimburserEdit = createEdit(hwnd, idReimburserEdit, 0, 0, 10, 10)
	setEditCueBanner(a.reimburserEdit, "报销人（可选）")
	a.prefixEdit = createEdit(hwnd, idPrefixEdit, 0, 0, 10, 10)
	setEditCueBanner(a.prefixEdit, "前缀，如 2026差旅")
	a.presetCombo = createComboBox(hwnd, idPresetCombo, 0, 0, 10, 10)
	for _, opt := range presetOptions {
		comboAddString(a.presetCombo, opt.label)
	}
	a.customFieldsBtn = createOwnerButton(hwnd, idCustomFieldsBtn, "自定义字段…", btnSecondary, colCard, a.fonts.button, rectOf(0, 0, 10, 10))
	a.startButton = createOwnerButton(hwnd, idStartButton, "开始整理", btnPrimary, colCard, a.fonts.button, rectOf(0, 0, 10, 10))
	// 收口日期单选框的 WS_GROUP 方向键组：组界到下一个 WS_GROUP 控件为止。
	// 必须紧接在 dateIssue 之后，否则分类复选框/命名控件会被并进单选组，方向键跨控件跳出。
	addWindowStyle(a.groupByKind, wsGroup)
	a.aboutButton = createOwnerButton(hwnd, idAboutButton, "★ 关于与支持", btnText, colCanvas, a.fonts.button, rectOf(0, 0, 10, 10))
	a.logEdit = createLogEdit(hwnd, idLogEdit, 0, 0, 10, 10)

	a.applyFonts()
	// 视觉上的 Tab 顺序固定为任务流：输入 → 浏览 → 输出 → 浏览 → 日期 → 分类 → 报销人 → 前缀 → 命名格式 → 自定义字段 → 开始整理 → 关于与支持。
	setTabOrder(a.inputEdit, a.inputBrowse, a.outputEdit, a.outputBrowse, a.dateTravel, a.dateIssue, a.groupByKind,
		a.reimburserEdit, a.prefixEdit, a.presetCombo, a.customFieldsBtn, a.startButton, a.aboutButton)

	a.status = statusState{kind: stIdle, text: "选择目录后点击开始"}
	a.layout()
	a.applyInitialPaths()
	a.showLogPlaceholder()

	if err := a.handleFirstRun(hwnd); err != nil {
		return err
	}
	return nil
}

func (a *app) applyFonts() {
	setControlFont(a.inputEdit, a.fonts.body)
	setControlFont(a.outputEdit, a.fonts.body)
	setControlFont(a.dateTravel, a.fonts.body)
	setControlFont(a.dateIssue, a.fonts.body)
	setControlFont(a.groupByKind, a.fonts.body)
	setControlFont(a.reimburserEdit, a.fonts.body)
	setControlFont(a.prefixEdit, a.fonts.body)
	setControlFont(a.presetCombo, a.fonts.body)
	setControlFont(a.logEdit, a.fonts.mono)
	setButtonFont(a.inputBrowse, a.fonts.button)
	setButtonFont(a.outputBrowse, a.fonts.button)
	setButtonFont(a.customFieldsBtn, a.fonts.button)
	setButtonFont(a.startButton, a.fonts.button)
	setButtonFont(a.aboutButton, a.fonts.button)
}

// applyDPI 在 Per-Monitor DPI 变化时重建字体阶梯并按新 DPI 重排。
func (a *app) applyDPI(dpi int32) {
	if dpi <= 0 {
		dpi = dpiBase
	}
	if dpi == a.dpi {
		return
	}
	a.dpi = dpi
	a.fonts.destroy()
	a.fonts = createUiFonts(dpi)
	a.applyFonts()
	a.layout()
}

func (a *app) layout() {
	if a.hwnd == 0 {
		return
	}
	rc := getClientRect(a.hwnd)
	m := computeMainLayout(rc.width(), rc.height(), a.dpi)
	cbText := defaultGroupByKindLabel
	if cur, err := getWindowText(a.groupByKind); err == nil && cur != "" {
		cbText = cur
	}
	layoutOptionRow(&m, a.dpi, func(t string) int32 { return measureTextWidth(a.fonts.body, t) }, &cbText)
	if cur, _ := getWindowText(a.groupByKind); cur != cbText {
		setWindowText(a.groupByKind, cbText)
	}
	s := func(v int32) int32 { return scalePx(v, a.dpi) }
	move := func(h syscall.Handle, r rect) {
		if h != 0 {
			procMoveWindow.Call(uintptr(h), uintptr(r.left), uintptr(r.top), uintptr(r.width()), uintptr(r.height()), 1)
		}
	}
	move(a.inputEdit, m.inputFrame.inset(s(uiEditInsetX), s(uiEditInsetY)))
	move(a.inputBrowse, m.inputBrowse)
	move(a.outputEdit, m.outputFrame.inset(s(uiEditInsetX), s(uiEditInsetY)))
	move(a.outputBrowse, m.outputBrowse)
	move(a.dateTravel, m.dateTravel)
	move(a.dateIssue, m.dateIssue)
	move(a.groupByKind, m.groupByKind)
	move(a.reimburserEdit, m.reimburserFrame.inset(s(uiEditInsetX), s(uiEditInsetY)))
	move(a.prefixEdit, m.prefixFrame.inset(s(uiEditInsetX), s(uiEditInsetY)))
	moveCombo(a.presetCombo, m.presetFrame, s(220))
	move(a.customFieldsBtn, m.customFieldsBtn)
	move(a.startButton, m.startBtn)
	move(a.aboutButton, m.aboutBtn)
	move(a.logEdit, m.logFrame.inset(s(uiLogInsetX), s(uiLogInsetY)))

	// 日志标题右侧的辅助说明（OK / SKIP / ERR 图例）
	titleW := measureTextWidth(a.fonts.cardTitle, "处理日志")
	helperX := m.logTitle.left + titleW + s(12)
	helperRight := m.startBtn.left - s(12)
	if helperRight > helperX {
		m.logHelper = rectOf(helperX, m.logTitle.top, helperRight-helperX, s(uiStartH))
	} else {
		m.logHelper = rectOf(0, 0, 0, 0)
	}
	a.rc = m
	invalidateRect(a.hwnd, nil)
}

// ---- 绘制（32 位 DIB 双缓冲：画布 + 抗锯齿圆角卡片 + GDI 文本）----

func (a *app) onPaint() {
	var ps paintStruct
	hdc := beginPaint(a.hwnd, &ps)
	if hdc == 0 {
		return
	}
	rc := getClientRect(a.hwnd)
	if c := newCanvas(hdc, rc.width(), rc.height()); c != nil {
		a.paintMain(c)
		c.blitTo(hdc)
		c.destroy()
	}
	endPaint(a.hwnd, &ps)
}

func (a *app) onPrintClient(hdc uintptr) {
	if hdc == 0 {
		return
	}
	rc := getClientRect(a.hwnd)
	if c := newCanvas(hdc, rc.width(), rc.height()); c != nil {
		a.paintMain(c)
		c.blitTo(hdc)
		c.destroy()
	}
}

func (a *app) paintMain(c *uiCanvas) {
	s := func(v int32) int32 { return scalePx(v, a.dpi) }
	m := a.rc
	if m.contentW == 0 {
		m = computeMainLayout(c.w, c.h, a.dpi)
	}
	c.fillRect(0, 0, c.w, c.h, colCanvas)

	// 顶部：产品名 + 一句话副标题 + 右侧「关于与支持」文字按钮
	c.drawText("报销票据整理器", a.fonts.title, colText, m.title, dtLeft|dtVCenter|dtSingleLine|dtNoPrefix)
	c.drawText("一键整理 12306 · 数电票 · 滴滴行程单，自动重命名归档", a.fonts.body, colTextSub, m.subtitle, dtLeft|dtVCenter|dtSingleLine|dtNoPrefix|dtEndEllipsis)
	c.fillRect(m.contentX, m.dividerY, m.contentW, max32(1, s(1)), colBorder)

	// 卡片 1：整理设置
	c.strokeRoundRect(m.card1.left, m.card1.top, m.card1.width(), m.card1.height(), s(uiCardRadius), colCard, colBorder)
	labelFlags := uint32(dtLeft | dtVCenter | dtSingleLine | dtNoPrefix)
	c.drawText("整理设置", a.fonts.cardTitle, colText, m.card1Title, labelFlags)
	c.drawText("输入目录", a.fonts.body, colTextSub, m.labelInput, labelFlags)
	c.drawText("输出目录", a.fonts.body, colTextSub, m.labelOutput, labelFlags)
	c.drawText("日期口径", a.fonts.body, colTextSub, m.labelDate, labelFlags)
	c.drawText("命名", a.fonts.body, colTextSub, m.labelNaming, labelFlags)
	a.paintFieldFrame(c, m.inputFrame, a.focusedField == 1)
	a.paintFieldFrame(c, m.outputFrame, a.focusedField == 2)
	a.paintFieldFrame(c, m.reimburserFrame, a.focusedField == 3)
	a.paintFieldFrame(c, m.prefixFrame, a.focusedField == 4)
	a.paintPreviewBar(c, m)

	// 卡片 2：处理日志 + 主按钮
	c.strokeRoundRect(m.card2.left, m.card2.top, m.card2.width(), m.card2.height(), s(uiCardRadius), colCard, colBorder)
	c.drawText("处理日志", a.fonts.cardTitle, colText, m.logTitle, labelFlags)
	if m.logHelper.width() > 0 {
		c.drawText("OK 成功 · SKIP 重复跳过 · ERR 失败", a.fonts.small, colTextSub, m.logHelper, labelFlags)
	}
	c.strokeRoundRect(m.logFrame.left, m.logFrame.top, m.logFrame.width(), m.logFrame.height(), s(uiFieldRadius), colSubtle, colBorder)

	a.paintStatusBar(c, m)
}

func (a *app) paintFieldFrame(c *uiCanvas, frame rect, focused bool) {
	s := func(v int32) int32 { return scalePx(v, a.dpi) }
	fill := colCard
	border := colBorder
	if !isWindowEnabled(a.inputEdit) {
		fill = colDisabledBg
		border = colBorder
	} else if focused {
		border = colPrimary
	}
	c.strokeRoundRect(frame.left, frame.top, frame.width(), frame.height(), s(uiFieldRadius), fill, border)
}

// paintPreviewBar 画命名实时预览条（浅灰底）：文案随输入/下拉选择即时变化。
func (a *app) paintPreviewBar(c *uiCanvas, m mainRects) {
	s := func(v int32) int32 { return scalePx(v, a.dpi) }
	bar := m.previewBar
	c.strokeRoundRect(bar.left, bar.top, bar.width(), bar.height(), s(uiFieldRadius), colSubtle, colBorder)
	naming := a.namingConfigFromEdits()
	text, warn := buildMainPreview(naming, a.currentDateField())
	col := colTextSub
	if warn {
		col = colWarningText
	}
	c.drawText("预览："+text, a.fonts.small, col, bar.inset(s(8), 0), dtLeft|dtVCenter|dtSingleLine|dtNoPrefix|dtEndEllipsis)
}

func (a *app) currentDateField() invoice.DateField {
	if a.dateIssue != 0 && isChecked(a.dateIssue) && !isChecked(a.dateTravel) {
		return invoice.DateFieldIssue
	}
	return invoice.DateFieldTravel
}

// namingConfigFromEdits 汇总主窗命名控件；控件尚未创建时返回安全默认值（经典命名）。
func (a *app) namingConfigFromEdits() processor.NamingConfig {
	reimb, _ := getWindowText(a.reimburserEdit)
	prefix, _ := getWindowText(a.prefixEdit)
	preset := presetFromIndex(comboGetCurSel(a.presetCombo))
	return namingConfigFromParts(preset, prefix, reimb, processor.NormalizeFieldOrder(a.namingFields))
}

// openCustomFields 打开「自定义命名字段」模态弹窗；确定后自动切换为自定义档位。
func (a *app) openCustomFields(hwnd syscall.Handle) {
	naming := a.namingConfigFromEdits()
	if naming.Preset != processor.NamingCustom {
		naming.Preset = processor.NamingCustom
	}
	openCustomFieldsWindow(hwnd, naming, a.currentDateField(), func(order []string) {
		a.namingFields = processor.NormalizeFieldOrder(order)
		comboSetCurSel(a.presetCombo, presetIndex(string(processor.NamingCustom)))
		if a.hwnd != 0 {
			invalidateRect(a.hwnd, nil)
			a.trySaveSettingsFromEdits(a.hwnd)
		}
	})
}

// paintStatusBar 底部 30px 浅底状态条：左状态图标 + 文案，右进度条 / 百分比。
func (a *app) paintStatusBar(c *uiCanvas, m mainRects) {
	s := func(v int32) int32 { return scalePx(v, a.dpi) }
	bar := m.statusBar
	c.fillRect(bar.left, bar.top, bar.width(), bar.height(), colSubtle)
	c.fillRect(bar.left, bar.top, bar.width(), max32(1, s(1)), colBorder)
	cy := bar.top + bar.height()/2

	iconR := s(7)
	iconCX := m.contentX + iconR + s(2)
	iconCol := colTextMuted
	glyph := ""
	switch a.status.kind {
	case stScanning, stProcessing:
		iconCol = colPrimary
	case stSuccess:
		iconCol = colSuccess
		glyph = "✓"
	case stPartial:
		iconCol = colWarning
		glyph = "!"
	case stFailed:
		iconCol = colError
		glyph = "×"
	}
	c.fillCircle(iconCX, cy, iconR, iconCol)
	if glyph != "" {
		gr := rectOf(iconCX-iconR, cy-iconR-s(1), 2*iconR, 2*iconR)
		c.drawText(glyph, a.fonts.symbol, colCard, gr, dtCenter|dtVCenter|dtSingleLine|dtNoPrefix)
	}

	textLeft := iconCX + iconR + s(8)
	textRight := m.contentX + m.contentW
	rightEdge := textRight
	showProgress := a.status.kind != stIdle && a.status.kind != stFailed
	if showProgress {
		pctW := s(40)
		trackW := s(132)
		trackH := s(6)
		pad := s(10)
		percentW := int32(0)
		if a.status.kind != stScanning {
			percentW = pctW + s(8)
		}
		trackX := textRight - percentW - trackW
		trackY := cy - trackH/2
		c.fillRoundRect(trackX, trackY, trackW, trackH, trackH/2, colBorder)
		switch a.status.kind {
		case stScanning:
			// 不确定进度：往返跑马灯段
			segW := trackW / 3
			span := trackW - segW
			phase := int32(a.status.anim % 40)
			pos := int32(0)
			if phase <= 20 {
				pos = phase * span / 20
			} else {
				pos = (40 - phase) * span / 20
			}
			c.fillRoundRect(trackX+pos, trackY, segW, trackH, trackH/2, colPrimary)
		case stProcessing:
			frac := 0.0
			if a.status.total > 0 {
				frac = float64(a.status.done) / float64(a.status.total)
			}
			a.paintProgressFill(c, trackX, trackY, trackW, trackH, frac, colPrimary)
		case stSuccess:
			a.paintProgressFill(c, trackX, trackY, trackW, trackH, 1, colSuccess)
		case stPartial:
			a.paintProgressFill(c, trackX, trackY, trackW, trackH, 1, colWarning)
		}
		if percentW > 0 {
			pctText := "100%"
			if a.status.kind == stProcessing {
				pct := 0
				if a.status.total > 0 {
					pct = a.status.done * 100 / a.status.total
					if pct > 100 {
						pct = 100
					}
				}
				pctText = fmt.Sprintf("%d%%", pct)
			}
			c.drawText(pctText, a.fonts.small, colTextSub, rectOf(trackX+trackW+s(8), bar.top, pctW, bar.height()), dtRight|dtVCenter|dtSingleLine|dtNoPrefix)
		}
		rightEdge = trackX - pad
	}
	if rightEdge > textLeft {
		c.drawText(a.status.text, a.fonts.body, colTextSub, rectOf(textLeft, bar.top, rightEdge-textLeft, bar.height()), dtLeft|dtVCenter|dtSingleLine|dtNoPrefix|dtEndEllipsis)
	}
}

func (a *app) paintProgressFill(c *uiCanvas, x, y, w, h int32, frac float64, col rgbColor) {
	if frac <= 0 {
		return
	}
	if frac > 1 {
		frac = 1
	}
	fw := int32(float64(w) * frac)
	if fw <= 0 {
		return
	}
	if fw < h {
		fw = h
	}
	c.fillRoundRect(x, y, fw, h, h/2, col)
}

// ---- WM_CTLCOLOR ----

func (a *app) ctlColor(msg uint32, hdc, ctrlHwnd uintptr) uintptr {
	h := syscall.Handle(ctrlHwnd)
	switch msg {
	case wmCtlColorEdit:
		setHdcColors(hdc, colText, colCard)
		return uintptr(a.brushes.card)
	case wmCtlColorStatic:
		if h == a.logEdit {
			fg := colTextSub
			if a.logHint {
				fg = colTextMuted
			}
			setHdcColors(hdc, fg, colSubtle)
			return uintptr(a.brushes.subtle)
		}
		if h == a.inputEdit || h == a.outputEdit || h == a.reimburserEdit || h == a.prefixEdit {
			// 禁用后的 Edit 走 WM_CTLCOLORSTATIC；四个输入框统一用画布底色，
			// 避免处理中「灰框白底」不一致。
			bg := colCard
			fg := colText
			if !isWindowEnabled(h) {
				bg = colDisabledBg
				fg = colTextMuted
			}
			setHdcColors(hdc, fg, bg)
			if bg == colDisabledBg {
				return uintptr(a.brushes.disabled)
			}
			return uintptr(a.brushes.card)
		}
		if isWindowEnabled(h) {
			setHdcColors(hdc, colText, colCard)
		} else {
			setHdcColors(hdc, colTextMuted, colCard)
		}
		return uintptr(a.brushes.card)
	case wmCtlColorBtn:
		setHdcColors(hdc, colText, colCard)
		return uintptr(a.brushes.card)
	}
	return uintptr(a.brushes.card)
}

// ---- 初始值 / 命令 / 输出目录自动建议 ----

func (a *app) applyInitialPaths() {
	if strings.TrimSpace(a.startInputDir) != "" {
		a.suppressOutputChange = true
		setWindowText(a.inputEdit, a.startInputDir)
		a.suppressOutputChange = false
	}
	if strings.TrimSpace(a.startOutputDir) != "" {
		a.suppressOutputChange = true
		setWindowText(a.outputEdit, a.startOutputDir)
		a.suppressOutputChange = false
	}
	if a.startGroupByKind {
		sendMessage(a.groupByKind, bmSetCheck, bstChecked, 0)
	}
	if a.startDateField == "issue" {
		sendMessage(a.dateTravel, bmSetCheck, 0, 0)
		sendMessage(a.dateIssue, bmSetCheck, bstChecked, 0)
	}
	setWindowText(a.reimburserEdit, a.startReimburser)
	setWindowText(a.prefixEdit, a.startPrefix)
	comboSetCurSel(a.presetCombo, presetIndex(a.startNamingPreset))
}

// moveCombo 摆放下拉框：传入高度为展开列表高度，关闭态高度由字体决定，需垂直居中。
func moveCombo(h syscall.Handle, r rect, dropH int32) {
	if h == 0 {
		return
	}
	top := r.top
	if ih := int32(sendMessage(h, cbGetItemHeight, 0xFFFFFFFF, 0)); ih > 0 && ih < r.height() {
		top = r.top + (r.height()-ih)/2
	}
	procMoveWindow.Call(uintptr(h), uintptr(r.left), uintptr(top), uintptr(r.width()), uintptr(dropH), 1)
}

func (a *app) onCommand(hwnd syscall.Handle, wParam uintptr) {
	switch loword(wParam) {
	case idInputBrowse:
		if dir, ok := browseForFolder(hwnd, "选择票据所在文件夹"); ok {
			setWindowText(a.inputEdit, dir)
			a.autoFillOutputDir(dir)
			a.trySaveSettingsFromEdits(hwnd)
		}
	case idOutputBrowse:
		if dir, ok := browseForFolder(hwnd, "选择整理后的输出文件夹"); ok {
			setWindowText(a.outputEdit, dir)
			a.outputUserPicked = true
			a.trySaveSettingsFromEdits(hwnd)
		}
	case idStartButton:
		a.startProcessing(hwnd)
	case idCustomFieldsBtn:
		a.openCustomFields(hwnd)
	case idAboutButton:
		openAboutWindow(hwnd)
	default:
		return
	}
}

// autoFillOutputDir 在选择输入目录后给出「<输入目录>\已整理_报销票据」默认输出。
// 只覆盖空值、旧版默认 output 目录或本程序之前自动填入的路径，避免冲掉用户手选目录。
func (a *app) autoFillOutputDir(inputDir string) {
	current, _ := getWindowText(a.outputEdit)
	suggested, ok := suggestOutputDir(inputDir, current, a.lastAutoOutput, a.defaultOutputPath, a.outputUserPicked)
	if !ok {
		return
	}
	a.suppressOutputChange = true
	setWindowText(a.outputEdit, suggested)
	a.suppressOutputChange = false
	a.lastAutoOutput = suggested
	a.outputUserPicked = false
}

// suggestOutputDir 决定选完输入目录后是否用「<输入目录>\已整理_报销票据」覆盖输出框：
// 用户手选过输出目录时不动；当前值仍是自动值（空/上次自动/旧默认 output）时才覆盖。
func suggestOutputDir(inputDir, currentOutput, lastAutoOutput, defaultOutputPath string, userPicked bool) (string, bool) {
	inputDir = strings.TrimSpace(inputDir)
	if inputDir == "" || userPicked {
		return "", false
	}
	if !isAutoLikeOutput(strings.TrimSpace(currentOutput), lastAutoOutput, defaultOutputPath) {
		return "", false
	}
	return filepath.Join(inputDir, autoOutputDirName), true
}

// isAutoLikeOutput 判断当前输出目录是否仍是「自动值」：
// 空值、上一次自动填入的路径、旧默认的 exe 同目录 output，或自动目录名「已整理_报销票据」。
func isAutoLikeOutput(current, lastAutoOutput, defaultOutputPath string) bool {
	cur := normalizeDirPath(current)
	if cur == "" {
		return true
	}
	if last := normalizeDirPath(lastAutoOutput); last != "" && strings.EqualFold(cur, last) {
		return true
	}
	if def := normalizeDirPath(defaultOutputPath); def != "" && strings.EqualFold(cur, def) {
		return true
	}
	base := filepath.Base(cur)
	return strings.EqualFold(base, autoOutputDirName)
}

func normalizeDirPath(p string) string {
	p = strings.TrimSpace(p)
	if p == "" {
		return ""
	}
	return filepath.Clean(p)
}

// ---- 处理流程与状态机 ----

func (a *app) showLogPlaceholder() {
	a.logHint = true
	setWindowText(a.logEdit, logPlaceholderText)
	sendMessage(a.logEdit, emSetSel, 0, 0)
	invalidateRect(a.logEdit, nil)
}

func (a *app) startProcessing(hwnd syscall.Handle) {
	if a.worker != nil {
		return
	}

	cfg, err := a.buildConfigFromEdits()
	if err != nil {
		return
	}
	if err := a.ensureDirsForRun(hwnd, cfg); err != nil {
		title, body := friendlyDirError(err)
		showErrorBox(title, body)
		return
	}
	a.lastOutputDir = cfg.OutputDir
	a.saveSettingsFromConfig(cfg)

	clearLog(a.logEdit)
	a.logHint = false
	invalidateRect(a.logEdit, nil)
	disableControls(a, true)
	setWindowText(a.startButton, "处理中…")
	a.status = statusState{kind: stScanning, text: "正在扫描票据文件…"}
	invalidateRect(hwnd, nil)

	w := &worker{
		logCh:      make(chan string, logBufferSize),
		doneCh:     make(chan workerDone, 1),
		progressCh: make(chan processor.Progress, 1),
	}
	a.worker = w

	setTimer(hwnd, timerID, uiPollIntervalMs)
	go runWorker(cfg, w)
}

func (a *app) onTimer(hwnd syscall.Handle) {
	if a.worker == nil {
		return
	}
	drainLog(a.logEdit, a.worker.logCh)
	progressed := a.drainProgress()

	select {
	case done := <-a.worker.doneCh:
		killTimer(hwnd, timerID)
		drainLog(a.logEdit, a.worker.logCh)
		a.drainProgress()
		a.worker = nil
		disableControls(a, false)
		setWindowText(a.startButton, "开始整理")
		a.finishRun(hwnd, done)
	default:
		if a.status.kind == stScanning {
			a.status.anim++
			invalidateRect(hwnd, &a.rc.statusBar)
		} else if progressed {
			invalidateRect(hwnd, &a.rc.statusBar)
		}
	}
}

func (a *app) drainProgress() bool {
	if a.worker == nil {
		return false
	}
	got := false
	for {
		select {
		case p := <-a.worker.progressCh:
			a.applyProgress(p)
			got = true
		default:
			return got
		}
	}
}

func (a *app) applyProgress(p processor.Progress) {
	switch p.Phase {
	case processor.PhaseScanning:
		a.status.kind = stScanning
		a.status.total = p.Total
		a.status.text = "正在扫描票据文件…"
	case processor.PhaseProcessing:
		a.status.kind = stProcessing
		a.status.total = p.Total
		a.status.done = p.Done
		a.status.text = fmt.Sprintf("正在整理票据… 已完成 %d/%d", p.Done, p.Total)
	}
}

func (a *app) finishRun(hwnd syscall.Handle, done workerDone) {
	if done.err != nil {
		title, body, short := friendlyRunError(done.err)
		a.status = statusState{kind: stFailed, text: "整理失败：" + short}
		invalidateRect(hwnd, nil)
		showErrorBox(title, body)
		return
	}
	sum := done.sum
	switch {
	case sum.Failed > 0:
		a.status = statusState{kind: stPartial, text: fmt.Sprintf("部分完成：成功 %d 张 · 跳过 %d 张 · 失败 %d 张（详见日志）", sum.Succeeded, sum.Skipped, sum.Failed)}
	case sum.Found == 0:
		a.status = statusState{kind: stPartial, text: "未发现可处理的票据：请确认输入目录是否正确"}
	default:
		a.status = statusState{kind: stSuccess, text: fmt.Sprintf("整理完成：成功 %d 张 · 跳过重复 %d 张", sum.Succeeded, sum.Skipped)}
	}
	invalidateRect(hwnd, nil)
	showDoneDialog(hwnd, sum, a.lastOutputDir)
}

// ---- 人为可读的错误提示（发生了什么 + 怎么解决）----

func friendlyConfigError(err error) (string, string) {
	msg := err.Error()
	switch {
	case strings.Contains(msg, "输入目录为空"):
		return "还没有选择输入目录", "请点击输入目录右侧的「浏览…」选择票据所在的文件夹，或直接在输入框中粘贴文件夹路径，然后点击「开始整理」。"
	case strings.Contains(msg, "输出目录为空"):
		return "还没有选择输出目录", "请先选择输入目录（会自动填入输出目录），或直接点击输出目录右侧的「浏览…」手动指定一个用于存放整理结果的文件夹。"
	case strings.Contains(msg, "输出目录不能与输入目录相同"):
		return "输出目录不能和输入目录相同", "请为输出目录选择另一个文件夹；或者清空输出目录，选择输入目录后程序会自动填入「" + autoOutputDirName + "」。"
	case strings.Contains(msg, "输入目录无效") || strings.Contains(msg, "输出目录无效"):
		return "文件夹路径无效", "请检查路径是否正确（是否包含非法字符），或重新点击「浏览…」选择文件夹。\n\n详细信息：" + msg
	default:
		return "参数需要调整", "请检查输入目录和输出目录后重试。\n\n详细信息：" + msg
	}
}

func friendlyDirError(err error) (string, string) {
	msg := err.Error()
	low := strings.ToLower(msg)
	switch {
	case strings.Contains(msg, "不是文件夹"):
		return "选择的位置不是文件夹", "请重新选择文件夹：\n" + msg
	case strings.Contains(msg, "不存在"):
		return "文件夹不存在", "这个文件夹可能已被移动或删除。请重新点击「浏览…」选择现有文件夹，或确认是否创建该文件夹后重试。\n\n详细信息：" + msg
	case strings.Contains(low, "access is denied") || strings.Contains(low, "permission denied") || strings.Contains(msg, "拒绝访问"):
		return "没有权限访问该文件夹", "请换一个当前用户可写入的文件夹（例如「文档」或桌面），或检查该文件夹是否被安全软件/其他程序占用后重试。\n\n详细信息：" + msg
	default:
		return "无法使用该文件夹", "请确认文件夹存在且可读写，或换一个文件夹后重试。\n\n详细信息：" + msg
	}
}

func friendlyRunError(err error) (title, body, short string) {
	msg := err.Error()
	low := strings.ToLower(msg)
	switch {
	case strings.Contains(msg, "输出目录不能与输入目录相同"):
		return "输出目录不能和输入目录相同", "请为输出目录选择另一个文件夹；或者清空输出目录，让程序自动使用「" + autoOutputDirName + "」。\n\n（发生了什么：输入目录与输出目录指向了同一个文件夹，整理结果会覆盖原文件，因此已停止。）", "输出目录与输入目录相同"
	case strings.Contains(low, "access is denied") || strings.Contains(msg, "拒绝访问"):
		return "没有权限写入输出目录", "程序无法写入输出目录：可能有文件正被其他程序（如 Excel、WPS、PDF 阅读器）占用，或该文件夹受保护。\n\n请关闭占用文件的程序后重试，或换一个可写入的输出文件夹。\n\n详细信息：" + msg, "输出目录不可写或文件被占用"
	case strings.Contains(low, "mkdir") || strings.Contains(msg, "创建输出目录") || strings.Contains(msg, "输出目录"):
		return "无法准备输出目录", "请确认输出目录的路径存在且可写入，然后重试；也可以点击「浏览…」换一个文件夹。\n\n详细信息：" + msg, "无法创建或写入输出目录"
	default:
		return "整理没有完成", "处理过程中出现了问题，请查看主窗口日志中的 ERR 行了解详情，修正后重新点击「开始整理」。\n\n详细信息：" + msg, "处理过程出错（详见日志）"
	}
}

func validateRequiredText(value string, field string) error {
	if strings.TrimSpace(value) == "" {
		return errors.New(field + "为空")
	}
	return nil
}

func (a *app) handleFirstRun(hwnd syscall.Handle) error {
	if !a.firstRun {
		return nil
	}
	a.firstRun = false

	if err := promptCreateMissingDefaultDirs(hwnd, a.startInputDir, a.startOutputDir); err != nil {
		return err
	}
	if err := saveSettingsAtomic(a.settingsPath, settingsV1{
		InputDir:     a.startInputDir,
		OutputDir:    a.startOutputDir,
		GroupByKind:  a.startGroupByKind,
		DateField:    a.startDateField,
		NamingPreset: a.startNamingPreset,
		Prefix:       a.startPrefix,
		Reimburser:   a.startReimburser,
		FieldOrder:   a.startFieldOrder,
	}); err != nil {
		showErrorBox("保存设置失败", "无法保存设置文件：\n"+a.settingsPath+"\n\n请确认程序所在文件夹可写，或把程序移动到有写入权限的文件夹后重试。\n\n详细信息："+err.Error())
	}
	return nil
}

func (a *app) buildConfigFromEdits() (processor.Config, error) {
	inputDir, err := getWindowText(a.inputEdit)
	if err != nil {
		showErrorBox("读取输入目录失败", "无法读取输入框内容，请重新打开程序后再试。\n\n详细信息："+err.Error())
		return processor.Config{}, err
	}
	outputDir, err := getWindowText(a.outputEdit)
	if err != nil {
		showErrorBox("读取输出目录失败", "无法读取输入框内容，请重新打开程序后再试。\n\n详细信息："+err.Error())
		return processor.Config{}, err
	}
	cfg, err := buildConfig(inputDir, outputDir, isChecked(a.dateTravel), isChecked(a.groupByKind), a.namingConfigFromEdits())
	if err != nil {
		title, body := friendlyConfigError(err)
		showErrorBox(title, body)
		return processor.Config{}, err
	}
	return cfg, nil
}

func (a *app) ensureDirsForRun(hwnd syscall.Handle, cfg processor.Config) error {
	if err := ensureDirExistsOrPromptCreate(hwnd, "输入目录", cfg.InputDir); err != nil {
		return err
	}
	return ensureDirExistsOrPromptCreate(hwnd, "输出目录", cfg.OutputDir)
}

func (a *app) settingsFromConfig(cfg processor.Config) settingsV1 {
	return settingsV1{
		InputDir:     cfg.InputDir,
		OutputDir:    cfg.OutputDir,
		GroupByKind:  cfg.GroupByKind,
		DateField:    cfg.DateField.String(),
		NamingPreset: string(cfg.Naming.Preset),
		Prefix:       cfg.Naming.Prefix,
		Reimburser:   cfg.Naming.Reimburser,
		FieldOrder:   cfg.Naming.FieldOrder,
	}
}

func (a *app) saveSettingsFromConfig(cfg processor.Config) {
	if err := saveSettingsAtomic(a.settingsPath, a.settingsFromConfig(cfg)); err != nil {
		showErrorBox("保存设置失败", "本次设置未能保存（不影响本次整理）：\n"+a.settingsPath+"\n\n请确认程序所在文件夹可写。\n\n详细信息："+err.Error())
	}
}

func (a *app) trySaveSettingsFromEdits(hwnd syscall.Handle) {
	a.saveSettingsFromEdits(hwnd, true)
}

// saveSettingsFromEditsQuiet 用于关窗收尾：静默保存当前命名/目录设置，失败不弹窗阻断退出。
func (a *app) saveSettingsFromEditsQuiet() {
	a.saveSettingsFromEdits(0, false)
}

func (a *app) saveSettingsFromEdits(hwnd syscall.Handle, notify bool) {
	inputDir, err := getWindowText(a.inputEdit)
	if err != nil {
		return
	}
	outputDir, err := getWindowText(a.outputEdit)
	if err != nil {
		return
	}
	if strings.TrimSpace(inputDir) == "" || strings.TrimSpace(outputDir) == "" {
		return
	}

	cfg, err := buildConfig(inputDir, outputDir, isChecked(a.dateTravel), isChecked(a.groupByKind), a.namingConfigFromEdits())
	if err != nil {
		return
	}
	if err := saveSettingsAtomic(a.settingsPath, a.settingsFromConfig(cfg)); err != nil && notify {
		showErrorBox("保存设置失败", "本次设置未能保存（不影响本次整理）：\n"+a.settingsPath+"\n\n请确认程序所在文件夹可写。\n\n详细信息："+err.Error())
	}
}

// handleMainMessage 处理主窗口新增消息（由 wndProc 分发）。
func (a *app) handleMainMessage(hwnd syscall.Handle, msg uint32, wParam, lParam uintptr) uintptr {
	switch msg {
	case wmPaint:
		a.onPaint()
		return 0
	case wmPrintClient:
		a.onPrintClient(wParam)
		return 0
	case wmEraseBkgnd:
		return 1
	case wmDrawItem:
		return handleDrawItem(lParam)
	case wmSize:
		a.layout()
		return 0
	case wmGetMinMaxInfo:
		mmi := (*minMaxInfo)(ptrFromUintptr(lParam))
		if mmi != nil {
			dpi := a.dpi
			if dpi == 0 {
				dpi = windowDPI(hwnd)
			}
			w, h := adjustedWindowSize(scalePx(uiMinW, dpi), scalePx(uiMinH, dpi), mainWindowStyle)
			mmi.ptMinTrackSize = point{x: w, y: h}
		}
		return 0
	case wmDPICHanged:
		a.onDpiChanged(wParam, lParam)
		return 0
	case wmCtlColorBtn, wmCtlColorEdit, wmCtlColorStatic:
		return a.ctlColor(msg, wParam, lParam)
	case wmLButtonDown:
		a.onMainLeftDown(lParam)
		return 0
	}
	return defWindowProc(hwnd, msg, wParam, lParam)
}

func (a *app) onDpiChanged(wParam, lParam uintptr) {
	newDPI := int32(loword(wParam))
	if v := forcedDPI(); v > 0 {
		newDPI = v
	}
	if newDPI <= 0 {
		newDPI = dpiBase
	}
	if r := (*rect)(ptrFromUintptr(lParam)); r != nil {
		procMoveWindow.Call(uintptr(a.hwnd), uintptr(r.left), uintptr(r.top), uintptr(r.right-r.left), uintptr(r.bottom-r.top), 1)
	}
	a.applyDPI(newDPI)
	rc := getClientRect(a.hwnd)
	if rc.width() < scalePx(uiMinW, newDPI) || rc.height() < scalePx(uiMinH, newDPI) {
		setClientWindowSize(a.hwnd, scalePx(uiDefaultW, newDPI), scalePx(uiDefaultH, newDPI))
	}
	a.layout()
}

func (a *app) onMainLeftDown(lParam uintptr) {
	x := int32(int16(loword(lParam)))
	y := int32(int16(hiword(lParam)))
	switch {
	case a.rc.inputFrame.contains(x, y):
		procSetFocus.Call(uintptr(a.inputEdit))
	case a.rc.outputFrame.contains(x, y):
		procSetFocus.Call(uintptr(a.outputEdit))
	case a.rc.reimburserFrame.contains(x, y):
		procSetFocus.Call(uintptr(a.reimburserEdit))
	case a.rc.prefixFrame.contains(x, y):
		procSetFocus.Call(uintptr(a.prefixEdit))
	}
}
