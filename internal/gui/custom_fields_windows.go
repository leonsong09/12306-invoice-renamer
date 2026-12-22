//go:build windows

package gui

import (
	"syscall"
	"unsafe"

	"TrainTicketsTool/internal/invoice"
	"TrainTicketsTool/internal/processor"
)

const (
	customFieldsWindowClass = "InvoiceGuiCustomFieldsWindow"
	customFieldsWindowTitle = "自定义命名字段"

	customFieldsClientW int32 = 420
	customFieldsClientH int32 = 360

	customFieldsPadX      int32 = 16
	customFieldsPadTop    int32 = 12
	customFieldsSubtitleH int32 = 16
	customFieldsRowH      int32 = 24
	customFieldsListW     int32 = 236
	customFieldsActionGap int32 = 8
	customFieldsActionH   int32 = 32
	customFieldsPreviewH  int32 = 16
	customFieldsBtnH      int32 = 32
	customFieldsBtnW      int32 = 96
	customFieldsCancelW   int32 = 80
	customFieldsNumRows   int32 = 9
	idCfOK                      = 2101
	idCfCancel                  = 2102
	idCfUp                      = 2103
	idCfDown                    = 2104
	idCfReset                   = 2105
	idCfFieldBase               = 2110
)

type customFieldsRects struct {
	subtitle rect
	list     [9]rect
	up       rect
	down     rect
	reset    rect
	previews [3]rect
	ok       rect
	cancel   rect
}

func computeCustomFieldsLayout(dpi int32) (customFieldsRects, int32) {
	s := func(v int32) int32 { return scalePx(v, dpi) }
	var r customFieldsRects
	pad := s(customFieldsPadX)
	cw := s(customFieldsClientW)
	ch := s(customFieldsClientH)

	y := s(customFieldsPadTop)
	r.subtitle = rectOf(pad, y, cw-2*pad, s(customFieldsSubtitleH))
	y += s(customFieldsSubtitleH) + s(6)

	for i := int32(0); i < customFieldsNumRows; i++ {
		r.list[i] = rectOf(pad, y+i*s(customFieldsRowH), s(customFieldsListW), s(customFieldsRowH))
	}
	actionX := pad + s(customFieldsListW) + s(12)
	actionW := cw - pad - actionX
	r.up = rectOf(actionX, y, actionW, s(customFieldsActionH))
	r.down = rectOf(actionX, r.up.bottom+s(customFieldsActionGap), actionW, s(customFieldsActionH))
	r.reset = rectOf(actionX, r.down.bottom+s(customFieldsActionGap), actionW, s(customFieldsActionH))

	previewY := y + customFieldsNumRows*s(customFieldsRowH) + s(8)
	for i := int32(0); i < 3; i++ {
		r.previews[i] = rectOf(pad, previewY+i*s(customFieldsPreviewH), cw-2*pad, s(customFieldsPreviewH))
	}

	btnY := ch - s(16) - s(customFieldsBtnH)
	r.ok = rectOf(cw-pad-s(customFieldsBtnW), btnY, s(customFieldsBtnW), s(customFieldsBtnH))
	r.cancel = rectOf(r.ok.left-s(customFieldsActionGap)-s(customFieldsCancelW), btnY, s(customFieldsCancelW), s(customFieldsBtnH))
	return r, ch
}

type customFieldsState struct {
	owner, hwnd syscall.Handle
	dpi         int32
	fonts       uiFonts
	brushes     uiBrushes
	selBrush    syscall.Handle
	rc          customFieldsRects

	order   []string
	checked map[string]bool
	sel     int

	boxes  [9]syscall.Handle
	up     syscall.Handle
	down   syscall.Handle
	reset  syscall.Handle
	ok     syscall.Handle
	cancel syscall.Handle

	iconBig, iconSmall syscall.Handle

	naming    processor.NamingConfig
	dateField invoice.DateField
	onOK      func(order []string)
	closed    bool
}

var (
	activeCustomFieldsState *customFieldsState
	customFieldsClassReady  bool
	customFieldsWndProcPtr  uintptr
)

func init() {
	customFieldsWndProcPtr = syscall.NewCallback(customFieldsWndProc)
}

// openCustomFieldsWindow 打开「自定义命名字段」模态弹窗：左侧勾选字段（带示例值），
// 右侧上移/下移/恢复默认，底部三类票据实时预览与确定/取消。
func openCustomFieldsWindow(owner syscall.Handle, naming processor.NamingConfig, dateField invoice.DateField, onOK func(order []string)) {
	if activeCustomFieldsState != nil {
		setForegroundWindow(activeCustomFieldsState.hwnd)
		return
	}
	hInstance := getModuleHandle()
	className := syscall.StringToUTF16Ptr(customFieldsWindowClass)
	if !customFieldsClassReady {
		if err := registerWindowClass(className, hInstance, customFieldsWndProcPtr); err != nil {
			showErrorBox("无法打开自定义字段窗口", "注册窗口类失败，请重新启动程序后再试。\n\n详细信息："+err.Error())
			return
		}
		customFieldsClassReady = true
	}

	order := buildDialogOrder(naming.FieldOrder)
	checked := fieldCheckedMap(naming.FieldOrder)
	if len(naming.FieldOrder) == 0 {
		checked = allFieldsChecked()
	}
	st := &customFieldsState{
		owner:     owner,
		dpi:       systemUiDPI(),
		order:     order,
		checked:   checked,
		naming:    naming,
		dateField: dateField,
		onOK:      onOK,
	}
	_, clientH := computeCustomFieldsLayout(st.dpi)
	hwnd, err := createOwnedDialog(className, customFieldsWindowTitle, dialogWindowStyle, owner, scalePx(customFieldsClientW, st.dpi), clientH, unsafe.Pointer(st))
	if err != nil {
		st.cleanup()
		showErrorBox("无法打开自定义字段窗口", "创建窗口失败，请重新启动程序后再试。\n\n详细信息："+err.Error())
		return
	}
	activeCustomFieldsState = st
	enableWindow(owner, false)
	showWindow(hwnd)
	updateWindow(hwnd)
	setForegroundWindow(hwnd)
	focusDlgItem(hwnd, idCfFieldBase)
}

func getCustomFieldsState(hwnd syscall.Handle) *customFieldsState {
	ptr := getWindowUserData(hwnd)
	if ptr == 0 {
		return nil
	}
	return (*customFieldsState)(ptrFromUintptr(ptr))
}

func customFieldsWndProc(hwnd syscall.Handle, msg uint32, wParam, lParam uintptr) uintptr {
	switch msg {
	case wmNCCreate:
		cs := (*createStruct)(ptrFromUintptr(lParam))
		st := (*customFieldsState)(cs.lpCreateParams)
		st.hwnd = hwnd
		setWindowUserData(hwnd, uintptr(cs.lpCreateParams))
		return defWindowProc(hwnd, msg, wParam, lParam)
	case wmCreate:
		if st := getCustomFieldsState(hwnd); st != nil {
			st.build()
		}
		return 0
	case wmPaint:
		if st := getCustomFieldsState(hwnd); st != nil {
			st.onPaint()
		}
		return 0
	case wmPrintClient:
		if st := getCustomFieldsState(hwnd); st != nil {
			st.paintTo(wParam)
		}
		return 0
	case wmEraseBkgnd:
		return 1
	case wmDrawItem:
		return handleDrawItem(lParam)
	case wmDPICHanged:
		if st := getCustomFieldsState(hwnd); st != nil {
			st.onDpiChanged(wParam, lParam)
		}
		return 0
	case wmCtlColorStatic, wmCtlColorEdit, wmCtlColorBtn:
		if st := getCustomFieldsState(hwnd); st != nil {
			return st.ctlColor(msg, wParam, lParam)
		}
		return 0
	case dmGetDefID:
		return defIDResult(idCfOK)
	case wmCommand:
		if st := getCustomFieldsState(hwnd); st != nil {
			st.onCommand(loword(wParam), hiword(wParam))
		}
		return 0
	case wmClose:
		if st := getCustomFieldsState(hwnd); st != nil {
			st.requestClose()
		} else {
			destroyWindow(hwnd)
		}
		return 0
	case wmDestroy:
		if st := getCustomFieldsState(hwnd); st != nil {
			st.cleanup()
			if st.owner != 0 && !st.closed {
				enableWindow(st.owner, true)
				setForegroundWindow(st.owner)
			}
		}
		return 0
	default:
		return defWindowProc(hwnd, msg, wParam, lParam)
	}
}

func (st *customFieldsState) build() {
	st.dpi = windowDPI(st.hwnd)
	st.iconBig, st.iconSmall = loadAppIcons(st.hwnd)
	st.fonts = createUiFonts(st.dpi)
	st.brushes = createUiBrushes()
	st.selBrush = createSolidBrush(colPrimarySoft)
	st.layoutChildren()
}

func cfMove(hwnd syscall.Handle, r rect) {
	if hwnd == 0 {
		return
	}
	procMoveWindow.Call(uintptr(hwnd), uintptr(r.left), uintptr(r.top), uintptr(r.width()), uintptr(r.height()), 1)
}

func (st *customFieldsState) layoutChildren() {
	rc, _ := computeCustomFieldsLayout(st.dpi)
	st.rc = rc
	if st.boxes[0] == 0 {
		for i := int32(0); i < customFieldsNumRows; i++ {
			r := rc.list[i]
			st.boxes[i] = createCheckbox(st.hwnd, idCfFieldBase+int(i), "", r.left, r.top, r.width(), r.height(), false)
		}
		st.up = createOwnerButton(st.hwnd, idCfUp, "上移", btnSecondary, colCanvas, st.fonts.button, rc.up)
		st.down = createOwnerButton(st.hwnd, idCfDown, "下移", btnSecondary, colCanvas, st.fonts.button, rc.down)
		st.reset = createOwnerButton(st.hwnd, idCfReset, "恢复默认", btnSecondary, colCanvas, st.fonts.button, rc.reset)
		st.ok = createOwnerButton(st.hwnd, idCfOK, "确定", btnPrimary, colCanvas, st.fonts.button, rc.ok)
		st.cancel = createOwnerButton(st.hwnd, idCfCancel, "取消", btnSecondary, colCanvas, st.fonts.button, rc.cancel)
		st.applyFonts()
		st.syncBoxes()
		st.applyTabOrder()
		return
	}
	for i := int32(0); i < customFieldsNumRows; i++ {
		cfMove(st.boxes[i], rc.list[i])
	}
	cfMove(st.up, rc.up)
	cfMove(st.down, rc.down)
	cfMove(st.reset, rc.reset)
	cfMove(st.ok, rc.ok)
	cfMove(st.cancel, rc.cancel)
	st.syncBoxes()
}

func (st *customFieldsState) applyFonts() {
	for i := range st.boxes {
		setControlFont(st.boxes[i], st.fonts.small)
	}
	setButtonFont(st.up, st.fonts.button)
	setButtonFont(st.down, st.fonts.button)
	setButtonFont(st.reset, st.fonts.button)
	setButtonFont(st.ok, st.fonts.button)
	setButtonFont(st.cancel, st.fonts.button)
}

func (st *customFieldsState) applyTabOrder() {
	handles := make([]syscall.Handle, 0, 14)
	for i := range st.boxes {
		handles = append(handles, st.boxes[i])
	}
	handles = append(handles, st.up, st.down, st.reset, st.ok, st.cancel)
	setTabOrder(handles...)
}

// syncBoxes 把当前顺序/勾选态写回 9 个复选框（文案随顺序移动，勾选状态保留）。
func (st *customFieldsState) syncBoxes() {
	for i, key := range st.order {
		h := st.boxes[i]
		if h == 0 {
			continue
		}
		cfMove(h, st.rc.list[i])
		setWindowText(h, fieldCheckboxLabel(key))
		check := uintptr(0)
		if st.checked[key] {
			check = bstChecked
		}
		sendMessage(h, bmSetCheck, check, 0)
	}
}

func (st *customFieldsState) onCommand(id, code int) {
	switch {
	case id >= idCfFieldBase && id < idCfFieldBase+int(customFieldsNumRows):
		idx := id - idCfFieldBase
		if idx < 0 || idx >= len(st.order) {
			return
		}
		st.sel = idx
		switch code {
		case bnClicked:
			st.checked[st.order[idx]] = isChecked(st.boxes[idx])
			invalidateRect(st.hwnd, nil)
		case bnSetFocus:
			invalidateRect(st.hwnd, nil)
		}
	case id == idCfUp:
		st.moveSelected(-1)
	case id == idCfDown:
		st.moveSelected(1)
	case id == idCfReset:
		st.order = processor.DefaultFieldOrder()
		st.checked = allFieldsChecked()
		st.sel = 0
		st.syncBoxes()
		focusDlgItem(st.hwnd, idCfFieldBase)
		invalidateRect(st.hwnd, nil)
	case id == idCfOK:
		order := checkedFieldOrder(st.order, st.checked)
		if len(order) == 0 {
			showErrorBoxOwner(st.hwnd, "还不能确定", "请至少勾选一个命名字段，否则无法生成文件名。")
			return
		}
		if st.onOK != nil {
			st.onOK(order)
		}
		st.requestClose()
	case id == idCfCancel || id == idCancel:
		st.requestClose()
	}
}

func (st *customFieldsState) moveSelected(delta int) {
	if st.sel < 0 || st.sel >= len(st.order) {
		return
	}
	newOrder, newSel := moveFieldOrder(st.order, st.sel, delta)
	if newSel == st.sel {
		return
	}
	st.order = newOrder
	st.sel = newSel
	st.syncBoxes()
	focusDlgItem(st.hwnd, idCfFieldBase+newSel)
	invalidateRect(st.hwnd, nil)
}

func (st *customFieldsState) requestClose() {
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

func (st *customFieldsState) onDpiChanged(wParam, lParam uintptr) {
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
	st.layoutChildren()
	st.applyFonts()
	_, clientH := computeCustomFieldsLayout(newDPI)
	resizeDialogClient(st.hwnd, scalePx(customFieldsClientW, newDPI), clientH, dialogWindowStyle, lParam)
	invalidateRect(st.hwnd, nil)
}

func (st *customFieldsState) ctlColor(msg uint32, hdc, ctrlHwnd uintptr) uintptr {
	if hdc == 0 {
		return 0
	}
	// 选中行复选框用浅蓝底画刷，避免原生控件背景把父窗口绘制的高亮整块盖白。
	if st.sel >= 0 && st.sel < len(st.boxes) && ctrlHwnd == uintptr(st.boxes[st.sel]) && st.selBrush != 0 {
		procSetTextColor.Call(hdc, uintptr(colText.colorRef()))
		procSetBkColor.Call(hdc, uintptr(colPrimarySoft.colorRef()))
		return uintptr(st.selBrush)
	}
	procSetTextColor.Call(hdc, uintptr(colText.colorRef()))
	procSetBkColor.Call(hdc, uintptr(colCanvas.colorRef()))
	return uintptr(st.brushes.canvas)
}

func (st *customFieldsState) onPaint() {
	var ps paintStruct
	hdc := beginPaint(st.hwnd, &ps)
	if hdc == 0 {
		return
	}
	st.paintTo(hdc)
	endPaint(st.hwnd, &ps)
}

func (st *customFieldsState) paintTo(hdc uintptr) {
	rc := getClientRect(st.hwnd)
	c := newCanvas(hdc, rc.width(), rc.height())
	if c == nil {
		return
	}
	st.paint(c)
	c.blitTo(hdc)
	c.destroy()
}

func (st *customFieldsState) previewNaming() processor.NamingConfig {
	n := st.naming
	n.Preset = processor.NamingCustom
	n.FieldOrder = checkedFieldOrder(st.order, st.checked)
	return n
}

func (st *customFieldsState) paint(c *uiCanvas) {
	s := func(v int32) int32 { return scalePx(v, st.dpi) }
	rc := getClientRect(st.hwnd)
	c.fillRect(0, 0, rc.width(), rc.height(), colCanvas)

	c.drawText("勾选需要的字段，用「上移 / 下移」调整顺序", st.fonts.small, colTextSub, st.rc.subtitle, dtLeft|dtVCenter|dtSingleLine|dtNoPrefix)
	if st.sel >= 0 && st.sel < len(st.order) {
		r := st.rc.list[st.sel]
		c.fillRoundRect(r.left-s(4), r.top, r.width()+s(8), r.height(), s(6), colPrimarySoft)
	}
	lines := buildThreePreviews(st.previewNaming(), st.dateField)
	for i, line := range lines {
		col := colTextSub
		if line.warn {
			col = colWarningText
		}
		c.drawText(line.label+"："+line.text, st.fonts.small, col, st.rc.previews[i], dtLeft|dtVCenter|dtSingleLine|dtNoPrefix|dtEndEllipsis)
	}
}

func (st *customFieldsState) cleanup() {
	st.fonts.destroy()
	st.brushes.destroy()
	if st.selBrush != 0 {
		deleteGdiObject(st.selBrush)
		st.selBrush = 0
	}
	destroyAppIcons(st.iconBig, st.iconSmall)
	st.iconBig, st.iconSmall = 0, 0
	if activeCustomFieldsState == st {
		activeCustomFieldsState = nil
	}
}
