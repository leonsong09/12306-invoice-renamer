//go:build windows

package gui

import (
	"syscall"
)

// 自绘按钮（BS_OWNERDRAW）：主按钮 / 次按钮 / 文字按钮三档，支持 Normal/Hover/Pressed/Disabled
// 与键盘焦点环。其余控件（Edit / 单选框 / 复选框 / 滚动条）保持 ComCtl32 v6 原生样式。

type buttonKind int

const (
	btnPrimary buttonKind = iota
	btnSecondary
	btnText
)

type buttonSpec struct {
	kind buttonKind
	bg   rgbColor // 按钮所在容器底色（文字按钮透明底、圆角外缘需要）
	font syscall.Handle
	hot  bool
}

// liveButtons 记录当前进程内自绘按钮的样式表（UI 线程单线程访问）。
var liveButtons = map[syscall.Handle]*buttonSpec{}

// buttonSubclassProcPtr 在 init 中注册：callback 函数体内部也会引用该指针（RemoveWindowSubclass），
// 若写在包级初始化表达式里会构成静态初始化环。
var buttonSubclassProcPtr uintptr

func init() {
	buttonSubclassProcPtr = syscall.NewCallback(buttonSubclassProc)
}

// createOwnerButton 创建自绘按钮并挂接 hover 追踪子类化。
func createOwnerButton(parent syscall.Handle, id int, text string, kind buttonKind, bg rgbColor, font syscall.Handle, rc rect) syscall.Handle {
	style := uint32(wsChild | wsVisible | wsTabStop | bsOwnerDraw)
	hwnd := createControl("BUTTON", text, style, rc.left, rc.top, rc.width(), rc.height(), parent, id)
	if hwnd == 0 {
		return 0
	}
	spec := &buttonSpec{kind: kind, bg: bg, font: font}
	liveButtons[hwnd] = spec
	setControlFont(hwnd, font)
	procSetWindowSubclass.Call(uintptr(hwnd), buttonSubclassProcPtr, 1, 0)
	return hwnd
}

func setButtonFont(hwnd syscall.Handle, font syscall.Handle) {
	if spec := liveButtons[hwnd]; spec != nil {
		spec.font = font
	}
	setControlFont(hwnd, font)
}

// buttonSubclassProc 追踪鼠标悬浮/离开、焦点与启用状态变化并触发重绘。
func buttonSubclassProc(hwnd, msg, wParam, lParam, id, refData uintptr) uintptr {
	h := syscall.Handle(hwnd)
	spec := liveButtons[h]
	switch uint32(msg) {
	case wmMouseMove:
		if spec != nil && !spec.hot {
			spec.hot = true
			trackMouseLeave(h)
			invalidateRect(h, nil)
		}
	case wmMouseLeave:
		if spec != nil && spec.hot {
			spec.hot = false
			invalidateRect(h, nil)
		}
	case wmSetFocus, wmKillFocus, wmEnable:
		invalidateRect(h, nil)
	case wmNCDestroy:
		delete(liveButtons, h)
		procRemoveWindowSubclass.Call(hwnd, buttonSubclassProcPtr, id)
	}
	r1, _, _ := procDefSubclassProc.Call(hwnd, msg, wParam, lParam)
	return r1
}

// handleDrawItem 处理 WM_DRAWITEM：仅接管登记过的自绘按钮。
func handleDrawItem(lParam uintptr) uintptr {
	dis := (*drawItemStruct)(ptrFromUintptr(lParam))
	if dis == nil || dis.hdc == 0 {
		return 0
	}
	spec := liveButtons[dis.hwndItem]
	if spec == nil {
		return 0
	}
	drawOwnerButton(dis, spec)
	return 1
}

func drawOwnerButton(dis *drawItemStruct, spec *buttonSpec) {
	hdc := dis.hdc
	r := dis.rcItem
	w, h := r.width(), r.height()
	if w <= 0 || h <= 0 {
		return
	}
	text, _ := getWindowText(dis.hwndItem)
	dpi := forcedDPI()
	if dpi == 0 {
		dpi = windowDPI(getRootWindow(dis.hwndItem))
	}
	radius := scalePx(6, dpi)

	disabled := dis.itemState&(odsDisabled|odsGrayed) != 0
	pressed := dis.itemState&odsSelected != 0 && !disabled
	focused := dis.itemState&odsFocus != 0
	hot := spec.hot && !disabled

	canvas := newCanvas(hdc, w, h)
	if canvas == nil {
		return
	}
	defer canvas.destroy()
	canvas.fillRect(0, 0, w, h, spec.bg)

	var textCol rgbColor
	ringInset := scalePx(3, dpi)

	switch spec.kind {
	case btnPrimary:
		switch {
		case disabled:
			canvas.strokeRoundRect(0, 0, w, h, radius, colDisabledBg, colBorder)
			textCol = colTextMuted
		default:
			fill := colPrimary
			if pressed {
				fill = colPrimaryPress
			} else if hot {
				fill = colPrimaryHover
			}
			canvas.fillRoundRect(0, 0, w, h, radius, fill)
			if focused {
				inner := radius - 2
				if inner < 2 {
					inner = 2
				}
				canvas.strokeRoundRect(ringInset, ringInset, w-2*ringInset, h-2*ringInset, inner, fill, colCard)
			}
			textCol = colCard
		}
	case btnSecondary:
		if disabled {
			canvas.strokeRoundRect(0, 0, w, h, radius, colDisabledBg, colBorder)
			textCol = colTextMuted
		} else {
			fill, border := colCard, colBorderHover
			if pressed {
				fill = colDisabledBg
			} else if hot {
				fill = colSubtle
				border = colTextMuted
			}
			canvas.strokeRoundRect(0, 0, w, h, radius, fill, border)
			if focused {
				inner := radius - 2
				if inner < 2 {
					inner = 2
				}
				canvas.strokeRoundRect(ringInset, ringInset, w-2*ringInset, h-2*ringInset, inner, fill, colPrimary)
			}
			textCol = colText
		}
	case btnText:
		if disabled {
			textCol = colTextMuted
		} else {
			if pressed {
				canvas.fillRoundRect(0, 0, w, h, radius, colPrimarySoft)
			} else if hot {
				canvas.fillRoundRect(0, 0, w, h, radius, colPrimarySoft)
			}
			if focused {
				inner := radius - 2
				if inner < 2 {
					inner = 2
				}
				canvas.strokeRoundRect(ringInset, ringInset, w-2*ringInset, h-2*ringInset, inner, spec.bg, colPrimary)
			}
			textCol = colPrimary
		}
	}

	canvas.drawText(text, spec.font, textCol, rectOf(0, 0, w, h), dtCenter|dtVCenter|dtSingleLine|dtNoPrefix)
	canvas.blitTo(hdc)
}
