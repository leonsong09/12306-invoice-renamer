//go:build windows

package gui

import (
	"fmt"
	"syscall"
	"unsafe"
)

const (
	redrawAfterSetFont = 1
)

func setWindowText(hwnd syscall.Handle, text string) {
	p, _ := syscall.UTF16PtrFromString(text)
	procSetWindowTextW.Call(uintptr(hwnd), uintptr(unsafe.Pointer(p)))
}

func getWindowText(hwnd syscall.Handle) (string, error) {
	r1, _, err := procGetWindowTextLenW.Call(uintptr(hwnd))
	if r1 == 0 {
		return "", nil
	}
	buf := make([]uint16, r1+1)
	r2, _, err := procGetWindowTextW.Call(uintptr(hwnd), uintptr(unsafe.Pointer(&buf[0])), uintptr(r1+1))
	if r2 == 0 {
		return "", fmt.Errorf("GetWindowTextW failed: %w", err)
	}
	return syscall.UTF16ToString(buf), nil
}

func enableWindow(hwnd syscall.Handle, enable bool) {
	v := uintptr(0)
	if enable {
		v = 1
	}
	procEnableWindow.Call(uintptr(hwnd), v)
}

func sendMessage(hwnd syscall.Handle, msg uint32, wParam, lParam uintptr) uintptr {
	r1, _, _ := procSendMessageW.Call(uintptr(hwnd), uintptr(msg), wParam, lParam)
	return r1
}

func setTimer(hwnd syscall.Handle, id uintptr, elapseMs uint32) {
	procSetTimer.Call(uintptr(hwnd), id, uintptr(elapseMs), 0)
}

func killTimer(hwnd syscall.Handle, id uintptr) {
	procKillTimer.Call(uintptr(hwnd), id)
}

// createControlEx 创建子控件（不设默认系统字体；字体由各窗口按 DPI 阶梯统一 WM_SETFONT）。
func createControlEx(exStyle uint32, class string, text string, style uint32, x, y, w, h int32, parent syscall.Handle, id int) syscall.Handle {
	c, _ := syscall.UTF16PtrFromString(class)
	t, _ := syscall.UTF16PtrFromString(text)
	hwnd, _, _ := procCreateWindowExW.Call(
		uintptr(exStyle),
		uintptr(unsafe.Pointer(c)),
		uintptr(unsafe.Pointer(t)),
		uintptr(style),
		uintptr(x),
		uintptr(y),
		uintptr(w),
		uintptr(h),
		uintptr(parent),
		uintptr(id),
		uintptr(getModuleHandle()),
		0,
	)
	return syscall.Handle(hwnd)
}

func createControl(class string, text string, style uint32, x, y, w, h int32, parent syscall.Handle, id int) syscall.Handle {
	return createControlEx(0, class, text, style, x, y, w, h, parent, id)
}

// createEdit 创建无边框单行输入框（外框由父窗口自绘圆角 1px 描边，Edit 本体保持原生）。
func createEdit(parent syscall.Handle, id int, x, y, w, h int32) syscall.Handle {
	style := uint32(wsChild | wsVisible | wsTabStop | esLeft | esAutoHScroll)
	return createControl("EDIT", "", style, x, y, w, h, parent, id)
}

// createReadOnlyMultilineEdit 创建只读多行文本框（长路径自动折行，可选中复制，无系统边框）。
func createReadOnlyMultilineEdit(parent syscall.Handle, id int, text string, x, y, w, h int32) syscall.Handle {
	style := uint32(wsChild | wsVisible | wsTabStop | esLeft | esMultiLine | esReadOnly)
	return createControl("EDIT", text, style, x, y, w, h, parent, id)
}

func createRadio(parent syscall.Handle, id int, text string, x, y, w, h int32, checked bool) syscall.Handle {
	return createRadioWithStyle(parent, id, text, x, y, w, h, checked, 0)
}

func createRadioWithStyle(parent syscall.Handle, id int, text string, x, y, w, h int32, checked bool, extraStyle uint32) syscall.Handle {
	style := uint32(wsChild|wsVisible|wsTabStop|bsAutoRadioButton) | extraStyle
	hwnd := createControl("BUTTON", text, style, x, y, w, h, parent, id)
	if checked {
		sendMessage(hwnd, bmSetCheck, bstChecked, 0)
	}
	return hwnd
}

func createCheckbox(parent syscall.Handle, id int, text string, x, y, w, h int32, checked bool) syscall.Handle {
	style := uint32(wsChild | wsVisible | wsTabStop | bsAutoCheckBox | bsNotify)
	hwnd := createControl("BUTTON", text, style, x, y, w, h, parent, id)
	if checked {
		sendMessage(hwnd, bmSetCheck, bstChecked, 0)
	}
	return hwnd
}

// createLogEdit 创建只读多行日志框（无系统边框；圆角底色与描边由父窗口绘制）。
func createLogEdit(parent syscall.Handle, id int, x, y, w, h int32) syscall.Handle {
	style := uint32(wsChild | wsVisible | esMultiLine | esAutoVScroll | esReadOnly | wsVScroll)
	return createControl("EDIT", "", style, x, y, w, h, parent, id)
}

func isChecked(hwnd syscall.Handle) bool {
	v := sendMessage(hwnd, bmGetCheck, 0, 0)
	return v == bstChecked
}

func loword(v uintptr) int {
	return int(uint16(v & 0xFFFF))
}

func hiword(v uintptr) int {
	return int(uint16((v >> 16) & 0xFFFF))
}

// setEditCueBanner 设置空输入框的 placeholder 文案（EM_SETCUEBANNER）。
func setEditCueBanner(hwnd syscall.Handle, text string) {
	if hwnd == 0 || text == "" {
		return
	}
	p, _ := syscall.UTF16PtrFromString(text)
	sendMessage(hwnd, emSetCueBanner, 1, uintptr(unsafe.Pointer(p)))
}

const (
	cbsDropdownList = 0x0003
	cbAddString     = 0x0143
	cbGetCurSel     = 0x0147
	cbSetCurSel     = 0x014E
	cbGetItemHeight = 0x0154
)

// createComboBox 创建下拉列表（CBS_DROPDOWNLIST）：本体高度由字体决定，
// MoveWindow 的高度表示展开后的列表高度。
func createComboBox(parent syscall.Handle, id int, x, y, w, h int32) syscall.Handle {
	style := uint32(wsChild | wsVisible | wsTabStop | wsVScroll | cbsDropdownList)
	return createControl("COMBOBOX", "", style, x, y, w, h, parent, id)
}

func comboAddString(hwnd syscall.Handle, text string) {
	if hwnd == 0 {
		return
	}
	p, _ := syscall.UTF16PtrFromString(text)
	sendMessage(hwnd, cbAddString, 0, uintptr(unsafe.Pointer(p)))
}

func comboGetCurSel(hwnd syscall.Handle) int {
	if hwnd == 0 {
		return -1
	}
	r := sendMessage(hwnd, cbGetCurSel, 0, 0)
	if uint32(r) == 0xFFFFFFFF {
		return -1
	}
	return int(int32(r))
}

func comboSetCurSel(hwnd syscall.Handle, idx int) {
	if hwnd == 0 {
		return
	}
	sendMessage(hwnd, cbSetCurSel, uintptr(idx), 0)
}
