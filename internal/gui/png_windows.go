//go:build windows

package gui

import (
	"bytes"
	"fmt"
	"image/png"
	"syscall"
	"unsafe"
)

// pngToHBITMAP 解码 PNG 并缩放为 size×size 的 32 位 DIB。
// 透明像素合成到白底，避免二维码在深色主题下出现黑块。
func pngToHBITMAP(data []byte, size int32) (syscall.Handle, error) {
	img, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		return 0, fmt.Errorf("解析 PNG 失败: %w", err)
	}
	if size <= 0 {
		return 0, fmt.Errorf("图片尺寸无效")
	}
	b := img.Bounds()
	if b.Dx() <= 0 || b.Dy() <= 0 {
		return 0, fmt.Errorf("图片内容为空")
	}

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

	pixels := unsafe.Slice((*byte)(bits), int(size)*int(size)*4)
	for y := int32(0); y < size; y++ {
		sy := b.Min.Y + int(int64(y)*int64(b.Dy())/int64(size))
		for x := int32(0); x < size; x++ {
			sx := b.Min.X + int(int64(x)*int64(b.Dx())/int64(size))
			r, g, bl, a := img.At(sx, sy).RGBA() // 16-bit 预乘 alpha
			rr := (r + (0xFFFF - a)) >> 8
			gg := (g + (0xFFFF - a)) >> 8
			bb := (bl + (0xFFFF - a)) >> 8
			off := (int(y)*int(size) + int(x)) * 4
			pixels[off+0] = byte(bb)
			pixels[off+1] = byte(gg)
			pixels[off+2] = byte(rr)
			pixels[off+3] = 0xFF
		}
	}
	return syscall.Handle(hbm), nil
}
