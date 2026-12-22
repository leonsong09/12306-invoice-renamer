//go:build windows

package gui

import (
	"os"
	"strconv"
	"strings"
	"syscall"
	"unsafe"
)

// 设计令牌：Fluent-ish 克制浅色工具风（对齐《前端优化与验收标准》§1）。
type rgbColor uint32 // 0x00RRGGBB

const (
	colCanvas       rgbColor = 0xF3F5F8 // 画布背景
	colCard         rgbColor = 0xFFFFFF // 卡片背景
	colSubtle       rgbColor = 0xF8FAFC // 次级底色（日志 / 状态条）
	colBorder       rgbColor = 0xE2E8F0 // 边框
	colBorderHover  rgbColor = 0xCBD5E1 // 悬浮边框
	colDivider      rgbColor = 0xEDF2F7 // 分割线
	colText         rgbColor = 0x0F172A // 主文字
	colTextSub      rgbColor = 0x475569 // 次文字
	colTextMuted    rgbColor = 0x94A3B8 // 辅助 / 禁用 / placeholder
	colPrimary      rgbColor = 0x2563EB // 主色
	colPrimaryHover rgbColor = 0x1D4ED8
	colPrimaryPress rgbColor = 0x1E40AF
	colPrimarySoft  rgbColor = 0xEFF6FF
	colSuccess      rgbColor = 0x16A34A // 成功（图标 / 进度条填充）
	colSuccessText  rgbColor = 0x15803D // 成功文字（白底对比度 ≥ 4.5:1）
	colSuccessSoft  rgbColor = 0xF0FDF4
	colWarning      rgbColor = 0xD97706 // 警告（图标）
	colWarningText  rgbColor = 0xB45309 // 警告文字（浅底对比度 ≥ 4.5:1）
	colWarningSoft  rgbColor = 0xFFFBEB
	colError        rgbColor = 0xDC2626 // 错误
	colErrorSoft    rgbColor = 0xFEF2F2
	colDisabledBg   rgbColor = 0xF1F5F9 // 禁用态底色
)

func (c rgbColor) r() uint32 { return uint32(c>>16) & 0xFF }
func (c rgbColor) g() uint32 { return uint32(c>>8) & 0xFF }
func (c rgbColor) b() uint32 { return uint32(c) & 0xFF }

// colorRef 返回 GDI COLORREF（0x00BBGGRR）。
func (c rgbColor) colorRef() uint32 { return c.r() | c.g()<<8 | c.b()<<16 }

const dpiBase int32 = 96

// mulDiv 以四舍五入方式计算 v*num/den（对应 Win32 MulDiv 语义）。
func mulDiv(v, num, den int32) int32 {
	if den == 0 {
		return v
	}
	if v >= 0 {
		return (v*num + den/2) / den
	}
	return -((-v*num + den/2) / den)
}

// scalePx 把逻辑像素（96 DPI 基准）换算为当前 DPI 的物理像素。
func scalePx(v, dpi int32) int32 { return mulDiv(v, dpi, dpiBase) }

// forcedDPI 读取仅用于自动化验证的 DPI 覆盖值（未设置或非法时返回 0）。
func forcedDPI() int32 {
	s := strings.TrimSpace(os.Getenv(guiDPIOverrideEnv))
	if s == "" {
		return 0
	}
	v, err := strconv.Atoi(s)
	if err != nil || v < 48 || v > 960 {
		return 0
	}
	return int32(v)
}

// windowDPI 返回窗口当前 DPI：测试覆盖优先，其次 GetDpiForWindow，最后回退 96。
func windowDPI(hwnd syscall.Handle) int32 {
	if v := forcedDPI(); v > 0 {
		return v
	}
	if hwnd != 0 && procGetDpiForWindow.Find() == nil {
		if r1, _, _ := procGetDpiForWindow.Call(uintptr(hwnd)); r1 >= 48 && r1 <= 960 {
			return int32(r1)
		}
	}
	if procGetDpiForSystem.Find() == nil {
		if r1, _, _ := procGetDpiForSystem.Call(); r1 >= 48 && r1 <= 960 {
			return int32(r1)
		}
	}
	return dpiBase
}

// rectOf 以左上角 + 宽高构造 rect。
func rectOf(x, y, w, h int32) rect { return rect{left: x, top: y, right: x + w, bottom: y + h} }

func (r rect) width() int32  { return r.right - r.left }
func (r rect) height() int32 { return r.bottom - r.top }

func (r rect) inset(dx, dy int32) rect {
	return rect{left: r.left + dx, top: r.top + dy, right: r.right - dx, bottom: r.bottom - dy}
}

func (r rect) contains(x, y int32) bool {
	return x >= r.left && x < r.right && y >= r.top && y < r.bottom
}

func min32(a, b int32) int32 {
	if a < b {
		return a
	}
	return b
}

func clampI32(v, lo, hi int32) int32 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func max32(a, b int32) int32 {
	if a > b {
		return a
	}
	return b
}

// ---- 字体阶梯 ----

type uiFonts struct {
	title     syscall.Handle // 12pt semibold ≈ 16px
	cardTitle syscall.Handle // 10pt semibold ≈ 13px
	body      syscall.Handle // 9pt normal ≈ 12px
	small     syscall.Handle // 8pt normal ≈ 11px
	button    syscall.Handle // 9pt normal ≈ 12px
	mono      syscall.Handle // 8pt normal ≈ 11px（日志 / 路径）
	symbol    syscall.Handle // 状态图标字形（✓ ! ×）
}

func (f uiFonts) all() []syscall.Handle {
	return []syscall.Handle{f.title, f.cardTitle, f.body, f.small, f.button, f.mono, f.symbol}
}

func (f *uiFonts) destroy() {
	for _, h := range f.all() {
		if h != 0 {
			deleteGdiObject(h)
		}
	}
	*f = uiFonts{}
}

// createUiFonts 按 DPI 创建字体阶梯：Win32 用 MulDiv(pt, dpi, 72) 计算字符高度。
func createUiFonts(dpi int32) uiFonts {
	return uiFonts{
		title:     createFontFace("Microsoft YaHei UI", 12, fwSemibold, dpi),
		cardTitle: createFontFace("Microsoft YaHei UI", 10, fwSemibold, dpi),
		body:      createFontFace("Microsoft YaHei UI", 9, fwNormal, dpi),
		small:     createFontFace("Microsoft YaHei UI", 8, fwNormal, dpi),
		button:    createFontFace("Microsoft YaHei UI", 9, fwNormal, dpi),
		mono:      createMonoFont(8, fwNormal, dpi),
		symbol:    createFontFace("Segoe UI Symbol", 9, fwBold, dpi),
	}
}

func createFontFace(face string, pt, weight, dpi int32) syscall.Handle {
	height := -mulDiv(pt, dpi, 72)
	name, _ := syscall.UTF16PtrFromString(face)
	r1, _, _ := procCreateFontW.Call(
		uintptr(height), 0, 0, 0, uintptr(weight),
		0, 0, 0,
		uintptr(defaultCharset),
		uintptr(outDefaultPrecision),
		uintptr(clipDefaultPrecision),
		uintptr(clearTypeQuality),
		0,
		uintptr(unsafe.Pointer(name)),
	)
	return syscall.Handle(r1)
}

// createMonoFont 优先 Cascadia Mono，系统未安装时回退 Consolas（标准 §1 字体族）。
func createMonoFont(pt, weight, dpi int32) syscall.Handle {
	if h := createFontFace("Cascadia Mono", pt, weight, dpi); h != 0 {
		if fontFaceMatches(h, "Cascadia Mono") {
			return h
		}
		deleteGdiObject(h)
	}
	return createFontFace("Consolas", pt, weight, dpi)
}

func fontFaceMatches(font syscall.Handle, want string) bool {
	hdc, _, _ := procGetDC.Call(0)
	if hdc == 0 {
		return false
	}
	old, _, _ := procSelectObject.Call(hdc, uintptr(font))
	buf := make([]uint16, 64)
	n, _, _ := procGetTextFaceW.Call(hdc, uintptr(len(buf)), uintptr(unsafe.Pointer(&buf[0])))
	if old != 0 {
		procSelectObject.Call(hdc, old)
	}
	procReleaseDC.Call(0, hdc)
	if n == 0 {
		return false
	}
	return strings.Contains(strings.ToLower(syscall.UTF16ToString(buf)), strings.ToLower(want))
}

// ---- 画刷缓存（WM_CTLCOLOR* 返回的长生命周期画刷）----

type uiBrushes struct {
	canvas   syscall.Handle
	card     syscall.Handle
	subtle   syscall.Handle
	disabled syscall.Handle
}

func createUiBrushes() uiBrushes {
	return uiBrushes{
		canvas:   createSolidBrush(colCanvas),
		card:     createSolidBrush(colCard),
		subtle:   createSolidBrush(colSubtle),
		disabled: createSolidBrush(colDisabledBg),
	}
}

func (b *uiBrushes) destroy() {
	for _, h := range []syscall.Handle{b.canvas, b.card, b.subtle, b.disabled} {
		if h != 0 {
			deleteGdiObject(h)
		}
	}
	*b = uiBrushes{}
}

func createSolidBrush(c rgbColor) syscall.Handle {
	r1, _, _ := procCreateSolidBrush.Call(uintptr(c.colorRef()))
	return syscall.Handle(r1)
}

// ---- 32 位 DIB 双缓冲画布：GDI 文本 + Go 侧抗锯齿圆角/圆形混合 ----

type uiCanvas struct {
	hdc  uintptr
	bmp  syscall.Handle
	old  syscall.Handle
	bits []uint32 // 0xAARRGGBB（内存序 B,G,R,A）
	w, h int32
}

func newCanvas(refDC uintptr, w, h int32) *uiCanvas {
	if w <= 0 || h <= 0 {
		return nil
	}
	mdc, _, _ := procCreateCompatibleDC.Call(refDC)
	if mdc == 0 {
		return nil
	}
	header := bitmapInfoHeader{
		biSize:        uint32(unsafe.Sizeof(bitmapInfoHeader{})),
		biWidth:       w,
		biHeight:      -h,
		biPlanes:      1,
		biBitCount:    32,
		biCompression: biRGB,
	}
	var bitsPtr unsafe.Pointer
	bmp, _, _ := procCreateDIBSection.Call(0, uintptr(unsafe.Pointer(&header)), dibRGBColors, uintptr(unsafe.Pointer(&bitsPtr)), 0, 0)
	if bmp == 0 || bitsPtr == nil {
		procDeleteDC.Call(mdc)
		return nil
	}
	old, _, _ := procSelectObject.Call(mdc, bmp)
	c := &uiCanvas{hdc: mdc, bmp: syscall.Handle(bmp), old: syscall.Handle(old), w: w, h: h}
	c.bits = unsafe.Slice((*uint32)(bitsPtr), int(w)*int(h))
	return c
}

func (c *uiCanvas) destroy() {
	if c == nil {
		return
	}
	if c.old != 0 {
		procSelectObject.Call(c.hdc, uintptr(c.old))
	}
	if c.bmp != 0 {
		procDeleteObject.Call(uintptr(c.bmp))
	}
	if c.hdc != 0 {
		procDeleteDC.Call(c.hdc)
	}
}

func (c *uiCanvas) blitTo(dst uintptr) {
	if c == nil || dst == 0 {
		return
	}
	procBitBlt.Call(dst, 0, 0, uintptr(c.w), uintptr(c.h), c.hdc, 0, 0, srcCopy)
}

func (c *uiCanvas) fillRect(x, y, w, h int32, col rgbColor) {
	if c == nil || w <= 0 || h <= 0 {
		return
	}
	x0, y0 := max32(x, 0), max32(y, 0)
	x1, y1 := min32(x+w, c.w), min32(y+h, c.h)
	if x0 >= x1 || y0 >= y1 {
		return
	}
	px := 0xFF000000 | uint32(col)
	for yy := y0; yy < y1; yy++ {
		row := c.bits[int(yy)*int(c.w):]
		for xx := x0; xx < x1; xx++ {
			row[xx] = px
		}
	}
}

func blendPixel(dst *uint32, col rgbColor, cov uint32) {
	if cov == 0 {
		return
	}
	d := *dst
	inv := 255 - cov
	dr, dg, db := (d>>16)&0xFF, (d>>8)&0xFF, d&0xFF
	r := (dr*inv + col.r()*cov + 127) / 255
	g := (dg*inv + col.g()*cov + 127) / 255
	b := (db*inv + col.b()*cov + 127) / 255
	*dst = 0xFF000000 | (r << 16) | (g << 8) | b
}

func (c *uiCanvas) blendAt(x, y int32, col rgbColor, cov uint32) {
	if c == nil || x < 0 || y < 0 || x >= c.w || y >= c.h {
		return
	}
	idx := int(y)*int(c.w) + int(x)
	if cov >= 255 {
		c.bits[idx] = 0xFF000000 | uint32(col)
		return
	}
	blendPixel(&c.bits[idx], col, cov)
}

// roundCornerCoverage 返回圆角方形 (i,j) 像素的覆盖率（0..255），4x4 超采样。
// corner 位 0=右半、位 1=下半；r 为圆角半径（像素）。
func roundCornerCoverage(i, j, r int32, corner int) uint32 {
	if r <= 0 {
		return 255
	}
	inside := 0
	rr := float64(r) * float64(r)
	for sy := 0; sy < 4; sy++ {
		for sx := 0; sx < 4; sx++ {
			lx := float64(i) + (float64(sx)+0.5)/4
			ly := float64(j) + (float64(sy)+0.5)/4
			if corner&1 != 0 {
				lx = float64(r) - lx
			}
			if corner&2 != 0 {
				ly = float64(r) - ly
			}
			dx, dy := lx-float64(r), ly-float64(r)
			if dx*dx+dy*dy <= rr {
				inside++
			}
		}
	}
	return uint32(inside * 255 / 16)
}

// fillRoundRect 以抗锯齿圆角填充矩形（十字区直接填色，仅四角做覆盖率混合）。
func (c *uiCanvas) fillRoundRect(x, y, w, h, radius int32, col rgbColor) {
	if c == nil || w <= 0 || h <= 0 {
		return
	}
	r := radius
	if r > w/2 {
		r = w / 2
	}
	if r > h/2 {
		r = h / 2
	}
	if r < 1 {
		c.fillRect(x, y, w, h, col)
		return
	}
	c.fillRect(x+r, y, w-2*r, h, col)
	c.fillRect(x, y+r, r, h-2*r, col)
	c.fillRect(x+w-r, y+r, r, h-2*r, col)
	for corner := 0; corner < 4; corner++ {
		ox, oy := x, y
		if corner&1 != 0 {
			ox = x + w - r
		}
		if corner&2 != 0 {
			oy = y + h - r
		}
		for j := int32(0); j < r; j++ {
			for i := int32(0); i < r; i++ {
				cov := roundCornerCoverage(i, j, r, corner)
				if cov == 0 {
					continue
				}
				c.blendAt(ox+i, oy+j, col, cov)
			}
		}
	}
}

// strokeRoundRect 画 1px 描边的圆角矩形：先填充边框色外形，再以背景色内缩 1px 覆盖。
func (c *uiCanvas) strokeRoundRect(x, y, w, h, radius int32, fill, border rgbColor) {
	c.fillRoundRect(x, y, w, h, radius, border)
	if w > 2 && h > 2 {
		inner := radius - 1
		if inner < 0 {
			inner = 0
		}
		c.fillRoundRect(x+1, y+1, w-2, h-2, inner, fill)
	}
}

// fillCircle 以 4x4 超采样填充实心圆（直径 2*radius）。
func (c *uiCanvas) fillCircle(cx, cy, radius int32, col rgbColor) {
	if c == nil || radius <= 0 {
		return
	}
	rr := float64(radius) * float64(radius)
	for j := -radius; j < radius; j++ {
		for i := -radius; i < radius; i++ {
			inside := 0
			for sy := 0; sy < 4; sy++ {
				for sx := 0; sx < 4; sx++ {
					fx := float64(i) + (float64(sx)+0.5)/4
					fy := float64(j) + (float64(sy)+0.5)/4
					if fx*fx+fy*fy <= rr {
						inside++
					}
				}
			}
			if inside == 0 {
				continue
			}
			c.blendAt(cx+i, cy+j, col, uint32(inside*255/16))
		}
	}
}

// drawText 用 GDI DrawTextW 在画布上绘制文本（透明底、ClearType）。
func (c *uiCanvas) drawText(text string, font syscall.Handle, col rgbColor, rc rect, flags uint32) {
	if c == nil || text == "" || font == 0 {
		return
	}
	old, _, _ := procSelectObject.Call(c.hdc, uintptr(font))
	procSetBkMode.Call(c.hdc, bkTransparent)
	procSetTextColor.Call(c.hdc, uintptr(col.colorRef()))
	p, _ := syscall.UTF16PtrFromString(text)
	r := rc
	procDrawTextW.Call(c.hdc, uintptr(unsafe.Pointer(p)), ^uintptr(0), uintptr(unsafe.Pointer(&r)), uintptr(flags))
	if old != 0 {
		procSelectObject.Call(c.hdc, old)
	}
}

// textHeight 计算单行/换行文本在给定宽度下的高度。
func (c *uiCanvas) measureTextHeight(text string, font syscall.Handle, rc rect, flags uint32) int32 {
	if c == nil || text == "" || font == 0 {
		return 0
	}
	old, _, _ := procSelectObject.Call(c.hdc, uintptr(font))
	p, _ := syscall.UTF16PtrFromString(text)
	r := rc
	procDrawTextW.Call(c.hdc, uintptr(unsafe.Pointer(p)), ^uintptr(0), uintptr(unsafe.Pointer(&r)), uintptr(flags|dtCalcRect))
	if old != 0 {
		procSelectObject.Call(c.hdc, old)
	}
	return r.bottom - r.top
}

// measureTextWidth 返回文本在指定字体下的宽度（像素）。
func measureTextWidth(font syscall.Handle, text string) int32 {
	if font == 0 || text == "" {
		return 0
	}
	hdc, _, _ := procGetDC.Call(0)
	if hdc == 0 {
		return int32(len([]rune(text))) * 12
	}
	old, _, _ := procSelectObject.Call(hdc, uintptr(font))
	var sz sizeStruct
	p, _ := syscall.UTF16PtrFromString(text)
	u, _ := syscall.UTF16FromString(text)
	n := len(u) - 1
	procGetTextExtentPoint32W.Call(hdc, uintptr(unsafe.Pointer(p)), uintptr(n), uintptr(unsafe.Pointer(&sz)))
	if old != 0 {
		procSelectObject.Call(hdc, old)
	}
	procReleaseDC.Call(0, hdc)
	return sz.cx
}

// ---- WM_CTLCOLOR 辅助 ----

func setHdcColors(hdc uintptr, fg, bg rgbColor) {
	procSetTextColor.Call(hdc, uintptr(fg.colorRef()))
	procSetBkColor.Call(hdc, uintptr(bg.colorRef()))
}
