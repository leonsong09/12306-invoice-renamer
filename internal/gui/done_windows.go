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

	doneClientW int32 = 440
	doneClientH int32 = 250
	doneMargin  int32 = 20

	idDoneOpenDir = 2101
	idDoneClose   = 2102
)

type doneState struct {
	owner     syscall.Handle
	hwnd      syscall.Handle
	sum       processor.Summary
	outputDir string
	fonts     []syscall.Handle
	iconBig   syscall.Handle
	iconSmall syscall.Handle
}

var (
	doneWndProcPtr  = syscall.NewCallback(doneWndProc)
	doneClassReady  bool
	activeDoneState *doneState
)

// showDoneDialog 显示整理完成弹窗：汇总 + 「打开输出目录」+「关闭」。
func showDoneDialog(owner syscall.Handle, sum processor.Summary, outputDir string) {
	if activeDoneState != nil {
		setForegroundWindow(activeDoneState.hwnd)
		return
	}

	hInstance := getModuleHandle()
	className := syscall.StringToUTF16Ptr(doneWindowClass)
	if !doneClassReady {
		if err := registerDialogClass(className, hInstance, doneWndProcPtr); err != nil {
			showErrorBox("无法显示完成窗口", err.Error())
			return
		}
		doneClassReady = true
	}

	st := &doneState{owner: owner, sum: sum, outputDir: outputDir}
	hwnd, err := createOwnedDialog(className, doneWindowTitle, dialogWindowStyle, owner, doneClientW, doneClientH, unsafe.Pointer(st))
	if err != nil {
		showErrorBox("无法显示完成窗口", err.Error())
		return
	}
	activeDoneState = st
	enableWindow(owner, false)
	showWindow(hwnd)
	updateWindow(hwnd)
	setForegroundWindow(hwnd)
}

func getDoneState(hwnd syscall.Handle) *doneState {
	ptr := getWindowUserData(hwnd)
	if ptr == 0 {
		return nil
	}
	return (*doneState)(unsafe.Pointer(ptr))
}

func doneWndProc(hwnd syscall.Handle, msg uint32, wParam, lParam uintptr) uintptr {
	switch msg {
	case wmNCCreate:
		cs := (*createStruct)(unsafe.Pointer(lParam))
		st := (*doneState)(cs.lpCreateParams)
		st.hwnd = hwnd
		setWindowUserData(hwnd, uintptr(cs.lpCreateParams))
		return defWindowProc(hwnd, msg, wParam, lParam)
	case wmCreate:
		if st := getDoneState(hwnd); st != nil {
			st.build()
		}
		return 0
	case wmCtlColorBtn, wmCtlColorEdit, wmCtlColorStatic:
		return handleCtlColor(wParam)
	case wmCommand:
		if st := getDoneState(hwnd); st != nil {
			st.onCommand(loword(wParam))
		}
		return 0
	case wmClose:
		destroyWindow(hwnd)
		return 0
	case wmDestroy:
		if st := getDoneState(hwnd); st != nil {
			for _, font := range st.fonts {
				deleteGdiObject(font)
			}
			st.fonts = nil
			if st.iconBig != 0 {
				destroyIcon(st.iconBig)
			}
			if st.iconSmall != 0 {
				destroyIcon(st.iconSmall)
			}
			if activeDoneState == st {
				activeDoneState = nil
			}
			enableWindow(st.owner, true)
			setForegroundWindow(st.owner)
		}
		return 0
	default:
		return defWindowProc(hwnd, msg, wParam, lParam)
	}
}

func (st *doneState) build() {
	if big, err := createAppIcon(iconSizeLarge); err == nil {
		st.iconBig = big
		sendMessage(st.hwnd, wmSetIcon, uintptr(iconBig), uintptr(big))
	}
	if small, err := createAppIcon(iconSizeSmall); err == nil {
		st.iconSmall = small
		sendMessage(st.hwnd, wmSetIcon, uintptr(iconSmall), uintptr(small))
	}
	titleFont := createUIFont(-17, fwBold)
	bodyFont := createUIFont(-12, fwNormal)
	st.fonts = append(st.fonts, titleFont, bodyFont)

	title := createStaticEx(st.hwnd, "整理完成", doneMargin, 16, doneClientW-doneMargin*2, 24, 0)
	setControlFont(title, titleFont)

	msg := fmt.Sprintf("发现票据：%d 张\r\n成功：%d 张    跳过（重复）：%d 张    失败：%d 张",
		st.sum.Found, st.sum.Succeeded, st.sum.Skipped, st.sum.Failed)
	if st.sum.Failed > 0 {
		msg += "\r\n失败项未生成文件，可在主窗口日志中查看 ERR 原因。"
	}
	summary := createStaticEx(st.hwnd, msg, doneMargin, 48, doneClientW-doneMargin*2, 62, 0)
	setControlFont(summary, bodyFont)

	label := createStaticEx(st.hwnd, "输出目录：", doneMargin, 114, doneClientW-doneMargin*2, 16, 0)
	setControlFont(label, bodyFont)
	outEdit := createReadOnlyMultilineEdit(st.hwnd, 0, st.outputDir, doneMargin, 132, doneClientW-doneMargin*2, 42)
	setControlFont(outEdit, bodyFont)

	openBtn := createDefButton(st.hwnd, idDoneOpenDir, "打开输出目录", doneMargin, 188, 190, 34)
	setControlFont(openBtn, bodyFont)
	closeBtn := createButton(st.hwnd, idDoneClose, "关闭", doneClientW-doneMargin-120, 188, 120, 34)
	setControlFont(closeBtn, bodyFont)
}

func (st *doneState) onCommand(id int) {
	switch id {
	case idDoneOpenDir:
		if st.outputDir == "" {
			showErrorBox("打开输出目录失败", "输出目录为空")
			return
		}
		if err := shellOpen(st.outputDir); err != nil {
			showErrorBox("打开输出目录失败", err.Error())
			return
		}
		destroyWindow(st.hwnd)
	case idDoneClose:
		destroyWindow(st.hwnd)
	}
}
