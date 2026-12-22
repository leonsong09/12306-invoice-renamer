//go:build windows

package gui

import (
	"syscall"
	"unsafe"
)

// 本文件集中补充 UI 精修所需的 Win32 常量、结构与过程声明（与 winapi_defs_windows.go 配合）。

const (
	wmPaint         = 0x000F
	wmSize          = 0x0005
	wmEraseBkgnd    = 0x0014
	wmGetMinMaxInfo = 0x0024
	wmDrawItem      = 0x002B
	wmDPICHanged    = 0x02E0
	wmPrintClient   = 0x0318
	wmMouseMove     = 0x0200
	wmMouseLeave    = 0x02A3
	wmSetFocus      = 0x0007
	wmKillFocus     = 0x0008
	wmEnable        = 0x000A
	wmNCDestroy     = 0x0082
	wmLButtonDown   = 0x0201

	enSetFocus  = 0x0100
	enKillFocus = 0x0200

	bsOwnerDraw = 0x0000000B

	wsThickFrame  = 0x00040000
	wsMaximizeBox = 0x00010000

	csVRedraw = 0x0001
	csHRedraw = 0x0002

	dtLeft         = 0x00000000
	dtCenter       = 0x00000001
	dtRight        = 0x00000002
	dtVCenter      = 0x00000004
	dtWordBreak    = 0x00000010
	dtSingleLine   = 0x00000020
	dtCalcRect     = 0x00000400
	dtNoPrefix     = 0x00000800
	dtPathEllipsis = 0x00004000
	dtEndEllipsis  = 0x00008000

	bkTransparent = 1
	srcCopy       = 0x00CC0020

	odsSelected = 0x0001
	odsGrayed   = 0x0002
	odsDisabled = 0x0004
	odsFocus    = 0x0010
	odsDefault  = 0x0020

	tmeLeave      = 0x00000002
	swpNoSize     = 0x0001
	swpNoMove     = 0x0002
	swpNoZOrder   = 0x0004
	swpNoActivate = 0x0010

	emSetCueBanner = 0x1501

	psDash    = 1
	nullBrush = 5
	nullPen   = 8

	fwSemibold = 600

	// guiDPIOverrideEnv：仅供自动化截图/DPI 布局验证时强制逻辑 DPI（正常启动不读取）。
	guiDPIOverrideEnv = "REIMBURSE_UI_DPI"
)

type drawItemStruct struct {
	ctlType    uint32
	ctlID      uint32
	itemID     uint32
	itemAction uint32
	itemState  uint32
	hwndItem   syscall.Handle
	hdc        uintptr
	rcItem     rect
	itemData   uintptr
}

type minMaxInfo struct {
	ptReserved     point
	ptMaxSize      point
	ptMaxPosition  point
	ptMinTrackSize point
	ptMaxTrackSize point
}

type trackMouseEvent struct {
	cbSize      uint32
	dwFlags     uint32
	hwndTrack   syscall.Handle
	dwHoverTime uint32
}

type sizeStruct struct {
	cx, cy int32
}

var (
	comctl32 = syscall.NewLazyDLL("comctl32.dll")

	procGetDC           = user32.NewProc("GetDC")
	procReleaseDC       = user32.NewProc("ReleaseDC")
	procDrawTextW       = user32.NewProc("DrawTextW")
	procFillRect        = user32.NewProc("FillRect")
	procGetClientRect   = user32.NewProc("GetClientRect")
	procInvalidateRect  = user32.NewProc("InvalidateRect")
	procSetWindowPos    = user32.NewProc("SetWindowPos")
	procGetDpiForWindow = user32.NewProc("GetDpiForWindow")
	procGetDpiForSystem = user32.NewProc("GetDpiForSystem")
	procTrackMouseEvent = user32.NewProc("TrackMouseEvent")
	procIsWindowEnabled = user32.NewProc("IsWindowEnabled")
	procGetFocus        = user32.NewProc("GetFocus")
	procBeginPaint      = user32.NewProc("BeginPaint")
	procEndPaint        = user32.NewProc("EndPaint")

	procSelectObject          = gdi32.NewProc("SelectObject")
	procCreateSolidBrush      = gdi32.NewProc("CreateSolidBrush")
	procCreatePen             = gdi32.NewProc("CreatePen")
	procDeleteDC              = gdi32.NewProc("DeleteDC")
	procCreateCompatibleDC    = gdi32.NewProc("CreateCompatibleDC")
	procBitBlt                = gdi32.NewProc("BitBlt")
	procSetBkMode             = gdi32.NewProc("SetBkMode")
	procGetTextExtentPoint32W = gdi32.NewProc("GetTextExtentPoint32W")
	procGetTextFaceW          = gdi32.NewProc("GetTextFaceW")
	procRoundRect             = gdi32.NewProc("RoundRect")

	procSetWindowSubclass    = comctl32.NewProc("SetWindowSubclass")
	procDefSubclassProc      = comctl32.NewProc("DefSubclassProc")
	procRemoveWindowSubclass = comctl32.NewProc("RemoveWindowSubclass")
)

type paintStruct struct {
	hdc         uintptr
	fErase      int32
	rcPaint     rect
	fRestore    int32
	fIncUpdate  int32
	rgbReserved [32]byte
}

func beginPaint(hwnd syscall.Handle, ps *paintStruct) uintptr {
	r1, _, _ := procBeginPaint.Call(uintptr(hwnd), uintptr(unsafe.Pointer(ps)))
	return r1
}

func endPaint(hwnd syscall.Handle, ps *paintStruct) {
	procEndPaint.Call(uintptr(hwnd), uintptr(unsafe.Pointer(ps)))
}

func getClientRect(hwnd syscall.Handle) rect {
	var r rect
	procGetClientRect.Call(uintptr(hwnd), uintptr(unsafe.Pointer(&r)))
	return r
}

func invalidateRect(hwnd syscall.Handle, r *rect) {
	var p uintptr
	if r != nil {
		p = uintptr(unsafe.Pointer(r))
	}
	procInvalidateRect.Call(uintptr(hwnd), p, 0)
}

func setWindowPos(hwnd, insertAfter syscall.Handle, x, y, w, h int32, flags uint32) {
	procSetWindowPos.Call(uintptr(hwnd), uintptr(insertAfter), uintptr(x), uintptr(y), uintptr(w), uintptr(h), uintptr(flags))
}

func isWindowEnabled(hwnd syscall.Handle) bool {
	r1, _, _ := procIsWindowEnabled.Call(uintptr(hwnd))
	return r1 != 0
}

func trackMouseLeave(hwnd syscall.Handle) {
	tme := trackMouseEvent{cbSize: uint32(unsafe.Sizeof(trackMouseEvent{})), dwFlags: tmeLeave, hwndTrack: hwnd}
	procTrackMouseEvent.Call(uintptr(unsafe.Pointer(&tme)))
}

func getFocusWindow() syscall.Handle {
	r1, _, _ := procGetFocus.Call()
	return syscall.Handle(r1)
}
