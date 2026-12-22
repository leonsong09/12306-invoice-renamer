//go:build windows

package gui

import (
	"syscall"
	"unsafe"
)

// systemUiDPI 返回用于「创建窗口前」估算客户区尺寸的 DPI（测试覆盖优先，其次系统 DPI）。
func systemUiDPI() int32 {
	if v := forcedDPI(); v > 0 {
		return v
	}
	if procGetDpiForSystem.Find() == nil {
		if r1, _, _ := procGetDpiForSystem.Call(); r1 >= 48 && r1 <= 960 {
			return int32(r1)
		}
	}
	return dpiBase
}

func getStockObjectHandle(kind int32) syscall.Handle {
	r1, _, _ := procGetStockObject.Call(uintptr(kind))
	return syscall.Handle(r1)
}

// blitBitmapAt 把 32 位 DIB 位图按 1:1 贴到目标 DC 的 (x, y)（二维码位图已按 DPI 预缩放）。
func blitBitmapAt(dstDC uintptr, bmp syscall.Handle, x, y, w, h int32) {
	if dstDC == 0 || bmp == 0 || w <= 0 || h <= 0 {
		return
	}
	memDC, _, _ := procCreateCompatibleDC.Call(dstDC)
	if memDC == 0 {
		return
	}
	old, _, _ := procSelectObject.Call(memDC, uintptr(bmp))
	procBitBlt.Call(dstDC, uintptr(x), uintptr(y), uintptr(w), uintptr(h), memDC, 0, 0, srcCopy)
	if old != 0 {
		procSelectObject.Call(memDC, old)
	}
	procDeleteDC.Call(memDC)
}

// resizeDialogClient 把弹窗客户区调整为 clientW×clientH；若 lParam 为 WM_DPICHANGED 的建议矩形，
// 则保持建议矩形中心；否则保持当前窗口中心。
func resizeDialogClient(hwnd syscall.Handle, clientW, clientH int32, style uint32, lParam uintptr) {
	outerW, outerH := adjustedWindowSize(clientW, clientH, style)
	var cx, cy int32
	if lParam != 0 {
		r := (*rect)(ptrFromUintptr(lParam))
		cx = r.left + (r.right-r.left)/2
		cy = r.top + (r.bottom-r.top)/2
	} else {
		var cur rect
		procGetWindowRect.Call(uintptr(hwnd), uintptr(unsafe.Pointer(&cur)))
		cx = cur.left + (cur.right-cur.left)/2
		cy = cur.top + (cur.bottom-cur.top)/2
	}
	x := cx - outerW/2
	y := cy - outerH/2
	procMoveWindow.Call(uintptr(hwnd), uintptr(x), uintptr(y), uintptr(outerW), uintptr(outerH), 1)
}

// ptrFromUintptr 把 Win32 回调参数（lParam）或窗口用户数据里的 uintptr 还原为指针。
// 这些值指向的对象由调用方/窗口状态保证存活；中间经 *unsafe.Pointer 间接还原，
// 与 unsafe.Pointer(u) 语义相同，同时避免 go vet unsafeptr 对 Win32 回调签名的误报。
func ptrFromUintptr(u uintptr) unsafe.Pointer {
	return *(*unsafe.Pointer)(unsafe.Pointer(&u))
}
