//go:build windows

package gui

import (
	"TrainTicketsTool/docs/sponsor"
	"syscall"
	"unsafe"
)

const (
	aboutWindowClass = "InvoiceGuiAboutWindow"
	aboutWindowTitle = "关于与支持"

	// 尺寸（逻辑像素 @96 DPI）：宽 480，居中单列；二维码卡 184×208（内边距 12 + 码 160×160 + 标签）。
	aboutClientW int32 = 480
	aboutPadX    int32 = 48 // 内容列左右边距（= (480-384)/2，与二维码行对齐）
	aboutPadTop  int32 = 24
	aboutPadBot  int32 = 24

	aboutQRSize    int32 = 160
	aboutCardPad   int32 = 12
	aboutCardW     int32 = 184
	aboutCardGap   int32 = 16
	aboutCardH     int32 = 208
	aboutDegradeH  int32 = 96
	aboutRowW      int32 = 384 // 2*184 + 16
	aboutTitleRowH int32 = 24
	aboutStarW     int32 = 224
	aboutStarH     int32 = 36
	aboutBtnH      int32 = 32
	aboutHomeW     int32 = 104
	aboutCloseW    int32 = 88

	idAboutStar  = 2001
	idAboutHome  = 2002
	idAboutClose = 2003
)

type sponsorDef struct {
	name    string
	caption string
}

type aboutSlot struct {
	name    string
	caption string
	data    []byte
	bmp     syscall.Handle
}

type aboutRects struct {
	title     rect
	intro     rect
	license   rect
	star      rect
	qrCards   [2]rect
	qrImgs    [2]rect
	qrCaption [2]rect
	degrade   rect
	home      rect
	closeBtn  rect
}

type aboutState struct {
	owner syscall.Handle
	hwnd  syscall.Handle
	dpi   int32

	fonts   uiFonts
	brushes uiBrushes

	slots []aboutSlot

	iconBig   syscall.Handle
	iconSmall syscall.Handle
	closed    bool

	star, home, closeBtn syscall.Handle
	rc                   aboutRects
}

var (
	aboutWndProcPtr  = syscall.NewCallback(aboutWndProc)
	aboutClassReady  bool
	activeAboutState *aboutState
)

func aboutSponsorDefs() []sponsorDef {
	return []sponsorDef{
		{sponsor.AliPayFile, "支付宝"},
	}
}

func (st *aboutState) presentCount() int {
	n := 0
	for _, s := range st.slots {
		if s.bmp != 0 {
			n++
		}
	}
	return n
}

// loadSponsorSlots 读取打赏码 PNG 并按当前 DPI 解码成 160×160（逻辑）位图；
// 缺图或损坏的槽位保持 bmp=0，由绘制层降级为虚线占位框，不裂图、不留大空白。
func (st *aboutState) loadSponsorSlots() {
	for _, s := range st.slots {
		deleteGdiObject(s.bmp)
	}
	pixels := scalePx(aboutQRSize, st.dpi)
	slots := make([]aboutSlot, 0, 2)
	for _, d := range aboutSponsorDefs() {
		slot := aboutSlot{name: d.name, caption: d.caption}
		if data, err := sponsor.Read(d.name); err == nil && len(data) > 0 {
			slot.data = data
			if bmp, err := pngToHBITMAP(data, pixels); err == nil {
				slot.bmp = bmp
			}
		}
		slots = append(slots, slot)
	}
	st.slots = slots
}

// computeAboutLayout 计算关于窗布局（纯函数）：返回各区域与客户区高度。
func computeAboutLayout(dpi int32, presentCount int) (aboutRects, int32) {
	s := func(v int32) int32 { return scalePx(v, dpi) }
	var r aboutRects
	cw := s(aboutClientW)
	x := s(aboutPadX)
	colW := cw - 2*x
	y := s(aboutPadTop)

	r.title = rectOf(x, y, colW, s(aboutTitleRowH))
	y += s(aboutTitleRowH) + s(6)
	r.intro = rectOf(x, y, colW, s(18))
	y += s(18) + s(4)
	r.license = rectOf(x, y, colW, s(16))
	y += s(16) + s(16)
	r.star = rectOf((cw-s(aboutStarW))/2, y, s(aboutStarW), s(aboutStarH))
	y += s(aboutStarH) + s(20)

	rowX := (cw - s(aboutRowW)) / 2
	if presentCount <= 0 {
		r.degrade = rectOf(rowX, y, s(aboutRowW), s(aboutDegradeH))
		y += s(aboutDegradeH)
	} else {
		n := presentCount
		if n > 2 {
			n = 2
		}
		cardRowW := int32(n)*s(aboutCardW) + int32(n-1)*s(aboutCardGap)
		startX := (cw - cardRowW) / 2
		for i := 0; i < n; i++ {
			card := rectOf(startX+int32(i)*(s(aboutCardW)+s(aboutCardGap)), y, s(aboutCardW), s(aboutCardH))
			r.qrCards[i] = card
			r.qrImgs[i] = rectOf(card.left+s(aboutCardPad), card.top+s(aboutCardPad), s(aboutQRSize), s(aboutQRSize))
			r.qrCaption[i] = rectOf(card.left, card.top+s(aboutCardPad)+s(aboutQRSize)+s(8), s(aboutCardW), s(16))
		}
		y += s(aboutCardH)
	}
	y += s(20)
	r.home = rectOf(rowX, y, s(aboutHomeW), s(aboutBtnH))
	r.closeBtn = rectOf(rowX+s(aboutRowW)-s(aboutCloseW), y, s(aboutCloseW), s(aboutBtnH))
	y += s(aboutBtnH) + s(aboutPadBot)
	return r, y
}

// openAboutWindow 打开「关于与支持」小窗；主窗口在关闭前不可操作。
func openAboutWindow(owner syscall.Handle) {
	if activeAboutState != nil {
		setForegroundWindow(activeAboutState.hwnd)
		return
	}

	hInstance := getModuleHandle()
	className := syscall.StringToUTF16Ptr(aboutWindowClass)
	if !aboutClassReady {
		if err := registerWindowClass(className, hInstance, aboutWndProcPtr); err != nil {
			showErrorBox("无法打开关于窗口", "注册窗口类失败，请重新启动程序后再试。\n\n详细信息："+err.Error())
			return
		}
		aboutClassReady = true
	}

	st := &aboutState{owner: owner, dpi: systemUiDPI()}
	st.loadSponsorSlots()
	_, clientH := computeAboutLayout(st.dpi, st.presentCount())
	hwnd, err := createOwnedDialog(className, aboutWindowTitle, dialogWindowStyle, owner, scalePx(aboutClientW, st.dpi), clientH, unsafe.Pointer(st))
	if err != nil {
		st.cleanup()
		showErrorBox("无法打开关于窗口", "创建窗口失败，请重新启动程序后再试。\n\n详细信息："+err.Error())
		return
	}
	activeAboutState = st
	enableWindow(owner, false)
	showWindow(hwnd)
	updateWindow(hwnd)
	setForegroundWindow(hwnd)
	focusDlgItem(hwnd, idAboutStar)
}

func getAboutState(hwnd syscall.Handle) *aboutState {
	ptr := getWindowUserData(hwnd)
	if ptr == 0 {
		return nil
	}
	return (*aboutState)(ptrFromUintptr(ptr))
}

func aboutWndProc(hwnd syscall.Handle, msg uint32, wParam, lParam uintptr) uintptr {
	switch msg {
	case wmNCCreate:
		cs := (*createStruct)(ptrFromUintptr(lParam))
		st := (*aboutState)(cs.lpCreateParams)
		st.hwnd = hwnd
		setWindowUserData(hwnd, uintptr(cs.lpCreateParams))
		return defWindowProc(hwnd, msg, wParam, lParam)
	case wmCreate:
		if st := getAboutState(hwnd); st != nil {
			st.build()
		}
		return 0
	case wmPaint:
		if st := getAboutState(hwnd); st != nil {
			st.onPaint()
		}
		return 0
	case wmPrintClient:
		if st := getAboutState(hwnd); st != nil {
			st.paintTo(wParam)
		}
		return 0
	case wmEraseBkgnd:
		return 1
	case wmDrawItem:
		return handleDrawItem(lParam)
	case wmDPICHanged:
		if st := getAboutState(hwnd); st != nil {
			st.onDpiChanged(wParam, lParam)
		}
		return 0
	case dmGetDefID:
		return defIDResult(idAboutStar)
	case wmCommand:
		if st := getAboutState(hwnd); st != nil {
			st.onCommand(loword(wParam))
		}
		return 0
	case wmClose:
		if st := getAboutState(hwnd); st != nil {
			st.requestClose()
		} else {
			destroyWindow(hwnd)
		}
		return 0
	case wmDestroy:
		if st := getAboutState(hwnd); st != nil {
			st.cleanup()
			if activeAboutState == st {
				activeAboutState = nil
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

// requestClose 先恢复并激活 owner，再销毁弹窗，避免销毁瞬间焦点落到别的程序。
func (st *aboutState) requestClose() {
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

func (st *aboutState) build() {
	st.dpi = windowDPI(st.hwnd)
	st.iconBig, st.iconSmall = loadAppIcons(st.hwnd)
	st.fonts = createUiFonts(st.dpi)
	st.brushes = createUiBrushes()
	if len(st.slots) == 0 {
		st.loadSponsorSlots()
	}
	st.layoutChildren()
}

func (st *aboutState) layoutChildren() {
	rc, _ := computeAboutLayout(st.dpi, st.presentCount())
	st.rc = rc
	if st.star == 0 {
		st.star = createOwnerButton(st.hwnd, idAboutStar, "★ 前往 GitHub 点个 Star", btnPrimary, colCanvas, st.fonts.button, rc.star)
		st.home = createOwnerButton(st.hwnd, idAboutHome, "项目主页", btnSecondary, colCanvas, st.fonts.button, rc.home)
		st.closeBtn = createOwnerButton(st.hwnd, idAboutClose, "关闭", btnSecondary, colCanvas, st.fonts.button, rc.closeBtn)
		setTabOrder(st.star, st.home, st.closeBtn)
		return
	}
	move := func(h syscall.Handle, r rect) {
		if h != 0 {
			procMoveWindow.Call(uintptr(h), uintptr(r.left), uintptr(r.top), uintptr(r.width()), uintptr(r.height()), 1)
		}
	}
	move(st.star, rc.star)
	move(st.home, rc.home)
	move(st.closeBtn, rc.closeBtn)
}

func (st *aboutState) onDpiChanged(wParam, lParam uintptr) {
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
	st.loadSponsorSlots()
	st.layoutChildren()
	for h, spec := range liveButtons {
		if spec != nil && (h == st.star || h == st.home || h == st.closeBtn) {
			spec.font = st.fonts.button
		}
	}
	setControlFont(st.star, st.fonts.button)
	setControlFont(st.home, st.fonts.button)
	setControlFont(st.closeBtn, st.fonts.button)
	_, clientH := computeAboutLayout(newDPI, st.presentCount())
	resizeDialogClient(st.hwnd, scalePx(aboutClientW, newDPI), clientH, dialogWindowStyle, lParam)
	invalidateRect(st.hwnd, nil)
}

func (st *aboutState) onPaint() {
	var ps paintStruct
	hdc := beginPaint(st.hwnd, &ps)
	if hdc == 0 {
		return
	}
	st.paintTo(hdc)
	endPaint(st.hwnd, &ps)
}

func (st *aboutState) paintTo(hdc uintptr) {
	rc := getClientRect(st.hwnd)
	c := newCanvas(hdc, rc.width(), rc.height())
	if c == nil {
		return
	}
	st.paint(c)
	c.blitTo(hdc)
	c.destroy()
}

func (st *aboutState) paint(c *uiCanvas) {
	s := func(v int32) int32 { return scalePx(v, st.dpi) }
	r := st.rc
	c.fillRect(0, 0, c.w, c.h, colCanvas)

	// 顶部：产品名 + 版本号胶囊
	titleText := "报销票据整理器"
	verText := versionLabel()
	tw := measureTextWidth(st.fonts.title, titleText)
	pw := measureTextWidth(st.fonts.small, verText) + s(16)
	total := tw + s(10) + pw
	x0 := (int32(c.w) - total) / 2
	c.drawText(titleText, st.fonts.title, colText, rectOf(x0, r.title.top, tw+s(4), r.title.height()), dtLeft|dtVCenter|dtSingleLine|dtNoPrefix)
	pill := rectOf(x0+tw+s(10), r.title.top+(r.title.height()-s(20))/2, pw, s(20))
	c.fillRoundRect(pill.left, pill.top, pill.width(), pill.height(), s(10), colPrimarySoft)
	c.drawText(verText, st.fonts.small, colPrimary, pill, dtCenter|dtVCenter|dtSingleLine|dtNoPrefix)

	c.drawText("把 12306 火车票、数电票、滴滴行程单，一键重命名归档", st.fonts.body, colTextSub, r.intro, dtCenter|dtVCenter|dtSingleLine|dtNoPrefix)
	c.drawText("开源协议：MIT License · 纯本地离线 · 不收集任何数据", st.fonts.small, colTextSub, r.license, dtCenter|dtVCenter|dtSingleLine|dtNoPrefix)

	// 打赏码区：双码并排两张白卡；缺图降级为虚线框提示。
	if st.presentCount() == 0 {
		st.paintDashedBox(c, r.degrade, "二维码暂未配置，欢迎点击上方 Star 支持")
		return
	}
	for i := range st.slots {
		if i >= 2 {
			break
		}
		card := r.qrCards[i]
		if st.slots[i].bmp != 0 {
			c.strokeRoundRect(card.left, card.top, card.width(), card.height(), s(uiCardRadius), colCard, colBorder)
			blitBitmapAt(c.hdc, st.slots[i].bmp, r.qrImgs[i].left, r.qrImgs[i].top, r.qrImgs[i].width(), r.qrImgs[i].height())
			c.drawText(st.slots[i].caption, st.fonts.body, colTextSub, r.qrCaption[i], dtCenter|dtVCenter|dtSingleLine|dtNoPrefix)
		} else {
			st.paintDashedBox(c, card, "二维码暂未配置\r\n欢迎点击上方 Star 支持")
		}
	}
}

// paintDashedBox 绘制缺图降级的虚线占位框（白底 + 1px #CBD5E1 虚线 + 居中说明）。
func (st *aboutState) paintDashedBox(c *uiCanvas, box rect, text string) {
	s := func(v int32) int32 { return scalePx(v, st.dpi) }
	radius := s(uiFieldRadius)
	c.fillRoundRect(box.left, box.top, box.width(), box.height(), radius, colCard)
	pen, _, _ := procCreatePen.Call(psDash, 1, uintptr(colBorderHover.colorRef()))
	if pen != 0 {
		oldPen, _, _ := procSelectObject.Call(c.hdc, pen)
		oldBrush, _, _ := procSelectObject.Call(c.hdc, uintptr(getStockObjectHandle(nullBrush)))
		procRoundRect.Call(c.hdc, uintptr(box.left), uintptr(box.top), uintptr(box.right), uintptr(box.bottom), uintptr(radius*2), uintptr(radius*2))
		if oldPen != 0 {
			procSelectObject.Call(c.hdc, oldPen)
		}
		if oldBrush != 0 {
			procSelectObject.Call(c.hdc, oldBrush)
		}
		deleteGdiObject(syscall.Handle(pen))
	}
	tr := rectOf(box.left+s(12), box.top, box.width()-s(24), box.height())
	th := c.measureTextHeight(text, st.fonts.body, tr, dtCenter|dtWordBreak|dtNoPrefix)
	c.drawText(text, st.fonts.body, colTextSub, rectOf(tr.left, box.top+(box.height()-th)/2, tr.width(), th), dtCenter|dtWordBreak|dtNoPrefix)
}

func (st *aboutState) onCommand(id int) {
	switch id {
	case idAboutStar:
		if err := shellOpen(repoStarURL); err != nil {
			showErrorBoxOwner(st.hwnd, "无法打开浏览器", "未能启动默认浏览器打开项目主页，请手动在浏览器访问：\n"+repoStarURL+"\n\n详细信息："+err.Error())
		}
	case idAboutHome:
		if err := shellOpen(repoURL); err != nil {
			showErrorBoxOwner(st.hwnd, "无法打开浏览器", "未能启动默认浏览器打开项目主页，请手动在浏览器访问：\n"+repoURL+"\n\n详细信息："+err.Error())
		}
	case idAboutClose, idCancel:
		st.requestClose()
	}
}

func (st *aboutState) cleanup() {
	for _, s := range st.slots {
		deleteGdiObject(s.bmp)
	}
	st.slots = nil
	st.fonts.destroy()
	st.brushes.destroy()
	destroyAppIcons(st.iconBig, st.iconSmall)
	st.iconBig, st.iconSmall = 0, 0
}
