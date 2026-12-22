//go:build windows

package gui

import (
	"bytes"
	"fmt"
	"image"
	"image/png"
	"math"
	"syscall"
	"unsafe"
)

// pngToHBITMAP 解码 PNG，按纵横比等比缩放到 size×size 画布（白底居中 letterbox），
// 返回 32 位自上而下 DIB。缩小用盒滤波（区域平均），放大用双线性，
// 避免非正方形拉伸变形与最近邻抽稀导致二维码模块丢失。
func pngToHBITMAP(data []byte, size int32) (syscall.Handle, error) {
	img, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		return 0, fmt.Errorf("解析 PNG 失败: %w", err)
	}
	if size <= 0 {
		return 0, fmt.Errorf("图片尺寸无效: %d", size)
	}
	b := img.Bounds()
	if b.Dx() <= 0 || b.Dy() <= 0 {
		return 0, fmt.Errorf("图片内容为空")
	}

	canvas := renderContainBGRA(img, int(size))

	header := bitmapInfoHeader{
		biSize:        uint32(unsafe.Sizeof(bitmapInfoHeader{})),
		biWidth:       size,
		biHeight:      -size, // 负高度：自上而下的 DIB
		biPlanes:      1,
		biBitCount:    32,
		biCompression: biRGB,
	}
	var bits unsafe.Pointer
	hbm, _, callErr := procCreateDIBSection.Call(
		0,
		uintptr(unsafe.Pointer(&header)),
		dibRGBColors,
		uintptr(unsafe.Pointer(&bits)),
		0,
		0,
	)
	if hbm == 0 || bits == nil {
		return 0, fmt.Errorf("CreateDIBSection 失败: %w", callErr)
	}

	dst := unsafe.Slice((*byte)(bits), int(size)*int(size)*4)
	copy(dst, canvas)
	return syscall.Handle(hbm), nil
}

// renderContainBGRA 把 src 等比缩放到 size×size 白色画布，输出 BGRA 字节（A=255）。
func renderContainBGRA(src image.Image, size int) []byte {
	out := make([]byte, size*size*4)
	for i := 0; i < size*size; i++ {
		out[i*4+0] = 255 // B
		out[i*4+1] = 255 // G
		out[i*4+2] = 255 // R
		out[i*4+3] = 255 // A
	}

	sb := src.Bounds()
	sw, sh := sb.Dx(), sb.Dy()
	scale := math.Min(float64(size)/float64(sw), float64(size)/float64(sh))
	dw := clampInt(int(math.Round(float64(sw)*scale)), 1, size)
	dh := clampInt(int(math.Round(float64(sh)*scale)), 1, size)
	ox := (size - dw) / 2
	oy := (size - dh) / 2

	downscale := dw <= sw && dh <= sh
	for dy := 0; dy < dh; dy++ {
		for dx := 0; dx < dw; dx++ {
			r, g, bl, a := samplePixel(src, sb, sw, sh, dw, dh, dx, dy, downscale)
			// 源像素为预乘 alpha；合成到白底：c' = c + 255*(1-a)。
			rr := clamp16(int64(r)+int64(65535-a)) >> 8
			gg := clamp16(int64(g)+int64(65535-a)) >> 8
			bb := clamp16(int64(bl)+int64(65535-a)) >> 8
			off := ((oy+dy)*size + (ox + dx)) * 4
			out[off+0] = byte(bb)
			out[off+1] = byte(gg)
			out[off+2] = byte(rr)
			out[off+3] = 255
		}
	}
	return out
}

// samplePixel 返回目标像素对应的预乘 RGBA（16-bit）。
// 缩小时对源矩形做盒平均；放大时双线性插值。
func samplePixel(src image.Image, sb image.Rectangle, sw, sh, dw, dh, dx, dy int, box bool) (uint32, uint32, uint32, uint32) {
	if box {
		sx0 := clampInt(int(math.Floor(float64(dx)*float64(sw)/float64(dw))), 0, sw-1)
		sx1 := clampInt(int(math.Ceil(float64(dx+1)*float64(sw)/float64(dw))), sx0+1, sw)
		sy0 := clampInt(int(math.Floor(float64(dy)*float64(sh)/float64(dh))), 0, sh-1)
		sy1 := clampInt(int(math.Ceil(float64(dy+1)*float64(sh)/float64(dh))), sy0+1, sh)

		var sr, sg, sb2, sa uint64
		var n uint64
		for sy := sy0; sy < sy1; sy++ {
			for sx := sx0; sx < sx1; sx++ {
				r, g, b, a := src.At(sb.Min.X+sx, sb.Min.Y+sy).RGBA()
				sr += uint64(r)
				sg += uint64(g)
				sb2 += uint64(b)
				sa += uint64(a)
				n++
			}
		}
		if n == 0 {
			return 0, 0, 0, 65535
		}
		return uint32(sr / n), uint32(sg / n), uint32(sb2 / n), uint32(sa / n)
	}

	fx := (float64(dx)+0.5)*float64(sw)/float64(dw) - 0.5
	fy := (float64(dy)+0.5)*float64(sh)/float64(dh) - 0.5
	x0 := int(math.Floor(fx))
	y0 := int(math.Floor(fy))
	tx := math.Min(1, math.Max(0, fx-float64(x0)))
	ty := math.Min(1, math.Max(0, fy-float64(y0)))

	type px struct{ r, g, b, a float64 }
	at := func(x, y int) px {
		x = clampInt(x, 0, sw-1)
		y = clampInt(y, 0, sh-1)
		r, g, b, a := src.At(sb.Min.X+x, sb.Min.Y+y).RGBA()
		return px{float64(r), float64(g), float64(b), float64(a)}
	}
	p00, p10 := at(x0, y0), at(x0+1, y0)
	p01, p11 := at(x0, y0+1), at(x0+1, y0+1)
	lerp := func(a, b float64, t float64) float64 { return a + (b-a)*t }
	return uint32(lerp(lerp(p00.r, p10.r, tx), lerp(p01.r, p11.r, tx), ty)),
		uint32(lerp(lerp(p00.g, p10.g, tx), lerp(p01.g, p11.g, tx), ty)),
		uint32(lerp(lerp(p00.b, p10.b, tx), lerp(p01.b, p11.b, tx), ty)),
		uint32(lerp(lerp(p00.a, p10.a, tx), lerp(p01.a, p11.a, tx), ty))
}

func clampInt(v, lo, hi int) int {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func clamp16(v int64) uint32 {
	if v < 0 {
		return 0
	}
	if v > 65535 {
		return 65535
	}
	return uint32(v)
}
