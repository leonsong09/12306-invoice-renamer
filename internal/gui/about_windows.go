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

	aboutClientW   int32 = 440
	aboutQRSize    int32 = 180
	aboutMargin    int32 = 24
	aboutHNoQR     int32 = 252
	aboutHWithQR   int32 = 438
	aboutQRTop     int32 = 148
	aboutCaptionY  int32 = 332
	aboutBottomGap int32 = 46

	idAboutStar  = 2001
	idAboutHome  = 2002
	idAboutClose = 2003
)

type aboutSlot struct {
	name    string
	caption string
	bmp     syscall.Handle
}

type aboutState struct {
	owner     syscall.Handle
	hwnd      syscall.Handle
	slots     []aboutSlot
	fonts     []syscall.Handle
	iconBig   syscall.Handle
	iconSmall syscall.Handle
	closed    bool
}

var (
	aboutWndProcPtr  = syscall.NewCallback(aboutWndProc)
	aboutClassReady  bool
	activeAboutState *aboutState
)

func aboutSponsorDefs() []struct{ name, caption string } {
	return []struct{ name, caption string }{
		{sponsor.WeChatFile, "微信赞赏码"},
		{sponsor.AliPayFile, "支付宝收款码"},
	}
}

// loadSponsorSlots 读取并解码可用的打赏码位图；缺失或损坏的图片直接跳过（降级为纯文字）。
func loadSponsorSlots() []aboutSlot {
	var slots []aboutSlot
	for _, d := range aboutSponsorDefs() {
		data, err := sponsor.Read(d.name)
		if err != nil || len(data) == 0 {
			continue
		}
		bmp, err := pngToHBITMAP(data, aboutQRSize)
		if err != nil {
			continue
		}
		slots = append(slots, aboutSlot{name: d.name, caption: d.caption, bmp: bmp})
	}
	return slots
}

func (st *aboutState) clientHeight() int32 {
	if len(st.slots) > 0 {
		return aboutHWithQR
	}
	return aboutHNoQR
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
			showErrorBox("无法打开关于窗口", err.Error())
			return
		}
		aboutClassReady = true
	}

	st := &aboutState{owner: owner, slots: loadSponsorSlots()}
	clientH := st.clientHeight()
	hwnd, err := createOwnedDialog(className, aboutWindowTitle, dialogWindowStyle, owner, aboutClientW, clientH, unsafe.Pointer(st))
	if err != nil {
		for _, s := range st.slots {
			deleteGdiObject(s.bmp)
		}
		showErrorBox("无法打开关于窗口", err.Error())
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
	return (*aboutState)(unsafe.Pointer(ptr))
}

func aboutWndProc(hwnd syscall.Handle, msg uint32, wParam, lParam uintptr) uintptr {
	switch msg {
	case wmNCCreate:
		cs := (*createStruct)(unsafe.Pointer(lParam))
		st := (*aboutState)(cs.lpCreateParams)
		st.hwnd = hwnd
		setWindowUserData(hwnd, uintptr(cs.lpCreateParams))
		return defWindowProc(hwnd, msg, wParam, lParam)
	case wmCreate:
		if st := getAboutState(hwnd); st != nil {
			st.build()
		}
		return 0
	case wmCtlColorBtn, wmCtlColorEdit, wmCtlColorStatic:
		return handleCtlColor(wParam)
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
	st.iconBig, st.iconSmall = loadAppIcons(st.hwnd)
	titleFont := createUIFont(-18, fwBold)
	bodyFont := createUIFont(-12, fwNormal)
	st.fonts = append(st.fonts, titleFont, bodyFont)

	title := createStaticEx(st.hwnd, windowTitle(), aboutMargin, 16, aboutClientW-aboutMargin*2, 26, 0)
	setControlFont(title, titleFont)

	subtitle := createStaticEx(st.hwnd, "纯本地离线 · 开源免费（MIT） · 不发起任何网络请求", aboutMargin, 46, aboutClientW-aboutMargin*2, 18, 0)
	setControlFont(subtitle, bodyFont)

	star := createDefButton(st.hwnd, idAboutStar, "★  GitHub 点 Star 支持", aboutMargin, 74, aboutClientW-aboutMargin*2, 38)
	setControlFont(star, bodyFont)

	hint := createStaticEx(st.hwnd, "如果它帮你省下了整理票据的时间，欢迎扫码请作者喝杯咖啡", aboutMargin, 120, aboutClientW-aboutMargin*2, 18, ssCenter)
	setControlFont(hint, bodyFont)

	if len(st.slots) > 0 {
		xs := aboutSlotXs(len(st.slots))
		for i, slot := range st.slots {
			st.addSponsorSlot(slot, xs[i], bodyFont)
		}
	} else {
		note := createStaticEx(st.hwnd, "打赏码暂未内置；\r\n欢迎先点上方 Star 支持作者。", aboutMargin, 150, aboutClientW-aboutMargin*2, 44, ssCenter)
		setControlFont(note, bodyFont)
	}

	btnY := st.clientHeight() - aboutBottomGap
	home := createButton(st.hwnd, idAboutHome, "项目主页", aboutMargin, btnY, 120, 30)
	setControlFont(home, bodyFont)
	closeBtn := createButton(st.hwnd, idAboutClose, "关闭", aboutClientW-aboutMargin-120, btnY, 120, 30)
	setControlFont(closeBtn, bodyFont)
}

// aboutSlotXs 返回各二维码图位的 x：单图居中；双图左右对称（左右边距 30，间距 20）。
func aboutSlotXs(n int) []int32 {
	if n <= 1 {
		return []int32{(aboutClientW - aboutQRSize) / 2}
	}
	total := int32(n)*aboutQRSize + int32(n-1)*20
	start := (aboutClientW - total) / 2
	xs := make([]int32, n)
	for i := range xs {
		xs[i] = start + int32(i)*(aboutQRSize+20)
	}
	return xs
}

func (st *aboutState) addSponsorSlot(slot aboutSlot, x int32, bodyFont syscall.Handle) {
	img := createControl("STATIC", "", uint32(wsChild|wsVisible|ssBitmap), x, aboutQRTop, aboutQRSize, aboutQRSize, st.hwnd, 0)
	sendMessage(img, stmSetImage, imageBitmap, uintptr(slot.bmp))

	label := createStaticEx(st.hwnd, slot.caption, x, aboutCaptionY, aboutQRSize, 18, ssCenter)
	setControlFont(label, bodyFont)
}

func (st *aboutState) onCommand(id int) {
	switch id {
	case idAboutStar:
		if err := shellOpen(repoStarURL); err != nil {
			showErrorBoxOwner(st.hwnd, "打开浏览器失败", err.Error())
		}
	case idAboutHome:
		if err := shellOpen(repoURL); err != nil {
			showErrorBoxOwner(st.hwnd, "打开浏览器失败", err.Error())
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
	for _, font := range st.fonts {
		deleteGdiObject(font)
	}
	st.fonts = nil
	destroyAppIcons(st.iconBig, st.iconSmall)
	st.iconBig, st.iconSmall = 0, 0
}
