//go:build windows

package gui

import (
	"fmt"
	"syscall"
	"unsafe"
)

func createDefButton(parent syscall.Handle, id int, text string, x, y, w, h int32) syscall.Handle {
	style := uint32(wsChild | wsVisible | bsDefPushButton)
	return createControl("BUTTON", text, style, x, y, w, h, parent, id)
}

func createStaticEx(parent syscall.Handle, text string, x, y, w, h int32, extraStyle uint32) syscall.Handle {
	style := uint32(wsChild|wsVisible) | extraStyle
	return createControl("STATIC", text, style, x, y, w, h, parent, 0)
}

func createReadOnlyEdit(parent syscall.Handle, id int, text string, x, y, w, h int32) syscall.Handle {
	style := uint32(wsChild | wsVisible | esLeft | esAutoHScroll | esReadOnly)
	return createControl("EDIT", text, style, x, y, w, h, parent, id)
}

// createReadOnlyMultilineEdit 创建只读多行文本框：长路径自动折行，不截断、不可编辑。
func createReadOnlyMultilineEdit(parent syscall.Handle, id int, text string, x, y, w, h int32) syscall.Handle {
	style := uint32(wsChild | wsVisible | esLeft | esMultiLine | esReadOnly)
	return createControl("EDIT", text, style, x, y, w, h, parent, id)
}

func setControlFont(hwnd syscall.Handle, font syscall.Handle) {
	if hwnd == 0 || font == 0 {
		return
	}
	sendMessage(hwnd, wmSetFont, uintptr(font), redrawAfterSetFont)
}

// createUIFont 创建中文字体；height 为负值表示字符高度（像素）。
func createUIFont(height int32, weight int32) syscall.Handle {
	face, _ := syscall.UTF16PtrFromString("Microsoft YaHei UI")
	r1, _, _ := procCreateFontW.Call(
		uintptr(height), 0, 0, 0, uintptr(weight),
		0, 0, 0,
		uintptr(defaultCharset),
		uintptr(outDefaultPrecision),
		uintptr(clipDefaultPrecision),
		uintptr(clearTypeQuality),
		0,
		uintptr(unsafe.Pointer(face)),
	)
	return syscall.Handle(r1)
}

func destroyWindow(hwnd syscall.Handle) {
	procDestroyWindow.Call(uintptr(hwnd))
}

func setForegroundWindow(hwnd syscall.Handle) {
	procSetForegroundWindow.Call(uintptr(hwnd))
}

// adjustedWindowSize 把客户区尺寸换算成包含标题栏/边框的外框尺寸。
func adjustedWindowSize(clientW, clientH int32, style uint32) (int32, int32) {
	r := rect{right: clientW, bottom: clientH}
	procAdjustWindowRectEx.Call(uintptr(unsafe.Pointer(&r)), uintptr(style), 0, 0)
	return r.right - r.left, r.bottom - r.top
}

func setClientWindowSize(hwnd syscall.Handle, clientW, clientH int32) {
	w, h := adjustedWindowSize(clientW, clientH, mainWindowStyle)
	var r rect
	procGetWindowRect.Call(uintptr(hwnd), uintptr(unsafe.Pointer(&r)))
	procMoveWindow.Call(uintptr(hwnd), uintptr(r.left), uintptr(r.top), uintptr(w), uintptr(h), 1)
}

func registerDialogClass(className *uint16, hInstance syscall.Handle, wndProc uintptr) error {
	cur, _, _ := procLoadCursorW.Call(0, idcArrow)
	wc := wndClassEx{
		cbSize:        uint32(unsafe.Sizeof(wndClassEx{})),
		lpfnWndProc:   wndProc,
		hInstance:     hInstance,
		hCursor:       syscall.Handle(cur),
		hbrBackground: syscall.Handle(colorWindow + 1),
		lpszClassName: className,
	}
	r1, _, err := procRegisterClassExW.Call(uintptr(unsafe.Pointer(&wc)))
	if r1 == 0 {
		return fmt.Errorf("RegisterClassExW failed: %w", err)
	}
	return nil
}

func createOwnedDialog(className *uint16, title string, style uint32, owner syscall.Handle, clientW, clientH int32, lpParam unsafe.Pointer) (syscall.Handle, error) {
	outerW, outerH := adjustedWindowSize(clientW, clientH, style)
	x, y := int32(120), int32(120)
	var ownerRect rect
	r1, _, _ := procGetWindowRect.Call(uintptr(owner), uintptr(unsafe.Pointer(&ownerRect)))
	if owner != 0 && r1 != 0 {
		x = ownerRect.left + (ownerRect.right-ownerRect.left-outerW)/2
		y = ownerRect.top + (ownerRect.bottom-ownerRect.top-outerH)/2
	}
	if x < 0 {
		x = 0
	}
	if y < 0 {
		y = 0
	}
	t, _ := syscall.UTF16PtrFromString(title)
	r1, _, err := procCreateWindowExW.Call(
		0,
		uintptr(unsafe.Pointer(className)),
		uintptr(unsafe.Pointer(t)),
		uintptr(style),
		uintptr(x),
		uintptr(y),
		uintptr(outerW),
		uintptr(outerH),
		uintptr(owner),
		0,
		uintptr(getModuleHandle()),
		uintptr(lpParam),
	)
	if r1 == 0 {
		return 0, fmt.Errorf("CreateWindowExW failed: %w", err)
	}
	return syscall.Handle(r1), nil
}

// shellOpen 用 ShellExecuteW 打开 URL 或文件夹（GUI 进程，无控制台黑框）。
func shellOpen(target string) error {
	verb, _ := syscall.UTF16PtrFromString("open")
	file, err := syscall.UTF16PtrFromString(target)
	if err != nil {
		return fmt.Errorf("路径无效: %w", err)
	}
	r1, _, callErr := procShellExecuteW.Call(
		0,
		uintptr(unsafe.Pointer(verb)),
		uintptr(unsafe.Pointer(file)),
		0,
		0,
		swShowNormal,
	)
	if r1 <= 32 {
		return fmt.Errorf("ShellExecuteW 失败: %v", callErr)
	}
	return nil
}
