//go:build windows

package gui

import (
	"TrainTicketsTool/internal/processor"
	"fmt"
	"syscall"
	"unsafe"
)

const (
	doneWindowClass = "InvoiceGuiDoneWindow"
	doneWindowTitle = "整理完成"

	// 尺寸（逻辑像素 @96 DPI）：宽 480，与「关于与支持」同宽。
	doneClientW    int32 = 480
	donePadX       int32 = 24
	donePadTop     int32 = 24
	donePadBot     int32 = 24
	doneHeaderH    int32 = 56
	doneStatH      int32 = 64
	doneStatGap    int32 = 10
	donePathLabelH int32 = 16
	donePathH      int32 = 44
	doneOpenW      int32 = 148
	doneOpenH      int32 = 36
	doneCloseW     int32 = 88
	doneCloseH     int32 = 32
	doneGap        int32 = 16
	doneHintH      int32 = 18

	idDoneOpenDir = 2101
	idDoneClose   = 2102
)

type doneRects struct {
	contentW  int32
	iconCX    int32
	iconCY    int32
	title     rect
	subtitle  rect
	stats     [4]rect
	hint      rect
	pathLabel rect
	pathFrame rect
	pathEdit  rect
	openBtn   rect
	closeBtn  rect
}

type doneState struct {
	owner syscall.Handle
	hwnd  syscall.Handle
	dpi   int32

	fonts   uiFonts
	brushes uiBrushes

	sum       processor.Summary
	outputDir string

	iconBig   syscall.Handle
	iconSmall syscall.Handle
	closed    bool

	pathEdit syscall.Handle
	openBtn  syscall.Handle
	closeBtn syscall.Handle
	rc       doneRects
}

var (
	doneWndProcPtr  = syscall.NewCallback(doneWndProc)
	doneClassReady  bool
	activeDoneState *doneState
)

// computeDoneLayout 计算完成弹窗布局（纯函数）：顶部图标+标题，四格统计卡，输出目录框，右侧主/次按钮。
func computeDoneLayout(dpi int32, hasFailures bool) (doneRects, int32) {
	s := func(v int32) int32 { return scalePx(v, dpi) }
	var r doneRects
	cw := s(doneClientW)
	px := s(donePadX)
	colW := cw - 2*px
	r.contentW = cw

	y := s(donePadTop)
	headH := s(doneHeaderH)
	r.title = rectOf(px+s(44), y, colW-s(44), s(24))
	r.subtitle = rectOf(px+s(44), y+s(26), colW-s(44), s(18))
	r.iconCX = px + s(16)
	r.iconCY = y + headH/2
	y += headH + s(doneGap)

	gap := s(doneStatGap)
	tileW := (colW - 3*gap) / 4
	for i := 0; i < 4; i++ {
		w := tileW
		if i == 3 {
			w = colW - 3*(tileW+gap)
		}
		r.stats[i] = rectOf(px+int32(i)*(tileW+gap), y, w, s(doneStatH))
	}
	y += s(doneStatH) + s(doneGap)

	if hasFailures {
		r.hint = rectOf(px, y, colW, s(doneHintH))
		y += s(doneHintH) + s(8)
	}

	r.pathLabel = rectOf(px, y, colW, s(donePathLabelH))
	y += s(donePathLabelH) + s(6)
	r.pathFrame = rectOf(px, y, colW, s(donePathH))
	r.pathEdit = r.pathFrame.inset(s(8), s(6))
	y += s(donePathH) + s(doneGap)

	r.openBtn = rectOf(px, y, s(doneOpenW), s(doneOpenH))
	r.closeBtn = rectOf(px+colW-s(doneCloseW), y+(s(doneOpenH)-s(doneCloseH))/2, s(doneCloseW), s(doneCloseH))
	y += s(doneOpenH) + s(donePadBot)
	return r, y
}

// showDoneDialog 显示整理完成弹窗：汇总 + 「打开输出目录」+「关闭」。
func showDoneDialog(owner syscall.Handle, sum processor.Summary, outputDir string) {
	if activeDoneState != nil {
		setForegroundWindow(activeDoneState.hwnd)
		return
	}

	hInstance := getModuleHandle()
	className := syscall.StringToUTF16Ptr(doneWindowClass)
	if !doneClassReady {
		if err := registerWindowClass(className, hInstance, doneWndProcPtr); err != nil {
			showErrorBox("无法显示完成窗口", "注册窗口类失败，请重新启动程序后再试。\n\n详细信息："+err.Error())
			return
		}
		doneClassReady = true
	}

	st := &doneState{owner: owner, sum: sum, outputDir: outputDir, dpi: systemUiDPI()}
	_, clientH := computeDoneLayout(st.dpi, sum.Failed > 0)
	hwnd, err := createOwnedDialog(className, doneWindowTitle, dialogWindowStyle, owner, scalePx(doneClientW, st.dpi), clientH, unsafe.Pointer(st))
	if err != nil {
		st.cleanup()
		showErrorBox("无法显示完成窗口", "创建窗口失败，请重新启动程序后再试。\n\n详细信息："+err.Error())
		return
	}
	activeDoneState = st
	enableWindow(owner, false)
	showWindow(hwnd)
	updateWindow(hwnd)
	setForegroundWindow(hwnd)
	focusDlgItem(hwnd, idDoneOpenDir)
}

func getDoneState(hwnd syscall.Handle) *doneState {
	ptr := getWindowUserData(hwnd)
	if ptr == 0 {
		return nil
	}
	return (*doneState)(ptrFromUintptr(ptr))
}

func doneWndProc(hwnd syscall.Handle, msg uint32, wParam, lParam uintptr) uintptr {
	switch msg {
	case wmNCCreate:
		cs := (*createStruct)(ptrFromUintptr(lParam))
		st := (*doneState)(cs.lpCreateParams)
		st.hwnd = hwnd
		setWindowUserData(hwnd, uintptr(cs.lpCreateParams))
		return defWindowProc(hwnd, msg, wParam, lParam)
	case wmCreate:
		if st := getDoneState(hwnd); st != nil {
			st.build()
		}
		return 0
	case wmPaint:
		if st := getDoneState(hwnd); st != nil {
			st.onPaint()
		}
		return 0
	case wmPrintClient:
		if st := getDoneState(hwnd); st != nil {
			st.paintTo(wParam)
		}
		return 0
	case wmEraseBkgnd:
		return 1
	case wmDrawItem:
		return handleDrawItem(lParam)
	case wmDPICHanged:
		if st := getDoneState(hwnd); st != nil {
			st.onDpiChanged(wParam, lParam)
		}
		return 0
	case wmCtlColorStatic, wmCtlColorEdit, wmCtlColorBtn:
		if st := getDoneState(hwnd); st != nil {
			return st.ctlColor(msg, wParam, lParam)
		}
		return 0
	case dmGetDefID:
		return defIDResult(idDoneOpenDir)
	case wmCommand:
		if st := getDoneState(hwnd); st != nil {
			st.onCommand(loword(wParam))
		}
		return 0
	case wmClose:
		if st := getDoneState(hwnd); st != nil {
			st.requestClose()
		} else {
			destroyWindow(hwnd)
		}
		return 0
	case wmDestroy:
		if st := getDoneState(hwnd); st != nil {
			st.cleanup()
			if activeDoneState == st {
				activeDoneState = nil
			}
			// 兜底：仅在非 requestClose 路径的异常销毁时恢复 owner，避免与新开窗口争焦点。
			if !st.closed && st.owner != 0 {
				enableWindow(st.owner, true)
				setForegroundWindow(st.owner)
			}
		}
		return 0
	default:
		return defWindowProc(hwnd, msg, wParam, lParam)
	}
}

func (st *doneState) build() {
	st.dpi = windowDPI(st.hwnd)
	st.iconBig, st.iconSmall = loadAppIcons(st.hwnd)
	st.fonts = createUiFonts(st.dpi)
	st.brushes = createUiBrushes()

	rc, _ := computeDoneLayout(st.dpi, st.sum.Failed > 0)
	st.rc = rc
	st.pathEdit = createReadOnlyMultilineEdit(st.hwnd, 0, st.outputDir, rc.pathEdit.left, rc.pathEdit.top, rc.pathEdit.width(), rc.pathEdit.height())
	setControlFont(st.pathEdit, st.fonts.mono)
	st.openBtn = createOwnerButton(st.hwnd, idDoneOpenDir, "打开输出目录", btnPrimary, colCanvas, st.fonts.button, rc.openBtn)
	st.closeBtn = createOwnerButton(st.hwnd, idDoneClose, "关闭", btnSecondary, colCanvas, st.fonts.button, rc.closeBtn)
	setTabOrder(st.openBtn, st.closeBtn, st.pathEdit)
}

func (st *doneState) layoutChildren() {
	rc, _ := computeDoneLayout(st.dpi, st.sum.Failed > 0)
	st.rc = rc
	move := func(h syscall.Handle, r rect) {
		if h != 0 {
			procMoveWindow.Call(uintptr(h), uintptr(r.left), uintptr(r.top), uintptr(r.width()), uintptr(r.height()), 1)
		}
	}
	move(st.pathEdit, rc.pathEdit)
	move(st.openBtn, rc.openBtn)
	move(st.closeBtn, rc.closeBtn)
}

func (st *doneState) onDpiChanged(wParam, lParam uintptr) {
	newDPI := int32(loword(wParam))
	if v := forcedDPI(); v > 0 {
		newDPI = v
	}
	if newDPI <= 0 {
		newDPI = dpiBase
	}
	if newDPI == st.dpi {
		return
	}
	st.dpi = newDPI
	st.fonts.destroy()
	st.fonts = createUiFonts(newDPI)
	setControlFont(st.pathEdit, st.fonts.mono)
	setButtonFont(st.openBtn, st.fonts.button)
	setButtonFont(st.closeBtn, st.fonts.button)
	st.layoutChildren()
	_, clientH := computeDoneLayout(newDPI, st.sum.Failed > 0)
	resizeDialogClient(st.hwnd, scalePx(doneClientW, newDPI), clientH, dialogWindowStyle, lParam)
	invalidateRect(st.hwnd, nil)
}

func (st *doneState) ctlColor(msg uint32, hdc, ctrlHwnd uintptr) uintptr {
	if msg == wmCtlColorStatic || msg == wmCtlColorEdit {
		setHdcColors(hdc, colText, colSubtle)
		return uintptr(st.brushes.subtle)
	}
	setHdcColors(hdc, colText, colCanvas)
	return uintptr(st.brushes.canvas)
}

func (st *doneState) onPaint() {
	var ps paintStruct
	hdc := beginPaint(st.hwnd, &ps)
	if hdc == 0 {
		return
	}
	st.paintTo(hdc)
	endPaint(st.hwnd, &ps)
}

func (st *doneState) paintTo(hdc uintptr) {
	rc := getClientRect(st.hwnd)
	c := newCanvas(hdc, rc.width(), rc.height())
	if c == nil {
		return
	}
	st.paint(c)
	c.blitTo(hdc)
	c.destroy()
}

func (st *doneState) paint(c *uiCanvas) {
	s := func(v int32) int32 { return scalePx(v, st.dpi) }
	r := st.rc
	c.fillRect(0, 0, c.w, c.h, colCanvas)

	// 顶部状态图标 + 标题 + 副标题
	title, subtitle, iconCol, glyph := doneHeaderTexts(st.sum)
	iconR := s(16)
	c.fillCircle(r.iconCX, r.iconCY, iconR, iconCol)
	c.drawText(glyph, st.fonts.symbol, colCard, rectOf(r.iconCX-iconR, r.iconCY-iconR-s(1), 2*iconR, 2*iconR), dtCenter|dtVCenter|dtSingleLine|dtNoPrefix)
	c.drawText(title, st.fonts.title, colText, r.title, dtLeft|dtVCenter|dtSingleLine|dtNoPrefix|dtEndEllipsis)
	c.drawText(subtitle, st.fonts.body, colTextSub, r.subtitle, dtLeft|dtVCenter|dtSingleLine|dtNoPrefix|dtEndEllipsis)

	// 四格统计
	labels := [4]string{"发现票据", "成功", "跳过重复", "失败"}
	values := [4]int{st.sum.Found, st.sum.Succeeded, st.sum.Skipped, st.sum.Failed}
	colors := [4]rgbColor{colText, colSuccessText, colTextSub, colTextSub}
	if st.sum.Failed > 0 {
		colors[3] = colError
	}
	if st.sum.Found == 0 {
		colors[1] = colTextSub
	}
	for i := 0; i < 4; i++ {
		tile := r.stats[i]
		c.strokeRoundRect(tile.left, tile.top, tile.width(), tile.height(), s(uiFieldRadius), colCard, colBorder)
		inner := tile.inset(s(12), 0)
		c.drawText(labels[i], st.fonts.small, colTextSub, rectOf(inner.left, tile.top+s(10), inner.width(), s(16)), dtLeft|dtVCenter|dtSingleLine|dtNoPrefix)
		valText := fmt.Sprintf("%d", values[i])
		if i == 0 {
			valText += " 张"
		}
		c.drawText(valText, st.fonts.title, colors[i], rectOf(inner.left, tile.top+s(28), inner.width(), s(26)), dtLeft|dtVCenter|dtSingleLine|dtNoPrefix)
	}

	if r.hint.width() > 0 {
		c.drawText("失败项未生成文件，可在主窗口日志中查看 ERR 原因。", st.fonts.small, colWarningText, r.hint, dtLeft|dtVCenter|dtSingleLine|dtNoPrefix|dtEndEllipsis)
	}

	// 输出目录
	c.drawText("输出目录", st.fonts.small, colTextSub, r.pathLabel, dtLeft|dtVCenter|dtSingleLine|dtNoPrefix)
	c.strokeRoundRect(r.pathFrame.left, r.pathFrame.top, r.pathFrame.width(), r.pathFrame.height(), s(uiFieldRadius), colSubtle, colBorder)
}

// doneHeaderTexts 根据整理结果选择弹窗标题、副标题、图标色与字形。
func doneHeaderTexts(sum processor.Summary) (title, subtitle string, iconCol rgbColor, glyph string) {
	switch {
	case sum.Found == 0:
		return "未发现可处理的票据", "请确认输入目录中是否有 PDF / XML / ZIP 格式的票据", colWarning, "!"
	case sum.Failed > 0:
		return "整理完成（部分失败）", fmt.Sprintf("有 %d 张票据未能处理，可在主窗口日志中查看原因", sum.Failed), colWarning, "!"
	default:
		return "整理完成", "全部票据已按规则重命名并归档", colSuccess, "✓"
	}
}

// requestClose 先恢复并激活 owner，再销毁弹窗，避免销毁瞬间焦点落到别的程序。
func (st *doneState) requestClose() {
	if st.closed {
		return
	}
	st.closed = true
	if st.owner != 0 {
		enableWindow(st.owner, true)
		setForegroundWindow(st.owner)
	}
	destroyWindow(st.hwnd)
}

func (st *doneState) onCommand(id int) {
	switch id {
	case idDoneOpenDir:
		if st.outputDir == "" {
			showErrorBoxOwner(st.hwnd, "无法打开输出目录", "输出目录为空，请回到主窗口重新设置输出目录。")
			return
		}
		if err := shellOpen(st.outputDir); err != nil {
			showErrorBoxOwner(st.hwnd, "无法打开输出目录", "未能启动文件资源管理器打开该文件夹，请手动前往：\n"+st.outputDir+"\n\n详细信息："+err.Error())
			return
		}
		st.requestClose()
	case idDoneClose, idCancel:
		st.requestClose()
	}
}

func (st *doneState) cleanup() {
	st.fonts.destroy()
	st.brushes.destroy()
	destroyAppIcons(st.iconBig, st.iconSmall)
	st.iconBig, st.iconSmall = 0, 0
}
