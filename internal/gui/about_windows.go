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

	aboutClientW int32 = 440
	aboutQRSize  int32 = 180
	aboutMargin  int32 = 24

	idAboutStar  = 2001
	idAboutHome  = 2002
	idAboutClose = 2003
)

type aboutState struct {
	owner     syscall.Handle
	hwnd      syscall.Handle
	bitmaps   []syscall.Handle
	fonts     []syscall.Handle
	iconBig   syscall.Handle
	iconSmall syscall.Handle
}

var (
	aboutWndProcPtr  = syscall.NewCallback(aboutWndProc)
	aboutClassReady  bool
	activeAboutState *aboutState
)

func aboutHasImages() bool {
	return sponsor.Exists(sponsor.WeChatFile) || sponsor.Exists(sponsor.AliPayFile)
}

func aboutClientHeight() int32 {
	if aboutHasImages() {
		return 438
	}
	return 262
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
		if err := registerDialogClass(className, hInstance, aboutWndProcPtr); err != nil {
			showErrorBox("无法打开关于窗口", err.Error())
			return
		}
		aboutClassReady = true
	}

	st := &aboutState{owner: owner}
	hwnd, err := createOwnedDialog(className, aboutWindowTitle, dialogWindowStyle, owner, aboutClientW, aboutClientHeight(), unsafe.Pointer(st))
	if err != nil {
		showErrorBox("无法打开关于窗口", err.Error())
		return
	}
	activeAboutState = st
	enableWindow(owner, false)
	showWindow(hwnd)
	updateWindow(hwnd)
	setForegroundWindow(hwnd)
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
	case wmCommand:
		if st := getAboutState(hwnd); st != nil {
			st.onCommand(loword(wParam))
		}
		return 0
	case wmClose:
		destroyWindow(hwnd)
		return 0
	case wmDestroy:
		if st := getAboutState(hwnd); st != nil {
			st.cleanup()
			if activeAboutState == st {
				activeAboutState = nil
			}
			enableWindow(st.owner, true)
			setForegroundWindow(st.owner)
		}
		return 0
	default:
		return defWindowProc(hwnd, msg, wParam, lParam)
	}
}

func (st *aboutState) build() {
	if big, err := createAppIcon(iconSizeLarge); err == nil {
		st.iconBig = big
		sendMessage(st.hwnd, wmSetIcon, uintptr(iconBig), uintptr(big))
	}
	if small, err := createAppIcon(iconSizeSmall); err == nil {
		st.iconSmall = small
		sendMessage(st.hwnd, wmSetIcon, uintptr(iconSmall), uintptr(small))
	}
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

	hasWechat := st.addSponsorSlot(sponsor.WeChatFile, "微信赞赏码", 30)
	hasAlipay := st.addSponsorSlot(sponsor.AliPayFile, "支付宝收款码", 230)
	if !hasWechat && !hasAlipay {
		note := createStaticEx(st.hwnd, "打赏码暂未内置；\r\n欢迎先点上方 Star 支持作者。", aboutMargin, 150, aboutClientW-aboutMargin*2, 44, ssCenter|ssCenterImage)
		setControlFont(note, bodyFont)
	}

	home := createButton(st.hwnd, idAboutHome, "项目主页", aboutMargin, aboutClientHeight()-46, 120, 30)
	setControlFont(home, bodyFont)
	closeBtn := createButton(st.hwnd, idAboutClose, "关闭", aboutClientW-aboutMargin-120, aboutClientHeight()-46, 120, 30)
	setControlFont(closeBtn, bodyFont)
}

// addSponsorSlot 创建二维码图位；图片缺失时返回 false 且不建控件（由调用方降级提示）。
func (st *aboutState) addSponsorSlot(name string, caption string, x int32) bool {
	data, err := sponsor.Read(name)
	if err != nil || len(data) == 0 {
		return false
	}
	bmp, err := pngToHBITMAP(data, aboutQRSize)
	if err != nil {
		return false
	}
	st.bitmaps = append(st.bitmaps, bmp)

	img := createControl("STATIC", "", uint32(wsChild|wsVisible|ssBitmap), x, 148, aboutQRSize, aboutQRSize, st.hwnd, 0)
	sendMessage(img, stmSetImage, imageBitmap, uintptr(bmp))

	label := createStaticEx(st.hwnd, caption, x, 334, aboutQRSize, 18, ssCenter)
	if len(st.fonts) > 1 {
		setControlFont(label, st.fonts[1])
	}
	return true
}

func (st *aboutState) onCommand(id int) {
	switch id {
	case idAboutStar:
		if err := shellOpen(repoStarURL); err != nil {
			showErrorBox("打开浏览器失败", err.Error())
		}
	case idAboutHome:
		if err := shellOpen(repoURL); err != nil {
			showErrorBox("打开浏览器失败", err.Error())
		}
	case idAboutClose:
		destroyWindow(st.hwnd)
	}
}

func (st *aboutState) cleanup() {
	for _, bmp := range st.bitmaps {
		deleteGdiObject(bmp)
	}
	for _, font := range st.fonts {
		deleteGdiObject(font)
	}
	if st.iconBig != 0 {
		destroyIcon(st.iconBig)
	}
	if st.iconSmall != 0 {
		destroyIcon(st.iconSmall)
	}
	st.bitmaps = nil
	st.fonts = nil
}
